// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: batch term resolver.
// pp:data-source live

package cli

import (
	"context"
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
	// DefinitionError is set when the definition lookup failed; the term
	// itself resolved, so the row is still usable.
	DefinitionError string `json:"definition_error,omitempty"`
	// ReplacedByError is set when the replacement term lookup failed; the
	// replaced_by reference still carries the raw ID from term_replaced_by.
	ReplacedByError string `json:"replaced_by_error,omitempty"`
}

// resolveOne resolves a single input. failed reports whether any lookup
// (term, definition or replacement) failed, which makes the command exit 5.
func resolveOne(ctx context.Context, c olsGetter, in, ontology string) (r resolveResult, failed bool) {
	r = resolveResult{Input: in, Kind: classifyTermInput(in)}
	t, ok, err := lookupTerm(ctx, c, in, ontology)
	if err != nil {
		r.Error = err.Error()
		return r, true
	}
	if !ok {
		return r, false
	}
	r.Found = true
	r.OboID, r.Label, r.IRI, r.Ontology, r.IsObsolete = t.OboID, t.Label, t.IRI, t.OntologyName, t.IsObsolete
	def, derr := termDefinition(ctx, c, t)
	r.Definition = def
	if derr != nil {
		r.DefinitionError = derr.Error()
		failed = true
	}
	if ref := replacementRef(t.TermReplacedBy); ref != "" {
		rt, rok, rerr := lookupTerm(ctx, c, ref, "")
		if rerr == nil && rok {
			s := summarize(rt)
			r.ReplacedBy = &s
			return r, failed
		}
		fallback := termSummary{OboID: ref}
		if classifyTermInput(ref) == "iri" {
			fallback = termSummary{IRI: ref}
		}
		r.ReplacedBy = &fallback
		if rerr != nil {
			r.ReplacedByError = rerr.Error()
			failed = true
		}
	}
	return r, failed
}

func newNovelResolveCmd(flags *rootFlags) *cobra.Command {
	var file, ontology string
	cmd := &cobra.Command{
		Use:   "resolve [term...]",
		Short: "Turn CURIEs, IRIs or exact labels into canonical defining-ontology terms, with obsolete status and replacement.",
		Long: `Resolve each input (CURIE such as HP:0001250, full IRI, or an exact label such as
"type 2 diabetes mellitus") to its term in the defining ontology. Obsolete terms
report the replacement OLS records in term_replaced_by. Definitions come from
the OLS v2 class record only; if that request fails, definition is empty and
definition_error says why. If the replacement lookup fails, replaced_by keeps
the raw reference and replaced_by_error says why. Any failed lookup makes the command exit 5 after
printing every row.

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
			hadErr := false
			for _, in := range inputs {
				r, failed := resolveOne(ctx, c, in, ontology)
				if failed {
					hadErr = true
				}
				results = append(results, r)
			}
			if err := printJSONFilteredKeep(cmd.OutOrStdout(), results, flags, resultKeepFields...); err != nil {
				return err
			}
			if hadErr {
				return partialResultErr(fmt.Errorf("some lookups failed; results are partial, see the error, definition_error and replaced_by_error fields"))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Read one term per line from this file ('-' for stdin)")
	cmd.Flags().StringVar(&ontology, "ontology", "", "Restrict lookup to one ontology ID, e.g. hp")
	return cmd
}
