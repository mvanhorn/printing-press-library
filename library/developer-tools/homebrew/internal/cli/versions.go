// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type versionRow struct {
	Name         string   `json:"name"`
	Stable       string   `json:"stable"`
	Aliases      []string `json:"aliases,omitempty"`
	KegOnly      bool     `json:"keg_only"`
	Deprecated   bool     `json:"deprecated"`
	Disabled     bool     `json:"disabled"`
	Date         string   `json:"deprecation_or_disable_date,omitempty"`
	Installs30d  int      `json:"installs_30d"`
	Installs365d int      `json:"installs_365d"`
}

func newNovelVersionsCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{
		Use:   "versions <base>",
		Short: "List every name@X version of a formula family with stable version, deprecation and installs.",
		Long: "Group a versioned formula family (python, node, postgresql, openssl, ...) from the synced catalog: the unversioned " +
			"formula, every name@X member, which one owns the bare alias, stable versions, deprecation or disable dates, and installs over 30 and 365 days.\n\n" +
			"Use this command to pick a version within one name@X formula family. Do NOT use this command to compare unrelated packages; use 'compare' instead.",
		Example:     "  homebrew-pp-cli versions python --agent\n  homebrew-pp-cli versions postgresql",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "name=python"},
		Args:        cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "versions")
			}
			if len(args) != 1 {
				return usageErr(fmt.Errorf("versions needs a family name, e.g. versions python"))
			}
			cat, closeFn, err := openSyncedCatalog(cmd, flags, dbPath, true, false)
			if err != nil {
				return err
			}
			defer closeFn()
			var i30, i365 map[string]int
			if c, err := flags.newClient(); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: install analytics unavailable: %v\n", err)
			} else {
				if i30, err = fetchGroupedCounts(cmd.Context(), c, "install", "30d"); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: install analytics unavailable: %v\n", err)
				} else if i365, err = fetchGroupedCounts(cmd.Context(), c, "install", "365d"); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: 365d install analytics unavailable: %v\n", err)
				}
			}
			rows := versionFamily(cat, args[0], i30, i365)
			if len(rows) == 0 {
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					if err := printJSONFiltered(cmd.OutOrStdout(), rows, flags); err != nil {
						return err
					}
				}
				return notFoundErr(fmt.Errorf("no formula family named %q in the synced catalog", args[0]))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				state := "current"
				if r.Disabled {
					state = "disabled"
				} else if r.Deprecated {
					state = "deprecated"
				}
				table = append(table, map[string]any{"name": r.Name, "stable": r.Stable, "aliases": strings.Join(r.Aliases, ","),
					"state": state, "date": r.Date, "installs_30d": r.Installs30d, "installs_365d": r.Installs365d})
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

// versionFamily returns base and every base@X formula, newest first.
func versionFamily(cat *brewCatalog, base string, i30, i365 map[string]int) []versionRow {
	base = strings.TrimSpace(base)
	if i := strings.Index(base, "@"); i > 0 {
		base = base[:i]
	}
	rows := make([]versionRow, 0)
	for name, f := range cat.Formulae {
		if name != base && !strings.HasPrefix(name, base+"@") {
			continue
		}
		r := versionRow{Name: name, Stable: f.Versions.Stable, Aliases: f.Aliases, KegOnly: f.KegOnly,
			Deprecated: f.Deprecated, Disabled: f.Disabled, Date: firstNonEmpty(f.DisableDate, f.DeprecationDate),
			Installs30d: i30[name], Installs365d: i365[name]}
		rows = append(rows, r)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i].Name, rows[j].Name
		if versionLess(b, a) {
			return true
		}
		if versionLess(a, b) {
			return false
		}
		return a < b
	})
	return rows
}

// versionLess orders name@X suffixes numerically (python@3.9 < python@3.13);
// the unversioned base sorts last-first via its empty suffix.
func versionLess(a, b string) bool {
	sa, sb := suffixParts(a), suffixParts(b)
	for i := 0; i < len(sa) && i < len(sb); i++ {
		if sa[i] != sb[i] {
			return sa[i] < sb[i]
		}
	}
	return len(sa) < len(sb)
}

func suffixParts(name string) []int {
	i := strings.Index(name, "@")
	if i < 0 {
		return []int{1 << 30}
	}
	parts := strings.Split(name[i+1:], ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n := 0
		_, _ = fmt.Sscanf(p, "%d", &n) // non-numeric suffix parts sort as 0
		out = append(out, n)
	}
	return out
}
