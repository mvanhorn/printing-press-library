// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: unified cross-reference view.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type xrefEntry struct {
	CURIE   string   `json:"curie"`
	Prefix  string   `json:"prefix"`
	ID      string   `json:"id"`
	URL     string   `json:"url,omitempty"`
	Sources []string `json:"sources"`
}

type xrefsResult struct {
	Term  termSummary `json:"term"`
	Xrefs []xrefEntry `json:"xrefs"`
}

// splitXref turns "MESH:D003920", "mesh:D003920" or an OBO PURL into prefix/id.
func splitXref(s string) (prefix, id string, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", false
	}
	if strings.Contains(s, "://") {
		i := strings.LastIndex(s, "/")
		tail := s[i+1:]
		if m := shortFormPattern.FindStringSubmatch(tail); m != nil {
			return strings.ToUpper(m[1]), m[2], true
		}
		return "", "", false
	}
	p, rest, found := strings.Cut(s, ":")
	if !found || p == "" || rest == "" {
		return "", "", false
	}
	return strings.ToUpper(p), strings.TrimSpace(rest), true
}

// mergeXrefs combines obo_xref and annotation.database_cross_reference.
func mergeXrefs(t olsTerm) []xrefEntry {
	byKey := map[string]*xrefEntry{}
	add := func(prefix, id, url, source string) {
		prefix = strings.ToUpper(strings.TrimSpace(prefix))
		id = strings.TrimSpace(id)
		if prefix == "" || id == "" {
			return
		}
		key := prefix + ":" + id
		e, ok := byKey[key]
		if !ok {
			e = &xrefEntry{CURIE: key, Prefix: prefix, ID: id}
			byKey[key] = e
		}
		if e.URL == "" && url != "" {
			e.URL = url
		}
		for _, s := range e.Sources {
			if s == source {
				return
			}
		}
		e.Sources = append(e.Sources, source)
	}
	for _, x := range t.OboXref {
		if x.Database != "" && x.ID != "" {
			add(x.Database, x.ID, x.URL, "obo_xref")
		} else if p, id, ok := splitXref(x.ID); ok {
			add(p, id, x.URL, "obo_xref")
		}
	}
	if raw, ok := t.Annotation["database_cross_reference"].([]any); ok {
		for _, v := range raw {
			if s, ok := v.(string); ok {
				if p, id, ok := splitXref(s); ok {
					add(p, id, "", "database_cross_reference")
				}
			}
		}
	}
	out := make([]xrefEntry, 0, len(byKey))
	for _, e := range byKey {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CURIE < out[j].CURIE })
	return out
}

func filterXrefs(xs []xrefEntry, prefix string) []xrefEntry {
	if prefix == "" {
		return xs
	}
	want := map[string]bool{}
	for _, p := range strings.Split(prefix, ",") {
		if p = strings.ToUpper(strings.TrimSpace(p)); p != "" {
			want[p] = true
		}
	}
	out := []xrefEntry{}
	for _, x := range xs {
		if want[x.Prefix] {
			out = append(out, x)
		}
	}
	return out
}

func newNovelXrefsCmd(flags *rootFlags) *cobra.Command {
	var prefix, ontology string
	cmd := &cobra.Command{
		Use:   "xrefs <term>",
		Short: "Get one normalized, de-duplicated list of a term's cross-references, filterable by prefix.",
		Long: `Merge a term's obo_xref and database_cross_reference annotations into one list with
upper-cased prefixes and duplicates removed. Each entry names the field(s) it came from.

Use this command to list all cross-references of one term. Do NOT use it to get the single best equivalent term in a target ontology; use 'map' instead.`,
		Example: `  ebi-ols-pp-cli xrefs MONDO:0005148 --agent
  ebi-ols-pp-cli xrefs MONDO:0005148 --prefix DOID,MESH`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "term=MONDO:0005148"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "xrefs")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one CURIE, IRI or label"))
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
			res := xrefsResult{Term: summarize(t), Xrefs: filterXrefs(mergeXrefs(t), prefix)}
			return printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, "curie", "prefix", "id", "url", "sources")
		},
	}
	cmd.Flags().StringVar(&prefix, "prefix", "", "Only keep these prefixes (comma-separated, case-insensitive), e.g. MONDO,DOID")
	cmd.Flags().StringVar(&ontology, "ontology", "", "Look the term up in this ontology instead of its defining one")
	return cmd
}
