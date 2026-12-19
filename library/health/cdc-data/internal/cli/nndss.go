// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: NNDSS weekly notifiable disease tables (x9gk-5huc).
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type nndssRow struct {
	Area           string   `json:"area"`
	Disease        string   `json:"disease"`
	Year           string   `json:"year"`
	Week           int      `json:"week"`
	CurrentWeek    *float64 `json:"current_week"`
	Prev52WeekMax  *float64 `json:"prev_52_week_max"`
	YTD            *float64 `json:"ytd"`
	PriorYTD       *float64 `json:"prior_ytd"`
	Above52WeekMax bool     `json:"above_52_week_max"`
	YTDChangePct   *float64 `json:"ytd_change_pct"`
}

func optFloat(v any) *float64 {
	if f, ok := cellFloat(v); ok {
		return &f
	}
	return nil
}

func newNovelNndssCmd(flags *rootFlags) *cobra.Command {
	var flagDisease string
	var flagArea string
	var flagYear string
	var flagWeek string
	var flagSignalsOnly bool
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "nndss",
		Short: "Read the latest NNDSS weekly notifiable disease counts with labeled columns and flags for weeks above the 52-week max.",
		Long: "Reads CDC's NNDSS weekly tables (x9gk-5huc) for one MMWR week (the latest by default), relabels the m1-m4 columns as\n" +
			"current_week, prev_52_week_max, ytd and prior_ytd, and flags rows where the current week exceeds the previous 52-week max\n" +
			"and the year-to-date change against the prior year.",
		Example:     "  cdc-data-pp-cli nndss --disease measles --agent\n  cdc-data-pp-cli nndss --area WASHINGTON --signals-only",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if flagWeek != "" && flagWeek != "latest" {
				if w, err := strconv.Atoi(flagWeek); err != nil || w < 1 {
					return usageErr(fmt.Errorf("--week must be a positive number or 'latest', got %q", flagWeek))
				}
			}
			if flagLimit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 or greater, got %d", flagLimit))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "nndss")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			year := flagYear
			if year == "" {
				r, err := sodaRows(ctx, flags, datasetNNDSS, map[string]string{"$select": "max(year) AS y"})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if len(r) > 0 {
					year = cellString(r[0]["y"])
				}
			}
			week := flagWeek
			if week == "" || week == "latest" {
				r, err := sodaRows(ctx, flags, datasetNNDSS, map[string]string{"$select": "max(week) AS w", "$where": "year=" + soqlString(year)})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if len(r) > 0 {
					week = cellString(r[0]["w"])
				}
			}
			if week == "" {
				return notFoundErr(fmt.Errorf("no NNDSS data for year %q", year))
			}
			if _, err := strconv.Atoi(week); err != nil {
				return usageErr(fmt.Errorf("--week must be a number or 'latest', got %q", week))
			}
			where := "year=" + soqlString(year) + " AND week=" + week
			if flagDisease != "" {
				where += " AND upper(label) LIKE " + soqlString("%"+strings.ToUpper(flagDisease)+"%")
			}
			area := strings.ToUpper(flagArea)
			switch area {
			case "ALL":
			case "", "US", "U.S.", "US RESIDENTS", "U.S. RESIDENTS":
				// The national row is spelled "US RESIDENTS" in older years and "U.S. Residents" in newer ones.
				where += " AND upper(states) IN ('US RESIDENTS','U.S. RESIDENTS')"
			default:
				where += " AND upper(states)=" + soqlString(area)
			}
			rows, err := sodaRows(ctx, flags, datasetNNDSS, map[string]string{
				"$select": "states,label,year,week,m1,m2,m3,m4",
				"$where":  where,
				"$limit":  "50000",
			})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(rows) == 50000 {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: hit the 50000-row query cap; narrow with --disease or --area")
			}
			out := []nndssRow{}
			for _, r := range rows {
				w, _ := strconv.Atoi(cellString(r["week"]))
				row := nndssRow{
					Area: cellString(r["states"]), Disease: cellString(r["label"]), Year: cellString(r["year"]), Week: w,
					CurrentWeek: optFloat(r["m1"]), Prev52WeekMax: optFloat(r["m2"]), YTD: optFloat(r["m3"]), PriorYTD: optFloat(r["m4"]),
				}
				if row.CurrentWeek != nil && row.Prev52WeekMax != nil && *row.CurrentWeek > *row.Prev52WeekMax {
					row.Above52WeekMax = true
				}
				if row.YTD != nil && row.PriorYTD != nil {
					row.YTDChangePct = pctChange(*row.YTD, *row.PriorYTD)
				}
				if flagSignalsOnly && !row.Above52WeekMax && (row.YTDChangePct == nil || *row.YTDChangePct <= 0) {
					continue
				}
				out = append(out, row)
			}
			sort.SliceStable(out, func(a, b int) bool {
				if out[a].Above52WeekMax != out[b].Above52WeekMax {
					return out[a].Above52WeekMax
				}
				ca, cb := 0.0, 0.0
				if out[a].CurrentWeek != nil {
					ca = *out[a].CurrentWeek
				}
				if out[b].CurrentWeek != nil {
					cb = *out[b].CurrentWeek
				}
				return ca > cb
			})
			if flagLimit > 0 && len(out) > flagLimit {
				out = out[:flagLimit]
			}
			return emitNovel(cmd, flags, out)
		},
	}
	cmd.Flags().StringVar(&flagDisease, "disease", "", "Disease label contains (case-insensitive), e.g. measles, pertussis, lyme")
	cmd.Flags().StringVar(&flagArea, "area", "US", "Reporting area as written in NNDSS (e.g. Washington, New England), US for the national total, ALL for every area")
	cmd.Flags().StringVar(&flagYear, "year", "", "MMWR year (default: latest)")
	cmd.Flags().StringVar(&flagWeek, "week", "latest", "MMWR week number, or latest")
	cmd.Flags().BoolVar(&flagSignalsOnly, "signals-only", false, "Only rows above the 52-week max or with year-to-date increases")
	cmd.Flags().IntVar(&flagLimit, "limit", 50, "Max rows to return (0 for all)")
	return cmd
}
