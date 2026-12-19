// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: every path from a term to its roots.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type lineageResult struct {
	Term      termSummary     `json:"term"`
	Relation  string          `json:"relation"`
	PathCount int             `json:"path_count"`
	Truncated bool            `json:"truncated"`
	Paths     [][]termSummary `json:"paths"`
}

func newNovelLineageCmd(flags *rootFlags) *cobra.Command {
	var ontology string
	var hierarchical bool
	var maxPaths int
	cmd := &cobra.Command{
		Use:   "lineage <term>",
		Short: "See every path from a term up to its ontology roots, not just a flat ancestor list.",
		Long: `Walk parent edges from a term up to the roots of its ontology and print each
distinct path (term first, root last). --hierarchical follows part_of and other
hierarchical relations in addition to is-a.

Use this command to show how a single term connects up to its roots. Do NOT use it to test membership under a category; use 'is-a' instead. Do NOT use it to find what two terms share; use 'common-ancestor' instead.`,
		Example: `  ebi-ols-pp-cli lineage HP:0001250 --agent
  ebi-ols-pp-cli lineage GO:0006915 --hierarchical`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "term=HP:0001250"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "lineage")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one CURIE, IRI or label"))
			}
			if maxPaths < 1 {
				return usageErr(fmt.Errorf("--max-paths must be at least 1"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			t, ok, err := lookupTerm(ctx, c, args[0], ontology)
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			if !ok {
				return notFoundErr(fmt.Errorf("no OLS term found for %q", args[0]))
			}
			var h hierarchy
			if err := walkParents(ctx, c, t.OntologyName, t, hierarchical, &h); err != nil {
				return classifyAPIErrorOnly(err)
			}
			paths := h.pathsToRoots(t.IRI, maxPaths+1)
			res := lineageResult{Term: summarize(t), Relation: "is_a"}
			if hierarchical {
				res.Relation = "hierarchical"
			}
			if len(paths) > maxPaths {
				paths, res.Truncated = paths[:maxPaths], true
			}
			for _, p := range paths {
				res.Paths = append(res.Paths, h.summaries(p))
			}
			res.PathCount = len(res.Paths)
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s %s (%s)\n", t.OboID, t.Label, res.Relation)
				for i, p := range res.Paths {
					parts := make([]string, 0, len(p))
					for _, s := range p {
						parts = append(parts, fmt.Sprintf("%s %s", s.OboID, s.Label))
					}
					fmt.Fprintf(w, "%d. %s\n", i+1, strings.Join(parts, " -> "))
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), res, flags)
		},
	}
	cmd.Flags().StringVar(&ontology, "ontology", "", "Walk the hierarchy in this ontology instead of the term's defining one")
	cmd.Flags().BoolVar(&hierarchical, "hierarchical", false, "Follow part_of and other hierarchical relations, not just is-a")
	cmd.Flags().IntVar(&maxPaths, "max-paths", 25, "Maximum number of paths to print")
	return cmd
}
