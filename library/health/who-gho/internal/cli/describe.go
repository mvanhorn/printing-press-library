// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/who-gho/internal/client"
	"github.com/mvanhorn/printing-press-library/library/health/who-gho/internal/cliutil"
	"github.com/spf13/cobra"
)

const describeMaxValues = 40

type dimSummary struct {
	Position string   `json:"position"`
	Type     string   `json:"type"`
	Values   []string `json:"values"`
	Count    int      `json:"distinct_values"`
}

type describeResult struct {
	Indicator      string           `json:"indicator"`
	Name           string           `json:"name,omitempty"`
	Rows           int              `json:"rows_scanned"`
	Truncated      bool             `json:"truncated"`
	SpatialTypes   map[string]int   `json:"spatial_types"`
	FirstYear      int              `json:"first_year,omitempty"`
	LastYear       int              `json:"last_year,omitempty"`
	Dimensions     []dimSummary     `json:"dimensions"`
	RowsWithBounds int              `json:"rows_with_low_high"`
	LastUpdated    string           `json:"last_updated,omitempty"`
	Country        string           `json:"country,omitempty"`
	CountryYears   map[string][]int `json:"country_years_by_series,omitempty"`
	Note           string           `json:"note,omitempty"`
}

// summarizeIndicator computes the coverage summary for a set of fact rows.
func summarizeIndicator(rows []ghoFact, country string) describeResult {
	res := describeResult{Rows: len(rows), SpatialTypes: map[string]int{}, Dimensions: []dimSummary{}}
	type dimAcc struct {
		typ  string
		vals map[string]bool
	}
	dims := map[string]*dimAcc{}
	for _, r := range rows {
		res.SpatialTypes[r.SpatialDimType]++
		if r.TimeDim != 0 {
			if res.FirstYear == 0 || r.TimeDim < res.FirstYear {
				res.FirstYear = r.TimeDim
			}
			if r.TimeDim > res.LastYear {
				res.LastYear = r.TimeDim
			}
		}
		if r.Low != nil && r.High != nil {
			res.RowsWithBounds++
		}
		if r.Date > res.LastUpdated {
			res.LastUpdated = r.Date
		}
		for _, d := range []struct{ pos, typ, val string }{{"dim1", r.Dim1Type, r.Dim1}, {"dim2", r.Dim2Type, r.Dim2}, {"dim3", r.Dim3Type, r.Dim3}} {
			if d.typ == "" {
				continue
			}
			key := d.pos + "|" + d.typ
			if dims[key] == nil {
				dims[key] = &dimAcc{typ: d.typ, vals: map[string]bool{}}
			}
			if d.val != "" {
				dims[key].vals[d.val] = true
			}
		}
	}
	keys := make([]string, 0, len(dims))
	for k := range dims {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		vals := make([]string, 0, len(dims[k].vals))
		for v := range dims[k].vals {
			vals = append(vals, v)
		}
		sort.Strings(vals)
		count := len(vals)
		if len(vals) > describeMaxValues {
			vals = vals[:describeMaxValues]
		}
		res.Dimensions = append(res.Dimensions, dimSummary{Position: strings.SplitN(k, "|", 2)[0], Type: dims[k].typ, Values: vals, Count: count})
	}
	if country != "" {
		res.Country = country
		years := map[string]map[int]bool{}
		for _, r := range rows {
			if r.SpatialDim != country {
				continue
			}
			k := r.seriesKey()
			if years[k] == nil {
				years[k] = map[int]bool{}
			}
			years[k][r.TimeDim] = true
		}
		res.CountryYears = map[string][]int{}
		for k, ys := range years {
			list := make([]int, 0, len(ys))
			for y := range ys {
				list = append(list, y)
			}
			sort.Ints(list)
			res.CountryYears[k] = list
		}
	}
	return res
}

func newNovelDescribeCmd(flags *rootFlags) *cobra.Command {
	var country string
	var maxRows int

	cmd := &cobra.Command{
		Use:   "describe <indicator>",
		Short: "See which countries, years, sex/age dimensions and uncertainty bounds an indicator actually has before you filter it.",
		Long: strings.Trim(`
Summarize an indicator's real shape from its data: geography types, year
range, each disaggregation dimension with its actual codes, how many rows carry
Low/High bounds, and when WHO last updated it. With --country, also list the
years available for that country per series. Run it before filtering an
unfamiliar indicator so filters do not silently return nothing.`, "\n"),
		Example: strings.Trim(`
  who-gho-pp-cli describe WHOSIS_000001
  who-gho-pp-cli describe MDG_0000000007 --country IND --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "indicator=WHOSIS_000001;--country=IND",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "describe")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("indicator code is required, e.g. describe WHOSIS_000001"))
			}
			code := args[0]
			if err := validateIndicatorCode(code); err != nil {
				return usageErr(err)
			}
			if maxRows <= 0 {
				return usageErr(fmt.Errorf("--max-rows must be positive"))
			}
			if cliutil.IsDogfoodEnv() && maxRows > ghoMaxTop {
				maxRows = ghoMaxTop
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			iso := ""
			if country != "" {
				resolved, err := resolveCountries(ctx, c, []string{country})
				if err != nil {
					return err
				}
				iso = resolved[0]
			}
			rows, truncated, unconfirmed, err := scanIndicatorRows(ctx, c, code, maxRows)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			res := summarizeIndicator(rows, iso)
			res.Indicator = code
			res.Truncated = truncated
			if truncated {
				res.Note = fmt.Sprintf("summary covers the first %d rows; raise --max-rows to scan more (the full table may be larger)", maxRows)
				if unconfirmed != nil {
					res.Note = fmt.Sprintf("summary covers the first %d rows; could not confirm whether more rows exist (%v), so treat coverage as partial", maxRows, unconfirmed)
				}
			}
			if iso != "" {
				// Read the country's rows directly so its coverage is complete
				// even when the table scan above was capped.
				crow, err := fetchFacts(ctx, c, code, "SpatialDim eq "+odataQuote(iso), 0)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				res.CountryYears = summarizeIndicator(crow, iso).CountryYears
			}
			if names, err := fetchIndicatorNames(ctx, c, []string{code}); err == nil {
				res.Name = names[code]
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s  %s\n", code, res.Name)
				fmt.Fprintf(w, "rows: %d  years: %d-%d  rows with Low/High: %d  last updated: %s\n", res.Rows, res.FirstYear, res.LastYear, res.RowsWithBounds, res.LastUpdated)
				fmt.Fprintf(w, "geography: %v\n", res.SpatialTypes)
				for _, d := range res.Dimensions {
					fmt.Fprintf(w, "%s %s (%d): %s\n", d.Position, d.Type, d.Count, strings.Join(d.Values, ", "))
				}
				for k, ys := range res.CountryYears {
					fmt.Fprintf(w, "%s %s years: %v\n", iso, k, ys)
				}
				if res.Note != "" {
					fmt.Fprintln(w, "note:", res.Note)
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), res, flags)
		},
	}
	cmd.Flags().StringVar(&country, "country", "", "Also list the years available for this country (ISO3 code or WHO name)")
	cmd.Flags().IntVar(&maxRows, "max-rows", 5000, "Maximum fact rows to scan, read in pages of 1000")
	return cmd
}

// scanIndicatorRows pages through an indicator's table in API-maximum chunks
// (so large indicators stay within the request timeout), up to maxRows.
// truncated is true when rows past the cap exist, or when the request that
// checks for them fails: an unconfirmed check is reported as partial coverage,
// never as complete. unconfirmed carries that failed check's error.
func scanIndicatorRows(ctx context.Context, c *client.Client, code string, maxRows int) (rows []ghoFact, truncated bool, unconfirmed error, err error) {
	rows = []ghoFact{}
	for skip := 0; skip < maxRows; skip += ghoMaxTop {
		page, err := fetchFactsPage(ctx, c, code, "", ghoMaxTop, skip)
		if err != nil {
			return nil, false, nil, err
		}
		rows = append(rows, page...)
		if len(page) < ghoMaxTop {
			break
		}
		if skip+ghoMaxTop >= maxRows {
			more, perr := fetchFactsPage(ctx, c, code, "", 1, skip+ghoMaxTop)
			switch {
			case perr != nil:
				if ctx.Err() != nil {
					return nil, false, nil, ctx.Err()
				}
				truncated, unconfirmed = true, perr
			case len(more) > 0:
				truncated = true
			}
		}
	}
	if len(rows) > maxRows {
		rows, truncated = rows[:maxRows], true
	}
	return rows, truncated, unconfirmed, nil
}
