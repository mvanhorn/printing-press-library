// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: batch term resolver.
// pp:data-source live

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

type resolveResult struct {
	Input      string       `json:"input"`
	Kind       string       `json:"kind"`
	Found      bool         `json:"found"`
	OboID      string       `json:"obo_id,omitempty"`
	Label      string       `json:"label,omitempty"`
	IRI        string       `json:"iri,omitempty"`
	Ontology   string       `json:"ontology,omitempty"`
	Definition string       `json:"definition,omitempty"`
	IsObsolete bool         `json:"is_obsolete"`
	ReplacedBy *termSummary `json:"replaced_by,omitempty"`
	Error      string       `json:"error,omitempty"`
}

func newNovelResolveCmd(flags *rootFlags) *cobra.Command {
	var file, ontology string
	cmd := &cobra.Command{
		Use:   "resolve [term...]",
		Short: "Turn CURIEs, IRIs or exact labels into canonical defining-ontology terms, with obsolete status and replacement.",
		Long: `Resolve each input (CURIE such as HP:0001250, full IRI, or an exact label such as
"type 2 diabetes mellitus") to its term in the defining ontology. Obsolete terms
report the replacement OLS records in term_replaced_by.

Use this command to canonicalize IDs or labels and detect obsolete terms. Do NOT use it to translate a term into another ontology; use 'map' instead. Do NOT use it to list every cross-reference; use 'xrefs' instead.`,
		Example: `  ebi-ols-pp-cli resolve HP:0001250 MONDO:0005148 --agent
  ebi-ols-pp-cli resolve "type 2 diabetes mellitus" --ontology mondo
  ebi-ols-pp-cli resolve --file ids.txt --agent`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "term=HP:0001250"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "resolve")
			}
			inputs, err := readTermInputs(args, file, cmd.InOrStdin())
			if err != nil {
				return usageErr(err)
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass at least one CURIE, IRI or label, or --file"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			results := make([]resolveResult, 0, len(inputs))
			for _, in := range inputs {
				r := resolveResult{Input: in, Kind: classifyTermInput(in)}
				t, ok, err := lookupTerm(ctx, c, in, ontology)
				if err != nil {
					r.Error = err.Error()
					results = append(results, r)
					continue
				}
				if ok {
					r.Found = true
					r.OboID, r.Label, r.IRI, r.Ontology, r.IsObsolete = t.OboID, t.Label, t.IRI, t.OntologyName, t.IsObsolete
					r.Definition = termDefinition(ctx, c, t)
					if ref := replacementRef(t.TermReplacedBy); ref != "" {
						if rt, rok, rerr := lookupTerm(ctx, c, ref, ""); rerr == nil && rok {
							s := summarize(rt)
							r.ReplacedBy = &s
						} else {
							fallback := termSummary{OboID: ref}
							if classifyTermInput(ref) == "iri" {
								fallback = termSummary{IRI: ref}
							}
							r.ReplacedBy = &fallback
						}
					}
				}
				results = append(results, r)
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), results, flags, resultKeepFields...)
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Read one term per line from this file ('-' for stdin)")
	cmd.Flags().StringVar(&ontology, "ontology", "", "Restrict lookup to one ontology ID, e.g. hp")
	return cmd
}
