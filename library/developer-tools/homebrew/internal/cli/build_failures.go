// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

type buildFailureRow struct {
	Formula     string  `json:"formula"`
	BuildErrors int     `json:"build_errors"`
	Installs    int     `json:"installs"`
	Rate        float64 `json:"error_rate"`
}

func newNovelBuildFailuresCmd(flags *rootFlags) *cobra.Command {
	var days string
	var minInstalls, limit int
	cmd := &cobra.Command{
		Use:   "build-failures",
		Short: "Rank formulae by build errors per install instead of raw error counts.",
		Long: "Join Homebrew's build-error and install analytics for the same window and rank core formulae by " +
			"build errors per install, so fragile formulae surface instead of whichever is most popular. " +
			"Homebrew publishes build-error analytics for the 30d window only.",
		Example:     "  homebrew-pp-cli build-failures --days 30d --min-installs 500 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "build-failures")
			}
			if days != "30d" {
				return usageErr(fmt.Errorf("--days: Homebrew publishes build-error analytics for 30d only"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			errs, err := fetchGroupedCounts(cmd.Context(), c, "build-error", days)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			inst, err := fetchGroupedCounts(cmd.Context(), c, "install", days)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			rows := rankBuildFailures(errs, inst, minInstalls)
			if limit > 0 && len(rows) > limit {
				rows = rows[:limit]
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No formulae meet the --min-installs threshold with build errors.")
				return nil
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				table = append(table, map[string]any{"formula": r.Formula, "build_errors": r.BuildErrors, "installs": r.Installs, "error_rate": fmt.Sprintf("%.2f%%", r.Rate*100)})
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().StringVar(&days, "days", "30d", "Analytics window (build-error data is published for 30d)")
	cmd.Flags().IntVar(&minInstalls, "min-installs", 100, "Ignore formulae with fewer installs in the window")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum rows to return (0 for all)")
	return cmd
}

func rankBuildFailures(errs, inst map[string]int, minInstalls int) []buildFailureRow {
	rows := make([]buildFailureRow, 0)
	for name, e := range errs {
		n := inst[name]
		if e <= 0 || n <= 0 || n < minInstalls {
			continue
		}
		rows = append(rows, buildFailureRow{Formula: name, BuildErrors: e, Installs: n, Rate: round4(float64(e) / float64(n))})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Rate != rows[j].Rate {
			return rows[i].Rate > rows[j].Rate
		}
		return rows[i].Formula < rows[j].Formula
	})
	return rows
}
