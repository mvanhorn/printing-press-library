// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: weekly COVID-19 deaths by state (r8kw-7aab).
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type covidWeek struct {
	WeekEnding              string   `json:"week_ending"`
	MMWRWeek                string   `json:"mmwr_week"`
	CovidDeaths             *float64 `json:"covid_19_deaths"`
	TotalDeaths             *float64 `json:"total_deaths"`
	PercentOfExpectedDeaths *float64 `json:"percent_of_expected_deaths"`
}

type covidSummary struct {
	State             string      `json:"state"`
	DataAsOf          string      `json:"data_as_of"`
	Last4CovidDeaths  float64     `json:"last_4_weeks_covid_deaths"`
	Prior4CovidDeaths float64     `json:"prior_4_weeks_covid_deaths"`
	ChangePct         *float64    `json:"change_pct"`
	Last4Suppressed   int         `json:"last_4_weeks_suppressed"`
	Prior4Suppressed  int         `json:"prior_4_weeks_suppressed"`
	Weeks             []covidWeek `json:"weeks"`
}

func newNovelCovidCmd(flags *rootFlags) *cobra.Command {
	var flagState string
	var flagWeeks int

	cmd := &cobra.Command{
		Use:   "covid",
		Short: "Weekly COVID-19 deaths and percent of expected deaths for a state, with the change over the prior four weeks.",
		Long: "Use this command for weekly COVID-19 death counts and excess-death percentage by state, from CDC's provisional weekly\n" +
			"counts (r8kw-7aab). Recent weeks are provisional and incomplete (check percent_of_expected_deaths), and counts of 1-9\n" +
			"are suppressed (shown as null). change_pct compares the last 4 weeks with the 4 before and is null when either window\n" +
			"has a suppressed week or fewer than 4 weeks. --csv emits the weekly rows only.\n" +
			"Do NOT use this command for overdose deaths; use 'overdose' instead.",
		Example:     "  cdc-data-pp-cli covid --state Washington --weeks 12",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if flagWeeks < 1 {
				return usageErr(fmt.Errorf("--weeks must be at least 1"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "covid")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			fetch := flagWeeks
			if fetch < 8 {
				fetch = 8
			}
			rows, err := sodaRows(ctx, flags, datasetCovid, map[string]string{
				"$select": "data_as_of,state,mmwr_week,week_ending_date,covid_19_deaths,total_deaths,percent_of_expected_deaths",
				"$where":  "`group`='By Week' AND upper(state)=" + soqlString(strings.ToUpper(flagState)),
				"$order":  "week_ending_date DESC",
				"$limit":  fmt.Sprint(fetch),
			})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(rows) == 0 {
				return notFoundErr(fmt.Errorf("no weekly rows for state %q; use the full state name (e.g. Washington, New York City) or United States", flagState))
			}
			out := covidSummary{State: flagState, Weeks: []covidWeek{}}
			for i, r := range rows {
				if i == 0 {
					out.State = cellString(r["state"])
					out.DataAsOf = strings.TrimSuffix(cellString(r["data_as_of"]), "T00:00:00.000")
				}
				w := covidWeek{
					WeekEnding: strings.TrimSuffix(cellString(r["week_ending_date"]), "T00:00:00.000"), MMWRWeek: cellString(r["mmwr_week"]),
					CovidDeaths: optFloat(r["covid_19_deaths"]), TotalDeaths: optFloat(r["total_deaths"]), PercentOfExpectedDeaths: optFloat(r["percent_of_expected_deaths"]),
				}
				switch {
				case i < 4 && w.CovidDeaths != nil:
					out.Last4CovidDeaths += *w.CovidDeaths
				case i < 4:
					out.Last4Suppressed++
				case i < 8 && w.CovidDeaths != nil:
					out.Prior4CovidDeaths += *w.CovidDeaths
				case i < 8:
					out.Prior4Suppressed++
				}
				if i < flagWeeks {
					out.Weeks = append(out.Weeks, w)
				}
			}
			if len(rows) >= 8 && out.Last4Suppressed == 0 && out.Prior4Suppressed == 0 {
				out.ChangePct = pctChange(out.Last4CovidDeaths, out.Prior4CovidDeaths)
			}
			return emitNovel(cmd, flags, out)
		},
	}
	cmd.Flags().StringVar(&flagState, "state", "United States", "State name as CDC writes it (e.g. Washington, New York City), or United States")
	cmd.Flags().IntVar(&flagWeeks, "weeks", 12, "Number of most recent weeks to return")
	return cmd
}
