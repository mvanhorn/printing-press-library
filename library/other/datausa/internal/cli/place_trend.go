// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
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

type trendPoint struct {
	Year      int      `json:"year"`
	Value     float64  `json:"value"`
	YoYChange *float64 `json:"yoy_change"`
	YoYPct    *float64 `json:"yoy_pct"`
}

type placeTrendView struct {
	Place     placeRef     `json:"place"`
	Measure   string       `json:"measure"`
	Cube      string       `json:"cube"`
	Points    []trendPoint `json:"points"`
	FirstYear int          `json:"first_year"`
	LastYear  int          `json:"last_year"`
	TotalPct  *float64     `json:"total_change_pct"`
	CAGRPct   *float64     `json:"cagr_pct"`
}

func newNovelPlaceTrendCmd(flags *rootFlags) *cobra.Command {
	var flagMeasure string
	var flagYears int
	var flagLevel string

	cmd := &cobra.Command{
		Use:   "trend [name]",
		Short: "One place's measure over the last N years with year-over-year change and CAGR.",
		Long: strings.Trim(`
Pull the last N years of one headline measure for one place from its ACS
5-year cube and add year-over-year change, total change and compound annual
growth rate (CAGR).

Use this command to see one place's measure over time. Do NOT use it to compare places in a single year; use 'place compare' instead.`, "\n"),
		Example: strings.Trim(`
  datausa-pp-cli place trend Spokane --measure population --years 10 --agent
  datausa-pp-cli place trend "Boise City, ID" --measure income
  datausa-pp-cli place trend Texas --level state --measure property-value --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "name=Seattle"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "place trend")
			}
			name := strings.TrimSpace(strings.Join(args, " "))
			if name == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a place name or GEOID argument is required, e.g. 'place trend Seattle'"))
			}
			m, err := lookupHeadline(flagMeasure)
			if err != nil {
				return usageErr(err)
			}
			if flagYears < 2 {
				return usageErr(fmt.Errorf("--years must be at least 2"))
			}
			if flagLevel != "" {
				if _, err := lookupGeoLevel(flagLevel); err != nil {
					return usageErr(err)
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			ref, err := resolvePlace(ctx, c, name, flagLevel)
			if err != nil {
				return err
			}
			resp, err := queryData(ctx, c, map[string]string{
				"cube":       m.Cube,
				"drilldowns": ref.Level + ",Year",
				"measures":   m.Measure,
				"include":    ref.Level + ":" + ref.ID,
				"time":       "Year.latest." + strconv.Itoa(flagYears),
			})
			if err != nil {
				return err
			}
			view := placeTrendView{Place: ref, Measure: m.Key, Cube: m.Cube, Points: []trendPoint{}}
			for _, row := range resp.Data {
				v, ok := numberOf(row[m.Measure])
				if !ok {
					continue
				}
				view.Points = append(view.Points, trendPoint{Year: intOf(row["Year"]), Value: v})
			}
			sort.Slice(view.Points, func(a, b int) bool { return view.Points[a].Year < view.Points[b].Year })
			for i := 1; i < len(view.Points); i++ {
				prev, cur := view.Points[i-1].Value, view.Points[i].Value
				d := round(cur-prev, 4)
				view.Points[i].YoYChange = &d
				if prev != 0 {
					p := round((cur-prev)/prev*100, 2)
					view.Points[i].YoYPct = &p
				}
			}
			if n := len(view.Points); n > 0 {
				first, last := view.Points[0], view.Points[n-1]
				view.FirstYear, view.LastYear = first.Year, last.Year
				if n > 1 && first.Value > 0 && last.Value > 0 && last.Year > first.Year {
					t := round((last.Value-first.Value)/first.Value*100, 2)
					cg := round((math.Pow(last.Value/first.Value, 1/float64(last.Year-first.Year))-1)*100, 2)
					view.TotalPct, view.CAGRPct = &t, &cg
				}
			} else {
				fmt.Fprintf(cmd.ErrOrStderr(), "no %s values for %s (%s) in %s\n", m.Key, ref.Name, ref.ID, m.Cube)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := [][]string{}
				for _, p := range view.Points {
					yoy := ""
					if p.YoYPct != nil {
						yoy = fmt.Sprintf("%+.2f%%", *p.YoYPct)
					}
					rows = append(rows, []string{strconv.Itoa(p.Year), formatNumber(p.Value), yoy})
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s [%s] %s\n", ref.Name, ref.ID, m.Label)
				if err := flags.printTable(cmd, []string{"YEAR", "VALUE", "YOY"}, rows); err != nil {
					return err
				}
				if view.CAGRPct != nil {
					fmt.Fprintf(cmd.OutOrStdout(), "CAGR %d-%d: %.2f%%\n", view.FirstYear, view.LastYear, *view.CAGRPct)
				}
				return nil
			}
			return flags.printJSON(cmd, view)
		},
	}
	cmd.Flags().StringVar(&flagMeasure, "measure", "population", "Measure to trend: population, median_household_income, median_property_value or wage_gini")
	cmd.Flags().IntVar(&flagYears, "years", 10, "Number of most recent years to include")
	cmd.Flags().StringVar(&flagLevel, "level", "", "Resolve the name at one geography level: place, county, msa, state, congressional-district or nation")
	return cmd
}
