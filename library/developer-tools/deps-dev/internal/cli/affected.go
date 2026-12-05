// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/internal/store"

	"github.com/spf13/cobra"
)

type affectedHit struct {
	Root      string   `json:"root"`
	Node      string   `json:"node"`
	Relation  string   `json:"relation"`
	Path      []string `json:"path"`
	Advisory  string   `json:"advisory"`
	FetchedAt string   `json:"audited_at"`
}

type affectedReport struct {
	Query            string        `json:"query"`
	MatchedIDs       []string      `json:"matched_advisory_ids"`
	GraphsScanned    int           `json:"graphs_scanned"`
	IncompleteGraphs int           `json:"incomplete_graphs"`
	UncheckedNodes   int           `json:"unchecked_nodes"`
	Hits             []affectedHit `json:"hits"`
	Coverage         string        `json:"coverage"`
}

func newNovelAffectedCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{
		Use:   "affected <advisory-id>",
		Short: "Find which previously audited packages contain a given advisory, offline.",
		Long: "Use this command to find which already-audited packages contain an advisory. Do NOT use it for a fresh live scan; use 'audit' instead.\n\n" +
			"Searches the dependency graphs cached by earlier 'audit' runs in the local store, matching the OSV id (GHSA-...) or any alias (CVE-...) of advisories those runs fetched. " +
			"It only covers what was audited before: an empty result means none of the cached graphs contain the advisory, not that no package anywhere is affected.",
		Example: strings.Trim(`
  deps-dev-pp-cli affected GHSA-rhx6-c78j-4q9w
  deps-dev-pp-cli affected CVE-2024-45296 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
			"pp:happy-args":  "advisory=GHSA-rhx6-c78j-4q9w",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "affected")
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("affected needs exactly one advisory id"))
			}
			// Match case-insensitively, but report the canonical id as cached
			// (e.g. GHSA-jfh8-c2jp-5v3q), falling back to the input as typed.
			query := strings.ToUpper(strings.TrimSpace(args[0]))
			display := map[string]string{query: strings.TrimSpace(args[0])}
			if !advisoryIDRe.MatchString(query) {
				return usageErr(fmt.Errorf("%q is not an advisory id; pass an OSV id such as GHSA-xxxx-xxxx-xxxx or an alias such as CVE-2024-12345", args[0]))
			}
			report := affectedReport{Query: display[query], MatchedIDs: make([]string, 0), Hits: make([]affectedHit, 0),
				Coverage: "local cache only: graphs from earlier 'audit' runs"}
			if dbPath == "" {
				dbPath = defaultDBPath("deps-dev-pp-cli")
			}
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local cache at %s\nrun: deps-dev-pp-cli audit <system> <package> to populate it\n", dbPath)
				return renderAffected(cmd, flags, report)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, err := store.OpenReadOnlyContext(ctx, dbPath)
			if err != nil {
				return fmt.Errorf("opening local cache: %w", err)
			}
			if db == nil {
				return renderAffected(cmd, flags, report)
			}
			defer db.Close()

			// Drain advisories first: map every cached alias to its OSV id.
			ids := map[string]bool{query: true}
			advRows, err := db.DB().QueryContext(ctx, `SELECT id, data FROM resources WHERE resource_type = ?`, advisoryResourceType)
			if err != nil {
				return fmt.Errorf("query advisories: %w", err)
			}
			type rawRow struct{ id, data string }
			advs := make([]rawRow, 0)
			for advRows.Next() {
				var r rawRow
				if err := advRows.Scan(&r.id, &r.data); err != nil {
					_ = advRows.Close()
					return fmt.Errorf("scan advisory: %w", err)
				}
				advs = append(advs, r)
			}
			if err := advRows.Err(); err != nil {
				_ = advRows.Close()
				return err
			}
			_ = advRows.Close()
			for _, r := range advs {
				var a depsAdvisory
				if json.Unmarshal([]byte(r.data), &a) != nil {
					continue
				}
				if strings.ToUpper(r.id) == query {
					display[query] = r.id
				}
				for _, alias := range a.Aliases {
					if strings.ToUpper(alias) == query {
						ids[strings.ToUpper(r.id)] = true
						display[strings.ToUpper(r.id)] = r.id
						display[query] = alias
					}
				}
			}
			report.Query = display[query]
			for id := range ids {
				report.MatchedIDs = append(report.MatchedIDs, display[id])
			}
			sort.Strings(report.MatchedIDs)

			graphRows, err := db.DB().QueryContext(ctx, `SELECT data FROM resources WHERE resource_type = ?`, graphResourceType)
			if err != nil {
				return fmt.Errorf("query graphs: %w", err)
			}
			graphs := make([]string, 0)
			for graphRows.Next() {
				var d string
				if err := graphRows.Scan(&d); err != nil {
					_ = graphRows.Close()
					return fmt.Errorf("scan graph: %w", err)
				}
				graphs = append(graphs, d)
			}
			if err := graphRows.Err(); err != nil {
				_ = graphRows.Close()
				return err
			}
			_ = graphRows.Close()
			for _, d := range graphs {
				var g cachedGraph
				if json.Unmarshal([]byte(d), &g) != nil {
					continue
				}
				report.GraphsScanned++
				if len(g.GraphErrors) > 0 {
					report.IncompleteGraphs++
				}
				root := g.System + "/" + g.Name + "@" + g.Version
				for _, n := range g.Nodes {
					if n.Unchecked {
						report.UncheckedNodes++
					}
					for _, a := range n.Advisories {
						if ids[strings.ToUpper(a)] {
							report.Hits = append(report.Hits, affectedHit{Root: root, Node: n.Name + "@" + n.Version, Relation: n.Relation, Path: n.Path, Advisory: a, FetchedAt: g.FetchedAt})
						}
					}
				}
			}
			sort.Slice(report.Hits, func(i, j int) bool {
				if report.Hits[i].Root != report.Hits[j].Root {
					return report.Hits[i].Root < report.Hits[j].Root
				}
				return report.Hits[i].Node < report.Hits[j].Node
			})
			if report.IncompleteGraphs > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d cached graphs had dependency resolution errors during audit and may omit dependencies\n", report.IncompleteGraphs)
			}
			if report.UncheckedNodes > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d cached nodes were never checked (their lookup failed during audit); re-run audit to cover them\n", report.UncheckedNodes)
			}
			return renderAffected(cmd, flags, report)
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "Local cache database path (default: the CLI's data directory)")
	return cmd
}

func renderAffected(cmd *cobra.Command, flags *rootFlags, r affectedReport) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), r, flags)
	}
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "%s: %d hits across %d cached graphs (%s)\n", sanitizeText(r.Query), len(r.Hits), r.GraphsScanned, r.Coverage)
	if len(r.Hits) == 0 {
		return nil
	}
	rows := make([]map[string]any, 0, len(r.Hits))
	for _, h := range r.Hits {
		rows = append(rows, map[string]any{"root": h.Root, "node": h.Node, "relation": h.Relation, "path": strings.Join(h.Path, " > "), "advisory": h.Advisory})
	}
	return printAutoTable(w, sanitizeRows(rows))
}

// advisoryIDRe accepts OSV ids and aliases: GHSA-..., CVE-YYYY-N, PYSEC-..., RUSTSEC-..., GO-....
var advisoryIDRe = regexp.MustCompile(`^[A-Z][A-Z0-9]*-[A-Z0-9][A-Z0-9._:-]*$`)
