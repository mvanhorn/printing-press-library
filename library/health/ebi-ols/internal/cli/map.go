// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: cross-ontology term mapping.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type mapResult struct {
	Input  string       `json:"input"`
	Source *termSummary `json:"source,omitempty"`
	Target *termSummary `json:"target,omitempty"`
	Method string       `json:"method"`
	Via    string       `json:"via,omitempty"`
	Error  string       `json:"error,omitempty"`
}

// mapTerm finds the equivalent of src in the target ontology: the term itself
// when already there, its replacement, an xref, then exact label and synonym.
func mapTerm(ctx context.Context, c olsGetter, src olsTerm, target string) (mapResult, error) {
	s := summarize(src)
	res := mapResult{Source: &s, Method: "none"}
	verify := func(ref string) (*termSummary, bool) {
		t, ok, err := lookupTerm(ctx, c, ref, "")
		if err != nil || !ok || !strings.EqualFold(t.OntologyName, target) {
			return nil, false
		}
		ts := summarize(t)
		return &ts, true
	}
	if strings.EqualFold(src.OntologyName, target) && !src.IsObsolete {
		res.Target, res.Method = &s, "same_ontology"
		return res, nil
	}
	if ref := replacementRef(src.TermReplacedBy); ref != "" {
		if ts, ok := verify(ref); ok {
			res.Target, res.Method, res.Via = ts, "replaced_by", ref
			return res, nil
		}
	}
	prefix := strings.ToUpper(target)
	for _, x := range mergeXrefs(src) {
		if x.Prefix != prefix {
			continue
		}
		if ts, ok := verify(x.CURIE); ok {
			res.Target, res.Method, res.Via = ts, "xref", x.CURIE
			return res, nil
		}
	}
	label := strings.TrimPrefix(src.Label, "obsolete ")
	label = strings.TrimPrefix(label, "obsolete_")
	for _, mode := range []struct{ fields, method string }{{"label", "exact_label"}, {"synonym", "exact_synonym"}} {
		docs, err := searchExact(ctx, c, label, target, mode.fields)
		if err != nil {
			return res, err
		}
		for _, d := range docs {
			if strings.EqualFold(d.OntologyName, target) {
				ts := termSummary{OboID: d.OboID, Label: d.Label, IRI: d.IRI, Ontology: d.OntologyName}
				res.Target, res.Method, res.Via = &ts, mode.method, label
				return res, nil
			}
		}
	}
	return res, nil
}

func newNovelMapCmd(flags *rootFlags) *cobra.Command {
	var to, file string
	cmd := &cobra.Command{
		Use:   "map [term...]",
		Short: "Translate a term into a named target ontology and see how the match was found.",
		Long: `Find the equivalent of each input term in the --to ontology. The lookup tries, in
order: the term itself, its OLS replacement, a cross-reference with the target
prefix, then an exact label and exact synonym search in the target ontology.
The method field says which step matched (or none).

Use this command to translate terms into a named target ontology. Do NOT use it to canonicalize IDs within their own ontology; use 'resolve' instead. Do NOT use it to list all xrefs; use 'xrefs' instead.`,
		Example: `  ebi-ols-pp-cli map HP:0001250 --to ncit --agent
  ebi-ols-pp-cli map EFO:0000400 --to mondo
  ebi-ols-pp-cli map --file efo-ids.txt --to mondo --agent`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "term=DOID:9352;--to=mondo"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "map")
			}
			inputs, err := readTermInputs(args, file, cmd.InOrStdin())
			if err != nil {
				return usageErr(err)
			}
			if len(inputs) == 0 || strings.TrimSpace(to) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass at least one term and --to <ontology>"))
			}
			to = strings.ToLower(strings.TrimSpace(to))
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			results := make([]mapResult, 0, len(inputs))
			for _, in := range inputs {
				src, ok, err := lookupTerm(ctx, c, in, "")
				if err != nil {
					results = append(results, mapResult{Input: in, Method: "none", Error: err.Error()})
					continue
				}
				if !ok {
					results = append(results, mapResult{Input: in, Method: "none", Error: "source term not found"})
					continue
				}
				r, err := mapTerm(ctx, c, src, to)
				r.Input = in
				if err != nil {
					r.Error = err.Error()
				}
				results = append(results, r)
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), results, flags, resultKeepFields...)
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "Target ontology ID, e.g. mondo, hp, ncit (required)")
	cmd.Flags().StringVar(&file, "file", "", "Read one term per line from this file ('-' for stdin)")
	return cmd
}
