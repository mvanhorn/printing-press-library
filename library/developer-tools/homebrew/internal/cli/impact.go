// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

type impactDependent struct {
	Name        string `json:"name"`
	Depth       int    `json:"depth"`
	Via         string `json:"via"`
	Installs30d *int   `json:"installs_30d"`
	Deprecated  bool   `json:"deprecated,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
}

type impactReport struct {
	Formula              string            `json:"formula"`
	DirectDependents     int               `json:"direct_dependents"`
	TransitiveDependents int               `json:"transitive_dependents"`
	AnalyticsAvailable   bool              `json:"analytics_available"`
	TotalInstalls30d     *int              `json:"dependent_installs_30d"`
	OwnInstalls30d       *int              `json:"own_installs_30d"`
	DeprecatedDependents int               `json:"deprecated_or_disabled_dependents"`
	Dependents           []impactDependent `json:"dependents"`
}

func newNovelImpactCmd(flags *rootFlags) *cobra.Command {
	var includeBuild bool
	var limit int
	var dbPath string
	cmd := &cobra.Command{
		Use:   "impact <formula>",
		Short: "Size the blast radius of a library change: every transitive dependent with its install count.",
		Long: "Walk reverse dependencies of a formula across the whole synced catalog (not just installed packages) and weight each " +
			"dependent by its 30-day installs. Shows direct and transitive dependent counts, total installs behind the library, " +
			"and how many dependents are deprecated or disabled.\n\n" +
			"Use this command to size the install-weighted blast radius of changing a library. Do NOT use this command for a plain list of dependents; use 'uses' instead.",
		Example:     "  homebrew-pp-cli impact openssl@3 --agent\n  homebrew-pp-cli impact libpng --limit 10",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "name=jpeg-turbo"},
		Args:        cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "impact")
			}
			if len(args) != 1 {
				return usageErr(fmt.Errorf("impact needs one formula name, e.g. impact openssl@3"))
			}
			cat, closeFn, err := openSyncedCatalog(cmd, flags, dbPath, true, false)
			if err != nil {
				return err
			}
			defer closeFn()
			name, ok := cat.resolveFormula(args[0])
			if !ok {
				return notFoundErr(fmt.Errorf("formula %q not found in the synced catalog", args[0]))
			}
			// Local mode never contacts the API; install counts are then
			// reported as unknown (null) rather than 0.
			inst := optionalGroupedCounts(cmd, flags, "install", "30d")
			report := buildImpact(cat, name, includeBuild, inst)
			if limit > 0 && len(report.Dependents) > limit {
				report.Dependents = report.Dependents[:limit]
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: %d direct, %d transitive dependents, %v dependent installs (30d), %d deprecated/disabled\n\n",
				report.Formula, report.DirectDependents, report.TransitiveDependents, countCell(report.TotalInstalls30d), report.DeprecatedDependents)
			if len(report.Dependents) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No formulae depend on it.")
				return nil
			}
			table := make([]map[string]any, 0, len(report.Dependents))
			for _, d := range report.Dependents {
				table = append(table, map[string]any{"name": d.Name, "depth": d.Depth, "via": d.Via, "installs_30d": countCell(d.Installs30d), "deprecated": d.Deprecated || d.Disabled})
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().BoolVar(&includeBuild, "include-build", false, "Also count formulae that need it only as a build dependency")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum dependents to list (totals always cover all; 0 for all)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

func buildImpact(cat *brewCatalog, name string, includeBuild bool, inst map[string]int) impactReport {
	nodes := cat.transitiveDependents(name, includeBuild, true)
	rep := impactReport{Formula: name, AnalyticsAvailable: inst != nil, OwnInstalls30d: countOrNil(inst, name), Dependents: make([]impactDependent, 0, len(nodes))}
	total := 0
	for _, n := range nodes {
		f := cat.Formulae[n.Name]
		d := impactDependent{Name: n.Name, Depth: n.Depth, Via: n.Parent, Installs30d: countOrNil(inst, n.Name)}
		if f != nil {
			d.Deprecated, d.Disabled = f.Deprecated, f.Disabled
		}
		if n.Depth == 1 {
			rep.DirectDependents++
		}
		if d.Deprecated || d.Disabled {
			rep.DeprecatedDependents++
		}
		total += countValue(d.Installs30d)
		rep.Dependents = append(rep.Dependents, d)
	}
	rep.TransitiveDependents = len(nodes)
	if inst != nil {
		rep.TotalInstalls30d = &total
	}
	sort.SliceStable(rep.Dependents, func(i, j int) bool {
		if a, b := countValue(rep.Dependents[i].Installs30d), countValue(rep.Dependents[j].Installs30d); a != b {
			return a > b
		}
		return rep.Dependents[i].Name < rep.Dependents[j].Name
	})
	return rep
}
