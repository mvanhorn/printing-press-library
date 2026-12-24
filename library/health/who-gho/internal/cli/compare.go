// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

type compareCountry struct {
	Country     string   `json:"country"`
	Name        string   `json:"name,omitempty"`
	FirstYear   int      `json:"first_year,omitempty"`
	FirstValue  *float64 `json:"first_value"`
	LatestYear  int      `json:"latest_year,omitempty"`
	LatestValue *float64 `json:"latest_value"`
	Change      *float64 `json:"change"`
	PctChange   *float64 `json:"pct_change"`
	Points      int      `json:"points"`
}

type compareResult struct {
	Indicator string           `json:"indicator"`
	Series    string           `json:"series"`
	Other     []string         `json:"other_series,omitempty"`
	Countries []compareCountry `json:"countries"`
	Table     []map[string]any `json:"table"`
	Missing   []string         `json:"countries_without_data,omitempty"`
}

// buildComparison pivots rows (already one series) into per-country summaries
// and a year-by-country table.
func buildComparison(rows []ghoFact, codes []string, names map[string]string) ([]compareCountry, []map[string]any, []string) {
	byCountry := map[string]map[int]float64{}
	years := map[int]bool{}
	for _, r := range rows {
		if r.NumericValue == nil {
			continue
		}
		if byCountry[r.SpatialDim] == nil {
			byCountry[r.SpatialDim] = map[int]float64{}
		}
		byCountry[r.SpatialDim][r.TimeDim] = *r.NumericValue
		years[r.TimeDim] = true
	}
	summaries := []compareCountry{}
	missing := []string{}
	for _, code := range codes {
		series := byCountry[code]
		if len(series) == 0 {
			missing = append(missing, code)
			continue
		}
		ys := make([]int, 0, len(series))
		for y := range series {
			ys = append(ys, y)
		}
		sort.Ints(ys)
		first, last := series[ys[0]], series[ys[len(ys)-1]]
		s := compareCountry{Country: code, Name: names[code], FirstYear: ys[0], LatestYear: ys[len(ys)-1], Points: len(ys)}
		s.FirstValue, s.LatestValue = &first, &last
		if len(ys) > 1 {
			ch := round2(last - first)
			s.Change = &ch
			if first != 0 {
				pct := round2((last - first) / first * 100)
				s.PctChange = &pct
			}
		}
		summaries = append(summaries, s)
	}
	yearList := make([]int, 0, len(years))
	for y := range years {
		yearList = append(yearList, y)
	}
	sort.Ints(yearList)
	table := make([]map[string]any, 0, len(yearList))
	for _, y := range yearList {
		row := map[string]any{"year": y}
		for _, code := range codes {
			if v, ok := byCountry[code][y]; ok {
				row[code] = v
			} else {
				row[code] = nil
			}
		}
		table = append(table, row)
	}
	return summaries, table, missing
}

// renderComparison prints the per-country summary followed by the full
// year-by-country table, so terminal output carries the same data as --json.
func renderComparison(w io.Writer, code, series string, summaries []compareCountry, table []map[string]any, codes, missing []string) error {
	fmt.Fprintf(w, "%s (series %s)\n", code, series)
	if len(missing) > 0 {
		fmt.Fprintf(w, "no data for: %s\n", strings.Join(missing, ", "))
	}
	if len(summaries) == 0 {
		_, err := fmt.Fprintln(w, "no matching rows")
		return err
	}
	hdr := make([]map[string]any, 0, len(summaries))
	for _, s := range summaries {
		hdr = append(hdr, map[string]any{
			"country": s.Country, "name": s.Name, "first": fmt.Sprintf("%d: %v", s.FirstYear, floatOrNil(s.FirstValue)),
			"latest": fmt.Sprintf("%d: %v", s.LatestYear, floatOrNil(s.LatestValue)), "change": floatOrNil(s.Change), "pct": floatOrNil(s.PctChange),
		})
	}
	if err := printAutoTable(w, hdr); err != nil {
		return err
	}
	fmt.Fprintln(w, "\nBy year:")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	cols := []string{}
	for _, c := range codes {
		if !containsString(missing, c) {
			cols = append(cols, c)
		}
	}
	fmt.Fprintf(tw, "YEAR\t%s\n", strings.Join(cols, "\t"))
	for _, row := range table {
		cells := make([]string, 0, len(cols))
		for _, c := range cols {
			if v, ok := row[c].(float64); ok {
				cells = append(cells, strconv.FormatFloat(v, 'f', -1, 64))
			} else {
				cells = append(cells, "-")
			}
		}
		fmt.Fprintf(tw, "%v\t%s\n", row["year"], strings.Join(cells, "\t"))
	}
	return tw.Flush()
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func newNovelCompareCmd(flags *rootFlags) *cobra.Command {
	var country, sex string
	var from, to int

	cmd := &cobra.Command{
		Use:   "compare <indicator>",
		Short: "Put several countries side by side on one indicator across a year range, with the change over the window.",
		Long: strings.Trim(`
Compare named countries on one indicator: a year-by-country table plus each
country's first and latest value and the change between them. Terminal output
shows both; --csv and --plain export the year-by-country table, one row per year.

Use this command to put named countries side by side on one indicator across years.
Do NOT use this command for one country across many indicators; use 'country' instead.
Do NOT use it to rank all countries; use 'rank' instead.`, "\n"),
		Example: strings.Trim(`
  who-gho-pp-cli compare WHOSIS_000001 --country USA,GBR,JPN --from 2010 --to 2021
  who-gho-pp-cli compare MDG_0000000007 --country "India,China,Nigeria" --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "indicator=WHOSIS_000001;--country=USA,GBR,JPN;--from=2010",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "compare")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("indicator code is required, e.g. compare WHOSIS_000001 --country USA,GBR"))
			}
			code := args[0]
			if err := validateIndicatorCode(code); err != nil {
				return usageErr(err)
			}
			tokens := splitList(country)
			if len(tokens) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--country is required: give one or more ISO3 codes or names, e.g. --country USA,GBR,JPN"))
			}
			if from != 0 && to != 0 && from > to {
				return usageErr(fmt.Errorf("--from %d is after --to %d", from, to))
			}
			sexCode, err := normalizeSex(sex)
			if err != nil {
				return usageErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			codes, err := resolveCountries(ctx, c, tokens)
			if err != nil {
				return err
			}
			filter := odataAnd(
				odataAnyEq("SpatialDim", codes),
				condClause(from != 0, "TimeDim ge "+strconv.Itoa(from)),
				condClause(to != 0, "TimeDim le "+strconv.Itoa(to)),
			)
			rows, err := fetchFacts(ctx, c, code, filter, 0)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if err := checkSexFilter(rows, sexCode, code); err != nil {
				return err
			}
			rows, sel := selectSeries(rows, sexCode)
			names, err := fetchCountryNames(ctx, c)
			if err != nil {
				names = map[string]string{}
			}
			summaries, table, missing := buildComparison(rows, codes, names)
			res := compareResult{Indicator: code, Series: sel.Series, Other: sel.Alternative, Countries: summaries, Table: table, Missing: missing}
			w := cmd.OutOrStdout()
			if wantsRowExport(flags) {
				// CSV/plain export the year-by-country table, one row per year.
				return printJSONFiltered(w, table, flags)
			}
			if wantsHumanTable(w, flags) {
				return renderComparison(w, code, sel.Series, summaries, table, codes, missing)
			}
			return printJSONFiltered(cmd.OutOrStdout(), res, flags)
		},
	}
	cmd.Flags().StringVar(&country, "country", "", "Countries to compare: ISO3 codes or WHO names, comma-separated (required)")
	cmd.Flags().IntVar(&from, "from", 0, "First year to include (inclusive)")
	cmd.Flags().IntVar(&to, "to", 0, "Last year to include (inclusive)")
	cmd.Flags().StringVar(&sex, "sex", "", "Sex series: both, male or female (default both when available)")
	return cmd
}
