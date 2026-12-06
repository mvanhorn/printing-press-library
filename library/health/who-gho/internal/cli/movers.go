// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type moverEntry struct {
	Country   string   `json:"country"`
	Name      string   `json:"name,omitempty"`
	Region    string   `json:"region,omitempty"`
	FromYear  int      `json:"from_year"`
	FromValue float64  `json:"from_value"`
	ToYear    int      `json:"to_year"`
	ToValue   float64  `json:"to_value"`
	Change    float64  `json:"change"`
	PctChange *float64 `json:"pct_change"`
	Fallback  bool     `json:"year_fallback"`

	// sortChange and sortPct hold the unrounded values used for ordering,
	// so display rounding never reorders near-equal movers.
	sortChange float64
	sortPct    *float64
}

type moversResult struct {
	Indicator string       `json:"indicator"`
	From      int          `json:"from"`
	To        int          `json:"to"`
	SortBy    string       `json:"sort_by"`
	Series    string       `json:"series"`
	Other     []string     `json:"other_series,omitempty"`
	Countries int          `json:"countries_compared"`
	Results   []moverEntry `json:"results"`
}

// computeMovers diffs each country's value nearest to from and to (within
// window years) and sorts by absolute change (or percent change).
func computeMovers(rows []ghoFact, from, to, window int, byPct bool) []moverEntry {
	by := map[string][]ghoFact{}
	for _, r := range rows {
		by[r.SpatialDim] = append(by[r.SpatialDim], r)
	}
	out := []moverEntry{}
	for country, rs := range by {
		a, okA := valueNearYear(rs, from, window)
		b, okB := valueNearYear(rs, to, window)
		if !okA || !okB || a.TimeDim >= b.TimeDim {
			continue
		}
		e := moverEntry{
			Country: country, Region: a.ParentLocationCode,
			FromYear: a.TimeDim, FromValue: *a.NumericValue, ToYear: b.TimeDim, ToValue: *b.NumericValue,
			Change:     round2(*b.NumericValue - *a.NumericValue),
			Fallback:   a.TimeDim != from || b.TimeDim != to,
			sortChange: *b.NumericValue - *a.NumericValue,
		}
		if *a.NumericValue != 0 {
			raw := (*b.NumericValue - *a.NumericValue) / *a.NumericValue * 100
			p := round2(raw)
			e.PctChange = &p
			e.sortPct = &raw
		}
		out = append(out, e)
	}
	key := func(e moverEntry) float64 {
		if byPct {
			if e.sortPct == nil {
				return -1
			}
			return math.Abs(*e.sortPct)
		}
		return math.Abs(e.sortChange)
	}
	sort.Slice(out, func(i, j int) bool {
		if key(out[i]) != key(out[j]) {
			return key(out[i]) > key(out[j])
		}
		return out[i].Country < out[j].Country
	})
	return out
}

func newNovelMoversCmd(flags *rootFlags) *cobra.Command {
	var region, sex, sortBy string
	var from, to, top, window int

	cmd := &cobra.Command{
		Use:   "movers <indicator>",
		Short: "Find the countries that changed the most on an indicator between two years.",
		Long: strings.Trim(`
Diff every country's value between two years and sort by the size of the
change. When a country has no value in an exact end year, the nearest year
within --window is used and the row is marked year_fallback.

Use this command for change between two years.
Do NOT use this command for the current level; use 'rank' instead.`, "\n"),
		Example: strings.Trim(`
  who-gho-pp-cli movers WHOSIS_000001 --from 2010 --to 2021 --top 10
  who-gho-pp-cli movers MDG_0000000007 --from 2000 --to 2020 --region AFR --sort pct --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "indicator=WHOSIS_000001;--from=2010;--to=2021;--top=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "movers")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("indicator code is required, e.g. movers WHOSIS_000001 --from 2010 --to 2021"))
			}
			code := args[0]
			if err := validateIndicatorCode(code); err != nil {
				return usageErr(err)
			}
			if from == 0 || to == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--from and --to are required, e.g. --from 2010 --to 2021"))
			}
			if from >= to {
				return usageErr(fmt.Errorf("--from %d must be before --to %d", from, to))
			}
			if top < 0 || window < 0 {
				return usageErr(fmt.Errorf("--top and --window must not be negative"))
			}
			if sortBy != "abs" && sortBy != "pct" {
				return usageErr(fmt.Errorf("invalid --sort %q: use abs or pct", sortBy))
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
			filter := odataAnd(
				"SpatialDimType eq 'COUNTRY'",
				condClause(regionCode != "", "ParentLocationCode eq "+odataQuote(regionCode)),
				"TimeDim ge "+strconv.Itoa(from-window),
				"TimeDim le "+strconv.Itoa(to+window),
			)
			rows, err := fetchFacts(ctx, c, code, filter, 0)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if err := checkSexFilter(rows, sexCode, code); err != nil {
				return err
			}
			rows, sel := selectSeries(rows, sexCode)
			entries := computeMovers(rows, from, to, window, sortBy == "pct")
			if names, err := fetchCountryNames(ctx, c); err == nil {
				for i := range entries {
					entries[i].Name = names[entries[i].Country]
				}
			}
			res := moversResult{Indicator: code, From: from, To: to, SortBy: sortBy, Series: sel.Series, Other: sel.Alternative, Countries: len(entries)}
			n := top
			if n == 0 {
				n = 10
			}
			if len(entries) > n {
				entries = entries[:n]
			}
			res.Results = entries
			table := make([]map[string]any, 0, len(entries))
			for _, e := range entries {
				table = append(table, map[string]any{
					"country": e.Country, "name": e.Name, "from": fmt.Sprintf("%d: %v", e.FromYear, e.FromValue),
					"to": fmt.Sprintf("%d: %v", e.ToYear, e.ToValue), "change": e.Change, "pct": floatOrNil(e.PctChange),
				})
			}
			return emitRows(cmd.OutOrStdout(), flags, res, table, res.Results)
		},
	}
	cmd.Flags().IntVar(&from, "from", 0, "Start year (required)")
	cmd.Flags().IntVar(&to, "to", 0, "End year (required)")
	cmd.Flags().IntVar(&window, "window", 2, "Years either side of --from/--to to search when the exact year is missing")
	cmd.Flags().IntVar(&top, "top", 0, "Show the N biggest movers (default 10)")
	cmd.Flags().StringVar(&region, "region", "", "Limit to one WHO region: AFR, AMR, SEAR, EUR, EMR, WPR")
	cmd.Flags().StringVar(&sex, "sex", "", "Sex series: both, male or female (default both when available)")
	cmd.Flags().StringVar(&sortBy, "sort", "abs", "Sort by absolute change (abs) or percent change (pct)")
	return cmd
}
