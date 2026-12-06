// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: most specific shared ancestor(s).
// pp:data-source live

package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

type commonAncestorResult struct {
	Ontology  string        `json:"ontology"`
	Relation  string        `json:"relation"`
	Terms     []termSummary `json:"terms"`
	Ancestors []termSummary `json:"most_specific_common_ancestors"`
	SharedAll int           `json:"shared_ancestor_count"`
}

// mostSpecific keeps the shared ancestors that are not an ancestor of another
// shared ancestor.
func mostSpecific(h *hierarchy, shared map[string]bool) []string {
	var out []string
	for c := range shared {
		specific := true
		for other := range shared {
			if other != c && h.ancestorsOf(other)[c] {
				specific = false
				break
			}
		}
		if specific {
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

func newNovelCommonAncestorCmd(flags *rootFlags) *cobra.Command {
	var ontology string
	var hierarchical bool
	cmd := &cobra.Command{
		Use:   "common-ancestor <term> <term> [term...]",
		Short: "Find the most specific ancestor two or more terms share.",
		Long: `Walk each term's parents, intersect the ancestor sets, and keep only the shared
ancestors that are not themselves ancestors of another shared one. All terms are
looked up in one ontology: --ontology, or the first term's defining ontology.

Use this command to find what several terms share. Do NOT use it to test a term against a known category; use 'is-a' instead.`,
		Example: `  ebi-ols-pp-cli common-ancestor HP:0001250 HP:0001251 --agent
  ebi-ols-pp-cli common-ancestor GO:0006915 GO:0012501 --hierarchical`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "term=HP:0001250;term=HP:0001251"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "common-ancestor")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass at least two terms"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			res := commonAncestorResult{Relation: "is_a", Ontology: ontology}
			if hierarchical {
				res.Relation = "hierarchical"
			}
			var h hierarchy
			var shared map[string]bool
			for _, in := range args {
				t, ok, err := lookupTerm(ctx, c, in, res.Ontology)
				if err != nil {
					return classifyAPIErrorOnly(err)
				}
				if !ok {
					return notFoundErr(fmt.Errorf("no OLS term found for %q", in))
				}
				if res.Ontology == "" {
					res.Ontology = t.OntologyName
				}
				res.Terms = append(res.Terms, summarize(t))
				if err := walkParents(ctx, c, res.Ontology, t, hierarchical, &h); err != nil {
					return classifyAPIErrorOnly(err)
				}
				anc := h.ancestorsOf(t.IRI)
				anc[t.IRI] = true // a term can be the common ancestor of its descendants
				if shared == nil {
					shared = anc
					continue
				}
				for k := range shared {
					if !anc[k] {
						delete(shared, k)
					}
				}
			}
			res.SharedAll = len(shared)
			res.Ancestors = h.summaries(mostSpecific(&h, shared))
			return printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, "obo_id", "label", "iri", "ontology")
		},
	}
	cmd.Flags().StringVar(&ontology, "ontology", "", "Ontology to compare in (default: first term's defining ontology)")
	cmd.Flags().BoolVar(&hierarchical, "hierarchical", false, "Follow part_of and other hierarchical relations, not just is-a")
	return cmd
}
