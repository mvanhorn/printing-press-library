// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

type trendRow struct {
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	RecentInstalls int     `json:"recent_installs"`
	BaseInstalls   int     `json:"baseline_installs"`
	RecentPerDay   float64 `json:"recent_per_day"`
	BasePerDay     float64 `json:"baseline_per_day"`
	Momentum       float64 `json:"momentum"`
}

func newNovelTrendingCmd(flags *rootFlags) *cobra.Command {
	var window, vs, kind string
	var minInstalls, limit int
	var falling bool
	cmd := &cobra.Command{
		Use:   "trending",
		Short: "Find packages whose recent install rate is rising or falling against the longer window.",
		Long: "Compare per-day install rates between a recent window and a longer baseline window. Momentum above 1 means " +
			"installs per day are rising; below 1 means they are falling. Formula rates use install-on-request events so " +
			"dependency churn does not dominate.",
		Example:     "  homebrew-pp-cli trending --window 30d --vs 365d --min-installs 1000 --agent\n  homebrew-pp-cli trending --type cask --falling --limit 10",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "trending")
			}
			if !validBrewDays(window) || !validBrewDays(vs) || brewDaysNumber(window) >= brewDaysNumber(vs) {
				return usageErr(fmt.Errorf("--window must be a shorter published window than --vs (30d, 90d, 365d)"))
			}
			if kind != "formula" && kind != "cask" {
				return usageErr(fmt.Errorf("--type must be formula or cask"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			category := "install-on-request"
			if kind == "cask" {
				category = "cask-install"
			}
			recent, err := fetchGroupedCounts(cmd.Context(), c, category, window)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			base, err := fetchGroupedCounts(cmd.Context(), c, category, vs)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			rows := rankTrending(recent, base, kind, brewDaysNumber(window), brewDaysNumber(vs), minInstalls, falling)
			if limit > 0 && len(rows) > limit {
				rows = rows[:limit]
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No packages meet the --min-installs threshold.")
				return nil
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				table = append(table, map[string]any{"name": r.Name, "recent_per_day": fmt.Sprintf("%.1f", r.RecentPerDay),
					"baseline_per_day": fmt.Sprintf("%.1f", r.BasePerDay), "momentum": fmt.Sprintf("%.2fx", r.Momentum)})
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().StringVar(&window, "window", "30d", "Recent window: 30d or 90d")
	cmd.Flags().StringVar(&vs, "vs", "365d", "Baseline window: 90d or 365d (must be longer than --window)")
	cmd.Flags().StringVar(&kind, "type", "formula", "Package type: formula or cask")
	cmd.Flags().IntVar(&minInstalls, "min-installs", 1000, "Ignore packages with fewer recent-window installs")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum rows to return (0 for all)")
	cmd.Flags().BoolVar(&falling, "falling", false, "Rank the fastest-falling packages instead of the fastest-rising")
	return cmd
}

func rankTrending(recent, base map[string]int, kind string, wDays, vDays float64, minInstalls int, falling bool) []trendRow {
	rows := make([]trendRow, 0)
	for name, r := range recent {
		b := base[name]
		if r < minInstalls || b <= 0 {
			continue
		}
		rp, bp := float64(r)/wDays, float64(b)/vDays
		rows = append(rows, trendRow{Name: name, Kind: kind, RecentInstalls: r, BaseInstalls: b,
			RecentPerDay: round4(rp), BasePerDay: round4(bp), Momentum: round4(rp / bp)})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Momentum != rows[j].Momentum {
			if falling {
				return rows[i].Momentum < rows[j].Momentum
			}
			return rows[i].Momentum > rows[j].Momentum
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}
