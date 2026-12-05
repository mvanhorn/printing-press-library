// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type rankEntry struct {
	Rank    int      `json:"rank"`
	Country string   `json:"country"`
	Name    string   `json:"name,omitempty"`
	Region  string   `json:"region,omitempty"`
	Year    int      `json:"year"`
	Value   float64  `json:"value"`
	Low     *float64 `json:"low,omitempty"`
	High    *float64 `json:"high,omitempty"`
	Display string   `json:"display"`
}

type rankResult struct {
	Indicator string      `json:"indicator"`
	Region    string      `json:"region,omitempty"`
	Order     string      `json:"order"`
	SinceYear int         `json:"since_year,omitempty"`
	Series    string      `json:"series"`
	Other     []string    `json:"other_series,omitempty"`
	Countries int         `json:"countries_ranked"`
	Results   []rankEntry `json:"results"`
}

// buildRanking orders latest-per-country rows. bottom=true puts the lowest first.
func buildRanking(latest map[string]ghoFact, names map[string]string, bottom bool, n int) []rankEntry {
	codes := make([]string, 0, len(latest))
	for code := range latest {
		codes = append(codes, code)
	}
	sort.Slice(codes, func(i, j int) bool {
		a, b := *latest[codes[i]].NumericValue, *latest[codes[j]].NumericValue
		if a != b {
			if bottom {
				return a < b
			}
			return a > b
		}
		return codes[i] < codes[j]
	})
	if n > 0 && len(codes) > n {
		codes = codes[:n]
	}
	out := make([]rankEntry, 0, len(codes))
	for i, code := range codes {
		r := latest[code]
		out = append(out, rankEntry{
			Rank: i + 1, Country: code, Name: names[code], Region: r.ParentLocationCode,
			Year: r.TimeDim, Value: *r.NumericValue, Low: r.Low, High: r.High, Display: r.Value,
		})
	}
	return out
}

func newNovelRankCmd(flags *rootFlags) *cobra.Command {
	var region, sex string
	var top, bottom, since int

	cmd := &cobra.Command{
		Use:   "rank <indicator>",
		Short: "Rank every country by its most recent value on an indicator, optionally within one WHO region.",
		Long: strings.Trim(`
Rank countries by their latest available value on one indicator. Each country
is reduced to its most recent year, so countries with older data still appear
with the year shown. Sex-disaggregated indicators default to both sexes.

Use this command to order many countries by their latest value on one indicator.
Do NOT use this command for a few named countries over time; use 'compare' instead.
Do NOT use it for change between two years; use 'movers' instead.`, "\n"),
		Example: strings.Trim(`
  who-gho-pp-cli rank WHOSIS_000001 --region EUR --top 10
  who-gho-pp-cli rank WHOSIS_000001 --region AFR --bottom 5 --agent
  who-gho-pp-cli rank MDG_0000000007 --top 20 --sex both`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "indicator=WHOSIS_000001;--region=EUR;--top=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rank")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("indicator code is required, e.g. rank WHOSIS_000001"))
			}
			code := args[0]
			if err := validateIndicatorCode(code); err != nil {
				return usageErr(err)
			}
			if top > 0 && bottom > 0 {
				return usageErr(fmt.Errorf("use either --top or --bottom, not both"))
			}
			if top < 0 || bottom < 0 {
				return usageErr(fmt.Errorf("--top and --bottom must be positive"))
			}
			sexCode, err := normalizeSex(sex)
			if err != nil {
				return usageErr(err)
			}
			regionCode, err := normalizeRegion(region)
			if err != nil {
				return usageErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			sinceFilter, sinceYear := sinceClause(since)
			filter := odataAnd("SpatialDimType eq 'COUNTRY'", condClause(regionCode != "", "ParentLocationCode eq "+odataQuote(regionCode)), sinceFilter)
			rows, err := fetchFacts(ctx, c, code, filter, 0)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if err := checkSexFilter(rows, sexCode, code); err != nil {
				return err
			}
			rows, sel := selectSeries(rows, sexCode)
			latest := latestPerSpatial(rows)
			names, err := fetchCountryNames(ctx, c)
			if err != nil {
				names = map[string]string{}
			}
			n, order := top, "top"
			if bottom > 0 {
				n, order = bottom, "bottom"
			}
			if n == 0 {
				n = 10
			}
			res := rankResult{
				Indicator: code, Region: regionCode, Order: order, SinceYear: sinceYear, Series: sel.Series, Other: sel.Alternative,
				Countries: len(latest), Results: buildRanking(latest, names, order == "bottom", n),
			}
			table := make([]map[string]any, 0, len(res.Results))
			for _, e := range res.Results {
				table = append(table, map[string]any{"rank": e.Rank, "country": e.Country, "name": e.Name, "year": e.Year, "value": e.Display})
			}
			return emitRows(cmd.OutOrStdout(), flags, res, table, res.Results)
		},
	}
	cmd.Flags().IntVar(&since, "since", 0, "Only consider years from this one on (default: the last 12 years; -1 = all years, slower)")
	cmd.Flags().StringVar(&region, "region", "", "Limit to one WHO region: AFR, AMR, SEAR, EUR, EMR, WPR")
	cmd.Flags().IntVar(&top, "top", 0, "Show the N highest values (default 10)")
	cmd.Flags().IntVar(&bottom, "bottom", 0, "Show the N lowest values instead of the highest")
	cmd.Flags().StringVar(&sex, "sex", "", "Sex series: both, male or female (default both when the indicator is sex-disaggregated)")
	return cmd
}

// condClause returns clause when ok, else "".
func condClause(ok bool, clause string) string {
	if ok {
		return clause
	}
	return ""
}
