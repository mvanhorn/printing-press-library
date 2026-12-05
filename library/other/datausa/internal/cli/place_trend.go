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

// trendPoint is one year of a trend. Change fields compare against the
// previous year that has a value; SpanYears says how many years that covers.
// The yoy_* fields are set only when the span is exactly one year, and
// annualized_pct spreads a multi-year change evenly (compound) over the span.
// A year the API returned with no value is kept with missing=true.
type trendPoint struct {
	Year          int      `json:"year"`
	Value         *float64 `json:"value"`
	Missing       bool     `json:"missing,omitempty"`
	SpanYears     int      `json:"span_years,omitempty"`
	Change        *float64 `json:"change"`
	ChangePct     *float64 `json:"change_pct"`
	AnnualizedPct *float64 `json:"annualized_pct"`
	YoYChange     *float64 `json:"yoy_change"`
	YoYPct        *float64 `json:"yoy_pct"`
}

type placeTrendView struct {
	Place        placeRef     `json:"place"`
	Measure      string       `json:"measure"`
	Cube         string       `json:"cube"`
	Points       []trendPoint `json:"points"`
	FirstYear    int          `json:"first_year"`
	LastYear     int          `json:"last_year"`
	MissingYears []int        `json:"missing_years"`
	TotalPct     *float64     `json:"total_change_pct"`
	CAGRPct      *float64     `json:"cagr_pct"`
}

// buildTrend sorts points by year and fills change fields against the
// previous year that has a value, so a gap is reported as a multi-year
// change, never as year-over-year. MissingYears lists every year between the
// first and last valued year that has no value, whether the API returned a
// null row or skipped the year.
func buildTrend(points []trendPoint) (out []trendPoint, firstYear, lastYear int, missing []int, totalPct, cagrPct *float64) {
	out = append([]trendPoint(nil), points...)
	sort.SliceStable(out, func(a, b int) bool { return out[a].Year < out[b].Year })
	missing = []int{}
	var first, prev *trendPoint
	for i := range out {
		p := &out[i]
		if p.Value == nil {
			p.Missing = true
			continue
		}
		if first == nil {
			first = p
		}
		if prev != nil {
			span := p.Year - prev.Year
			pv, cv := *prev.Value, *p.Value
			d := round(cv-pv, 4)
			p.SpanYears, p.Change = span, &d
			if pv != 0 {
				pct := round((cv-pv)/pv*100, 2)
				p.ChangePct = &pct
			}
			if span > 0 && pv > 0 && cv > 0 {
				a := round((math.Pow(cv/pv, 1/float64(span))-1)*100, 2)
				p.AnnualizedPct = &a
			}
			if span == 1 {
				p.YoYChange, p.YoYPct = p.Change, p.ChangePct
			}
		}
		prev = p
	}
	if first == nil {
		return out, 0, 0, missing, nil, nil
	}
	firstYear, lastYear = first.Year, prev.Year
	have := map[int]bool{}
	for _, p := range out {
		if p.Value != nil {
			have[p.Year] = true
		}
	}
	for y := firstYear + 1; y < lastYear; y++ {
		if !have[y] {
			missing = append(missing, y)
		}
	}
	fv, lv := *first.Value, *prev.Value
	if lastYear > firstYear && fv > 0 && lv > 0 {
		t := round((lv-fv)/fv*100, 2)
		cg := round((math.Pow(lv/fv, 1/float64(lastYear-firstYear))-1)*100, 2)
		totalPct, cagrPct = &t, &cg
	}
	return out, firstYear, lastYear, missing, totalPct, cagrPct
}

// trendChangeLabel renders a point's change for the human table.
func trendChangeLabel(p trendPoint) string {
	switch {
	case p.Missing:
		return "no data"
	case p.ChangePct == nil:
		return ""
	case p.SpanYears == 1:
		return fmt.Sprintf("%+.2f%% YoY", *p.ChangePct)
	case p.AnnualizedPct != nil:
		return fmt.Sprintf("%+.2f%% over %dy (%+.2f%%/yr)", *p.ChangePct, p.SpanYears, *p.AnnualizedPct)
	default:
		return fmt.Sprintf("%+.2f%% over %dy", *p.ChangePct, p.SpanYears)
	}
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
			name := strings.TrimSpace(strings.Join(args, " "))
			if name == "" && !(dryRunOK(flags) && requiredInputWaived()) {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("a place name or GEOID argument is required, e.g. 'place trend Seattle'")))
			}
			m, err := lookupHeadline(flagMeasure)
			if err != nil {
				return dryRunValidationErr(cmd, flags, usageErr(err))
			}
			if flagYears < 2 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--years must be at least 2")))
			}
			if flagLevel != "" {
				if _, err := lookupGeoLevel(flagLevel); err != nil {
					return dryRunValidationErr(cmd, flags, usageErr(err))
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "place trend")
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
			view := placeTrendView{Place: ref, Measure: m.Key, Cube: m.Cube}
			raw := []trendPoint{}
			for _, row := range resp.Data {
				p := trendPoint{Year: intOf(row["Year"])}
				if v, ok := numberOf(row[m.Measure]); ok {
					p.Value = &v
				}
				raw = append(raw, p)
			}
			view.Points, view.FirstYear, view.LastYear, view.MissingYears, view.TotalPct, view.CAGRPct = buildTrend(raw)
			if view.FirstYear == 0 {
				errOut := cmd.ErrOrStderr()
				fmt.Fprintf(errOut, "no %s values for %s (%s) in %s\n", m.Key, terminalText(errOut, ref.Name), terminalText(errOut, ref.ID), m.Cube)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := [][]string{}
				for _, p := range view.Points {
					val := "n/a"
					if p.Value != nil {
						val = formatNumber(*p.Value)
					}
					rows = append(rows, []string{strconv.Itoa(p.Year), val, trendChangeLabel(p)})
				}
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "%s [%s] %s\n", terminalText(out, ref.Name), terminalText(out, ref.ID), m.Label)
				if err := flags.printTable(cmd, []string{"YEAR", "VALUE", "CHANGE"}, rows); err != nil {
					return err
				}
				if len(view.MissingYears) > 0 {
					ys := make([]string, len(view.MissingYears))
					for i, y := range view.MissingYears {
						ys[i] = strconv.Itoa(y)
					}
					fmt.Fprintf(cmd.OutOrStdout(), "No data for %s; changes across a gap cover the whole span.\n", strings.Join(ys, ", "))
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
