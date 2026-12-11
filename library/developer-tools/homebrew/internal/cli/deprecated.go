// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"sort"
	"time"

	"github.com/spf13/cobra"
)

type deprecatedRow struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	State       string `json:"state"`
	Date        string `json:"date,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Replacement string `json:"replacement,omitempty"`
	Installs30d *int   `json:"installs_30d"`
}

func newNovelDeprecatedCmd(flags *rootFlags) *cobra.Command {
	var disabledOnly, withReplacement bool
	var kind, sortBy, since, dbPath string
	var limit int
	cmd := &cobra.Command{
		Use:   "deprecated",
		Short: "List every deprecated or disabled formula and cask with reason, date and replacement, ranked by installs.",
		Long: "List deprecated and disabled formulae and casks from the synced catalog with reason, date and replacement, " +
			"joined with 30-day install counts so the packages people still use come first.\n\n" +
			"Use this command to list deprecated or disabled packages across the whole catalog. Do NOT use this command to check your own Brewfile; use 'audit' instead.",
		Example:     "  homebrew-pp-cli deprecated --disabled --sort installs --agent\n  homebrew-pp-cli deprecated --type cask --with-replacement --limit 20",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "deprecated")
			}
			if kind != "all" && kind != "formula" && kind != "cask" {
				return usageErr(fmt.Errorf("--type must be all, formula or cask"))
			}
			if sortBy != "installs" && sortBy != "date" && sortBy != "name" {
				return usageErr(fmt.Errorf("--sort must be installs, date or name"))
			}
			var cutoff string
			if since != "" {
				d, err := parseDayDuration(since)
				if err != nil {
					return usageErr(err)
				}
				cutoff = time.Now().Add(-d).Format("2006-01-02")
			}
			cat, closeFn, err := openSyncedCatalog(cmd, flags, dbPath, kind != "cask", kind != "formula")
			if err != nil {
				return err
			}
			defer closeFn()
			// Local mode never contacts the API; install counts are then
			// reported as unknown (null) rather than 0.
			var fInst, cInst map[string]int
			if kind != "cask" {
				fInst = optionalGroupedCounts(cmd, flags, "install", "30d")
			}
			if kind != "formula" {
				cInst = optionalGroupedCounts(cmd, flags, "cask-install", "30d")
			}
			if sortBy == "installs" && ((kind != "cask" && fInst == nil) || (kind != "formula" && cInst == nil)) {
				fmt.Fprintln(cmd.ErrOrStderr(), "note: install counts are unknown, so --sort installs cannot rank those rows; they fall back to name order")
			}
			rows := collectDeprecated(cat, kind, disabledOnly, withReplacement, cutoff, fInst, cInst)
			sortDeprecated(rows, sortBy)
			if limit > 0 && len(rows) > limit {
				rows = rows[:limit]
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No deprecated or disabled packages match.")
				return nil
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				table = append(table, map[string]any{"name": r.Name, "kind": r.Kind, "state": r.State, "date": r.Date,
					"replacement": r.Replacement, "installs_30d": countCell(r.Installs30d), "reason": r.Reason})
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().BoolVar(&disabledOnly, "disabled", false, "Only show disabled packages (no longer installable)")
	cmd.Flags().BoolVar(&withReplacement, "with-replacement", false, "Only show packages that name a replacement")
	cmd.Flags().StringVar(&kind, "type", "all", "Package type: all, formula or cask")
	cmd.Flags().StringVar(&sortBy, "sort", "installs", "Sort by installs (30d, descending), date (newest first) or name")
	cmd.Flags().StringVar(&since, "since", "", "Only packages deprecated or disabled within this window, e.g. 90d")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum rows to return (0 for all)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

func parseDayDuration(s string) (time.Duration, error) {
	var n int
	var unit string
	if _, err := fmt.Sscanf(s, "%d%s", &n, &unit); err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid --since %q: use a value like 30d, 12w or 24h", s)
	}
	switch unit {
	case "d":
		return time.Duration(n) * 24 * time.Hour, nil
	case "w":
		return time.Duration(n) * 7 * 24 * time.Hour, nil
	case "h":
		return time.Duration(n) * time.Hour, nil
	}
	return 0, fmt.Errorf("invalid --since %q: use a value like 30d, 12w or 24h", s)
}

func collectDeprecated(cat *brewCatalog, kind string, disabledOnly, withReplacement bool, cutoff string, fInst, cInst map[string]int) []deprecatedRow {
	rows := make([]deprecatedRow, 0)
	keep := func(r deprecatedRow) {
		if disabledOnly && r.State != "disabled" {
			return
		}
		if withReplacement && r.Replacement == "" {
			return
		}
		if cutoff != "" && (r.Date == "" || r.Date < cutoff) {
			return
		}
		rows = append(rows, r)
	}
	if kind != "cask" {
		for name, f := range cat.Formulae {
			if f.Disabled {
				keep(deprecatedRow{name, "formula", "disabled", f.DisableDate, f.DisableReason, firstNonEmpty(f.DisableReplacementFormula, f.DisableReplacementCask), countOrNil(fInst, name)})
			} else if f.Deprecated {
				keep(deprecatedRow{name, "formula", "deprecated", f.DeprecationDate, f.DeprecationReason, firstNonEmpty(f.DeprecationReplacementFormula, f.DeprecationReplacementCask), countOrNil(fInst, name)})
			}
		}
	}
	if kind != "formula" {
		for token, c := range cat.Casks {
			if c.Disabled {
				keep(deprecatedRow{token, "cask", "disabled", c.DisableDate, c.DisableReason, firstNonEmpty(c.DisableReplacementCask, c.DisableReplacementFormula), countOrNil(cInst, token)})
			} else if c.Deprecated {
				keep(deprecatedRow{token, "cask", "deprecated", c.DeprecationDate, c.DeprecationReason, firstNonEmpty(c.DeprecationReplacementCask, c.DeprecationReplacementFormula), countOrNil(cInst, token)})
			}
		}
	}
	return rows
}

func sortDeprecated(rows []deprecatedRow, by string) {
	sort.SliceStable(rows, func(i, j int) bool {
		switch by {
		case "installs":
			if a, b := countValue(rows[i].Installs30d), countValue(rows[j].Installs30d); a != b {
				return a > b
			}
		case "date":
			if rows[i].Date != rows[j].Date {
				return rows[i].Date > rows[j].Date
			}
		}
		return rows[i].Name < rows[j].Name
	})
}
