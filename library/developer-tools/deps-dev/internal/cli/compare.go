// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type compareChange struct {
	Name     string `json:"name"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Relation string `json:"relation"`
}

type compareReport struct {
	System               string          `json:"system"`
	Package              string          `json:"package"`
	From                 string          `json:"from"`
	To                   string          `json:"to"`
	NodesFrom            int             `json:"nodes_from"`
	NodesTo              int             `json:"nodes_to"`
	Added                []compareChange `json:"added"`
	Removed              []compareChange `json:"removed"`
	Changed              []compareChange `json:"changed"`
	AdvisoriesFixed      []string        `json:"advisories_fixed"`
	AdvisoriesIntroduced []string        `json:"advisories_introduced"`
	FetchFailures        []fetchFailure  `json:"fetch_failures"`
}

// graphIndex maps package name to (version, relation) for a resolved graph.
// When a package appears at several versions, all versions are kept joined
// with "," so a diff still shows the change.
func graphIndex(g depsGraph) map[string]compareChange {
	idx := map[string]compareChange{}
	for _, n := range g.Nodes {
		if n.Relation == "SELF" {
			continue
		}
		cur, ok := idx[n.VersionKey.Name]
		if !ok {
			idx[n.VersionKey.Name] = compareChange{Name: n.VersionKey.Name, To: n.VersionKey.Version, Relation: n.Relation}
			continue
		}
		vs := strings.Split(cur.To, ",")
		vs = append(vs, n.VersionKey.Version)
		sort.Strings(vs)
		cur.To = strings.Join(vs, ",")
		if n.Relation == "DIRECT" {
			cur.Relation = "DIRECT"
		}
		idx[n.VersionKey.Name] = cur
	}
	return idx
}

func newNovelCompareCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compare <system> <package> <from-version> <to-version>",
		Short: "See dependencies added, removed and bumped between two versions, plus advisories introduced or fixed.",
		Long: "Use this command to see what changes between two versions of the same package. Do NOT use it to find a version with no advisories; use 'upgrade' instead.\n\n" +
			"Diffs the two resolved dependency graphs (npm, pypi, maven, cargo) by package name and checks advisories on the changed nodes only.",
		Example: strings.Trim(`
  deps-dev-pp-cli compare npm express 4.17.1 4.18.2
  deps-dev-pp-cli compare cargo serde 1.0.150 1.0.200 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "system=npm;package=express;from=4.17.1;to=4.18.2",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "compare")
			}
			if len(args) < 4 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("compare needs <system> <package> <from-version> <to-version>"))
			}
			system, err := normSystem(args[0])
			if err != nil {
				return err
			}
			if err := requireGraphSystem(system); err != nil {
				return err
			}
			name, fromV, toV := args[1], args[2], args[3]
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := newFanoutClient(cmd, flags)
			if err != nil {
				return err
			}
			fetch := func(ctx context.Context, v string) (depsGraph, error) {
				var g depsGraph
				if err := depsGet(ctx, c, versionPath(system, name, v)+":dependencies", nil, &g); err != nil {
					return g, wrapLookupErr(fmt.Sprintf("dependency graph for %s/%s@%s", system, name, v), err)
				}
				if g.Error != "" && len(g.Nodes) == 0 {
					return g, apiErr(fmt.Errorf("deps.dev could not resolve %s/%s@%s: %s", system, name, v, g.Error))
				}
				return g, nil
			}
			gFrom, err := fetch(ctx, fromV)
			if err != nil {
				return err
			}
			gTo, err := fetch(ctx, toV)
			if err != nil {
				return err
			}
			a, b := graphIndex(gFrom), graphIndex(gTo)
			report := compareReport{System: system, Package: name, From: fromV, To: toV, NodesFrom: len(gFrom.Nodes), NodesTo: len(gTo.Nodes),
				Added: make([]compareChange, 0), Removed: make([]compareChange, 0), Changed: make([]compareChange, 0),
				AdvisoriesFixed: make([]string, 0), AdvisoriesIntroduced: make([]string, 0), FetchFailures: make([]fetchFailure, 0)}
			oldKeys, newKeys := []depsVersionKey{}, []depsVersionKey{}
			addKeys := func(dst *[]depsVersionKey, n, versions string) {
				for _, v := range strings.Split(versions, ",") {
					*dst = append(*dst, depsVersionKey{System: system, Name: n, Version: v})
				}
			}
			for n, nb := range b {
				na, ok := a[n]
				switch {
				case !ok:
					report.Added = append(report.Added, compareChange{Name: n, To: nb.To, Relation: nb.Relation})
					addKeys(&newKeys, n, nb.To)
				case na.To != nb.To:
					report.Changed = append(report.Changed, compareChange{Name: n, From: na.To, To: nb.To, Relation: nb.Relation})
					addKeys(&oldKeys, n, na.To)
					addKeys(&newKeys, n, nb.To)
				}
			}
			for n, na := range a {
				if _, ok := b[n]; !ok {
					report.Removed = append(report.Removed, compareChange{Name: n, From: na.To, Relation: na.Relation})
					addKeys(&oldKeys, n, na.To)
				}
			}
			for _, s := range [][]compareChange{report.Added, report.Removed, report.Changed} {
				sort.Slice(s, func(i, j int) bool { return s[i].Name < s[j].Name })
			}
			// Include the root package itself so its own advisories count.
			oldKeys = append(oldKeys, depsVersionKey{System: system, Name: name, Version: fromV})
			newKeys = append(newKeys, depsVersionKey{System: system, Name: name, Version: toV})
			oldV, f1 := fetchVersions(ctx, c, oldKeys, 6)
			newV, f2 := fetchVersions(ctx, c, newKeys, 6)
			report.FetchFailures = append(append(report.FetchFailures, f1...), f2...)
			warnFailures(cmd.ErrOrStderr(), "version", len(report.FetchFailures), len(oldKeys)+len(newKeys))
			oldSet, newSet := map[string]bool{}, map[string]bool{}
			for _, v := range oldV {
				for _, id := range v.advisoryIDs() {
					oldSet[id] = true
				}
			}
			for _, v := range newV {
				for _, id := range v.advisoryIDs() {
					newSet[id] = true
				}
			}
			for id := range oldSet {
				if !newSet[id] {
					report.AdvisoriesFixed = append(report.AdvisoriesFixed, id)
				}
			}
			for id := range newSet {
				if !oldSet[id] {
					report.AdvisoriesIntroduced = append(report.AdvisoriesIntroduced, id)
				}
			}
			sort.Strings(report.AdvisoriesFixed)
			sort.Strings(report.AdvisoriesIntroduced)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), report, flags); err != nil {
					return err
				}
				return compareIncomplete(report)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s %s %s -> %s: %d added, %d removed, %d changed; advisories fixed %d, introduced %d\n",
				system, sanitizeText(name), sanitizeText(fromV), sanitizeText(toV), len(report.Added), len(report.Removed), len(report.Changed), len(report.AdvisoriesFixed), len(report.AdvisoriesIntroduced))
			rows := make([]map[string]any, 0)
			for _, ch := range report.Added {
				rows = append(rows, map[string]any{"change": "added", "package": ch.Name, "from": "", "to": ch.To, "relation": ch.Relation})
			}
			for _, ch := range report.Removed {
				rows = append(rows, map[string]any{"change": "removed", "package": ch.Name, "from": ch.From, "to": "", "relation": ch.Relation})
			}
			for _, ch := range report.Changed {
				rows = append(rows, map[string]any{"change": "changed", "package": ch.Name, "from": ch.From, "to": ch.To, "relation": ch.Relation})
			}
			if len(rows) > 0 {
				if err := printAutoTable(w, sanitizeRows(rows)); err != nil {
					return err
				}
			}
			if len(report.AdvisoriesFixed) > 0 {
				fmt.Fprintf(w, "fixed: %s\n", sanitizeText(strings.Join(report.AdvisoriesFixed, ", ")))
			}
			if len(report.AdvisoriesIntroduced) > 0 {
				fmt.Fprintf(w, "introduced: %s\n", sanitizeText(strings.Join(report.AdvisoriesIntroduced, ", ")))
			}
			return compareIncomplete(report)
		},
	}
	return cmd
}

// compareIncomplete fails the run when version lookups were missing, because
// advisories_fixed/introduced are then computed from partial data.
func compareIncomplete(r compareReport) error {
	if len(r.FetchFailures) == 0 {
		return nil
	}
	return apiErr(fmt.Errorf("advisory diff incomplete: %d version lookups failed (see fetch_failures)", len(r.FetchFailures)))
}
