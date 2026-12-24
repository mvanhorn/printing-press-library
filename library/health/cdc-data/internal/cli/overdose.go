// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: VSRR provisional drug overdose deaths (xkb8-kh2a).
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var overdoseIndicators = map[string]string{
	"all":               "Number of Drug Overdose Deaths",
	"opioids":           "Opioids (T40.0-T40.4,T40.6)",
	"synthetic-opioids": "Synthetic opioids, excl. methadone (T40.4)",
	"heroin":            "Heroin (T40.1)",
	"cocaine":           "Cocaine (T40.5)",
	"psychostimulants":  "Psychostimulants with abuse potential (T43.6)",
	"methadone":         "Methadone (T40.3)",
	"natural-opioids":   "Natural & semi-synthetic opioids (T40.2)",
}

type overdosePoint struct {
	State           string   `json:"state"`
	StateName       string   `json:"state_name,omitempty"`
	Period          string   `json:"period"`
	Year            int      `json:"year"`
	Month           string   `json:"month"`
	Deaths          float64  `json:"deaths"`
	PriorYearDeaths *float64 `json:"prior_year_deaths"`
	YoYChangePct    *float64 `json:"yoy_change_pct"`
	PercentComplete string   `json:"percent_complete,omitempty"`
	monthNum        int
}

func newNovelOverdoseCmd(flags *rootFlags) *cobra.Command {
	var flagState string
	var flagIndicator string
	var flagMonths int

	cmd := &cobra.Command{
		Use:   "overdose",
		Short: "See a state's 12-month-ending drug overdose death trend with year-over-year change, or rank every state by change for the latest month.",
		Long: "Use this command for drug overdose death counts and trends by state, from CDC's VSRR provisional counts (xkb8-kh2a).\n" +
			"With --state it returns the 12-month-ending series for the last --months months with year-over-year change.\n" +
			"Without --state it ranks every state by year-over-year change for the latest period. In this dataset NY excludes\n" +
			"New York City, which reports separately as YC.\n" +
			"Do NOT use this command for COVID-19 mortality; use 'covid' instead. Do NOT use it for county health risk measures; use 'places' instead.",
		Example:     "  cdc-data-pp-cli overdose --state OH --months 12 --agent\n  cdc-data-pp-cli overdose --indicator synthetic-opioids",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			indicator, ok := overdoseIndicators[strings.ToLower(flagIndicator)]
			if !ok {
				return usageErr(fmt.Errorf("unknown --indicator %q; use one of: %s", flagIndicator, strings.Join(sortedKeys(overdoseIndicators), ", ")))
			}
			if flagMonths < 1 {
				return usageErr(fmt.Errorf("--months must be at least 1"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "overdose")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			where := "period='12 month-ending' AND indicator=" + soqlString(indicator) + " AND data_value IS NOT NULL"
			if flagState != "" {
				where += " AND state=" + soqlString(strings.ToUpper(flagState))
			} else {
				maxRows, err := sodaRows(ctx, flags, datasetOverdose, map[string]string{"$select": "max(year) AS y", "$where": where})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if len(maxRows) == 0 || cellString(maxRows[0]["y"]) == "" {
					return emitNovel(cmd, flags, []overdosePoint{})
				}
				maxYear, err := strconv.Atoi(cellString(maxRows[0]["y"]))
				if err != nil {
					return fmt.Errorf("unexpected latest year %q from %s", cellString(maxRows[0]["y"]), datasetOverdose)
				}
				where += fmt.Sprintf(" AND year IN (%d,%d)", maxYear-1, maxYear)
			}
			rows, err := sodaRows(ctx, flags, datasetOverdose, map[string]string{
				"$select": "state,state_name,year,month,data_value,percent_complete",
				"$where":  where,
				"$limit":  "10000",
			})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(rows) == 10000 {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: hit the 10000-row query cap; results may be incomplete")
			}
			byState := map[string][]overdosePoint{}
			for _, r := range rows {
				year, _ := strconv.Atoi(cellString(r["year"]))
				m := monthIndex[strings.ToLower(cellString(r["month"]))]
				v, okv := cellFloat(r["data_value"])
				if year == 0 || m == 0 || !okv {
					continue
				}
				st := cellString(r["state"])
				byState[st] = append(byState[st], overdosePoint{
					State: st, StateName: overdoseStateName(st, cellString(r["state_name"])), Year: year, Month: cellString(r["month"]),
					Period: fmt.Sprintf("%04d-%02d", year, m), Deaths: v, PercentComplete: cellString(r["percent_complete"]), monthNum: m,
				})
			}
			for st, pts := range byState {
				idx := map[string]float64{}
				for _, p := range pts {
					idx[p.Period] = p.Deaths
				}
				for i := range pts {
					if prior, ok := idx[fmt.Sprintf("%04d-%02d", pts[i].Year-1, pts[i].monthNum)]; ok {
						pv := prior
						pts[i].PriorYearDeaths = &pv
						pts[i].YoYChangePct = pctChange(pts[i].Deaths, prior)
					}
				}
				sort.Slice(pts, func(a, b int) bool { return pts[a].Period > pts[b].Period })
				byState[st] = pts
			}
			if flagState != "" {
				pts := byState[strings.ToUpper(flagState)]
				if len(pts) > flagMonths {
					pts = pts[:flagMonths]
				}
				if pts == nil {
					pts = []overdosePoint{}
				}
				return emitNovel(cmd, flags, pts)
			}
			// Ranking: the latest period reported for the US total, falling back to the most common latest period.
			latest := ""
			if us := byState["US"]; len(us) > 0 {
				latest = us[0].Period
			} else {
				counts := map[string]int{}
				for _, pts := range byState {
					if len(pts) > 0 {
						counts[pts[0].Period]++
					}
				}
				for p, n := range counts {
					if n > counts[latest] || (n == counts[latest] && p > latest) {
						latest = p
					}
				}
			}
			ranked := []overdosePoint{}
			for st, pts := range byState {
				if st == "US" || len(pts) == 0 {
					continue
				}
				for _, p := range pts {
					if latest == "" || p.Period == latest {
						if p.YoYChangePct != nil {
							ranked = append(ranked, p)
						}
						break
					}
				}
			}
			sort.Slice(ranked, func(a, b int) bool {
				if *ranked[a].YoYChangePct != *ranked[b].YoYChangePct {
					return *ranked[a].YoYChangePct > *ranked[b].YoYChangePct
				}
				return ranked[a].State < ranked[b].State
			})
			return emitNovel(cmd, flags, ranked)
		},
	}
	cmd.Flags().StringVar(&flagState, "state", "", "Two-letter state code (e.g. OH), or US for the national total; omit to rank all states")
	cmd.Flags().StringVar(&flagIndicator, "indicator", "all", "Drug indicator: all, opioids, synthetic-opioids, heroin, cocaine, psychostimulants, methadone, natural-opioids")
	cmd.Flags().IntVar(&flagMonths, "months", 12, "Number of most recent 12-month-ending periods to return with --state")
	return cmd
}

// overdoseStateName disambiguates the VSRR split where NY is New York state
// excluding New York City and YC is New York City on its own.
func overdoseStateName(state, name string) string {
	if strings.EqualFold(state, "NY") {
		return "New York (excl. NYC)"
	}
	return name
}
