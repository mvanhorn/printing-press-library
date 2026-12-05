// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: subsumption check with proof path.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type isAResult struct {
	Input string        `json:"input"`
	Term  *termSummary  `json:"term,omitempty"`
	IsA   bool          `json:"is_a"`
	Via   []termSummary `json:"via,omitempty"`
	Error string        `json:"error,omitempty"`
}

type isAReport struct {
	Under    termSummary `json:"under"`
	Relation string      `json:"relation"`
	AllMatch bool        `json:"all_match"`
	Results  []isAResult `json:"results"`
}

// isAKeepFields are the row keys --agent/--compact must keep on is-a output:
// via and error are sparse, so the generic compactor would otherwise drop them
// and a failed lookup would look like a plain is_a:false row.
var isAKeepFields = []string{"input", "term", "is_a", "via", "error"}

func newNovelIsACmd(flags *rootFlags) *cobra.Command {
	var under, file string
	var hierarchical bool
	cmd := &cobra.Command{
		Use:   "is-a [term...]",
		Short: "Check whether terms fall under a category, with the path that proves it and a failing exit code when one does not.",
		Long: `For each input term, report whether --under is one of its ancestors in the
--under term's ontology, plus the shortest parent path that proves it.
--hierarchical also follows part_of and other hierarchical relations.

A term is not reported as falling under itself.

Exit codes: 0 when every term falls under --under, 1 when at least one does not,
5 when a lookup or hierarchy walk failed (the row carries an error and no answer).

Use this command to test whether terms fall under a category. Do NOT use it to display a term's full path to root; use 'lineage' instead.`,
		Example: `  ebi-ols-pp-cli is-a HP:0001250 --under HP:0000707 --agent
  ebi-ols-pp-cli is-a --file phenotypes.txt --under HP:0000707`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:typed-exit-codes": "0,1,5", "pp:happy-args": "term=HP:0001250;--under=HP:0000707"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "is-a")
			}
			inputs, err := readTermInputs(args, file, cmd.InOrStdin())
			if err != nil {
				return usageErr(err)
			}
			if len(inputs) == 0 || strings.TrimSpace(under) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass at least one term and --under <term>"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			anc, ok, err := lookupTerm(ctx, c, under, "")
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			if !ok {
				return notFoundErr(fmt.Errorf("no OLS term found for --under %q", under))
			}
			rep := isAReport{Under: summarize(anc), Relation: "is_a", AllMatch: true}
			if hierarchical {
				rep.Relation = "hierarchical"
			}
			hadErr := false
			for _, in := range inputs {
				r := isAResult{Input: in}
				t, ok, err := lookupTerm(ctx, c, in, anc.OntologyName)
				switch {
				case err != nil:
					r.Error = err.Error()
				case !ok:
					r.Error = "term not found in " + anc.OntologyName
				default:
					s := summarize(t)
					r.Term = &s
					var h hierarchy
					if werr := walkParents(ctx, c, anc.OntologyName, t, hierarchical, &h); werr != nil {
						r.Error = werr.Error()
					} else if path := h.shortestPathTo(t.IRI, anc.IRI); path != nil && t.IRI != anc.IRI {
						r.IsA, r.Via = true, h.summaries(path)
					}
				}
				if r.Error != "" {
					hadErr = true
				}
				if !r.IsA {
					rep.AllMatch = false
				}
				rep.Results = append(rep.Results, r)
			}
			if err := printJSONFilteredKeep(cmd.OutOrStdout(), rep, flags, isAKeepFields...); err != nil {
				return err
			}
			if hadErr {
				return partialResultErr(fmt.Errorf("could not check every term against %s; see the error fields", anc.OboID))
			}
			if !rep.AllMatch {
				return printedResultErr(&cliError{code: 1, err: fmt.Errorf("not every term falls under %s", anc.OboID)})
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&under, "under", "", "Ancestor term (CURIE, IRI or label) to test against (required)")
	cmd.Flags().StringVar(&file, "file", "", "Read one term per line from this file ('-' for stdin)")
	cmd.Flags().BoolVar(&hierarchical, "hierarchical", false, "Follow part_of and other hierarchical relations, not just is-a")
	return cmd
}
