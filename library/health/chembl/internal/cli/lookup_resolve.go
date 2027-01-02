// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/chembl/internal/client"

	"github.com/spf13/cobra"
)

type resolveMatch struct {
	ChEMBLID   string `json:"chembl_id"`
	EntityType string `json:"entity_type"`
	Name       string `json:"pref_name,omitempty"`
	MatchedBy  string `json:"matched_by"`
	Detail     string `json:"detail,omitempty"`
}

type resolveView struct {
	Input     string         `json:"input"`
	InputKind string         `json:"input_kind"`
	Matches   []resolveMatch `json:"matches"`
	Note      string         `json:"note,omitempty"`
}

// classifyResolveInput names the identifier shape lookup resolve detected.
func classifyResolveInput(term string) string {
	switch {
	case chemblIDPattern.MatchString(term):
		return "chembl_id"
	case inchiKeyPattern.MatchString(term):
		return "inchi_key"
	case uniprotPattern.MatchString(term):
		return "uniprot_accession"
	default:
		return "text"
	}
}

func resolveTerm(ctx context.Context, c *client.Client, term string, limit int) (resolveView, error) {
	kind := classifyResolveInput(term)
	view := resolveView{Input: term, InputKind: kind, Matches: make([]resolveMatch, 0)}
	add := func(m resolveMatch) {
		for _, e := range view.Matches {
			if e.ChEMBLID == m.ChEMBLID {
				return
			}
		}
		view.Matches = append(view.Matches, m)
	}
	textLookup := kind == "text"
	switch kind {
	case "chembl_id":
		obj, err := chemblGetObject(ctx, c, "/chembl_id_lookup/"+strings.ToUpper(term), nil)
		if err != nil {
			return view, err
		}
		add(resolveMatch{ChEMBLID: str(obj["chembl_id"]), EntityType: str(obj["entity_type"]), MatchedBy: "chembl_id_lookup", Detail: str(obj["status"])})
	case "inchi_key":
		rows, _, err := chemblPage(ctx, c, "/molecule", "molecules", map[string]string{"molecule_structures__standard_inchi_key": term, "only": "molecule_chembl_id,pref_name"})
		if err != nil {
			return view, err
		}
		for _, r := range rows {
			add(resolveMatch{ChEMBLID: str(r["molecule_chembl_id"]), EntityType: "COMPOUND", Name: str(r["pref_name"]), MatchedBy: "standard_inchi_key"})
		}
	case "uniprot_accession":
		rows, _, err := chemblPage(ctx, c, "/target", "targets", map[string]string{"target_components__accession": term, "only": "target_chembl_id,pref_name,target_type,organism", "limit": fmt.Sprint(limit)})
		if err != nil {
			return view, err
		}
		for _, r := range rows {
			add(resolveMatch{ChEMBLID: str(r["target_chembl_id"]), EntityType: "TARGET", Name: str(r["pref_name"]), MatchedBy: "uniprot_accession", Detail: str(r["target_type"]) + " / " + str(r["organism"])})
		}
		// Gene symbols such as P2RY12 also fit the accession pattern; fall
		// through to name and gene-symbol matching when no accession hits.
		textLookup = len(view.Matches) == 0
	}
	if textLookup {
		exact := []struct{ path, coll, key, idf, entity, how string }{
			{"/molecule", "molecules", "pref_name__iexact", "molecule_chembl_id", "COMPOUND", "molecule pref_name"},
			{"/molecule", "molecules", "molecule_synonyms__molecule_synonym__iexact", "molecule_chembl_id", "COMPOUND", "molecule synonym"},
			{"/target", "targets", "target_components__target_component_synonyms__component_synonym__iexact", "target_chembl_id", "TARGET", "target gene symbol or synonym"},
		}
		results := make([][]map[string]any, len(exact))
		errs := make([]error, len(exact))
		fns := make([]func(), 0, len(exact))
		for i, e := range exact {
			i, e := i, e
			fns = append(fns, func() {
				results[i], _, errs[i] = chemblPage(ctx, c, e.path, e.coll, map[string]string{e.key: term, "limit": fmt.Sprint(limit)})
			})
		}
		runParallel(fns...)
		for i, e := range exact {
			if errs[i] != nil {
				return view, errs[i]
			}
			for _, r := range results[i] {
				detail := ""
				if e.entity == "TARGET" {
					detail = str(r["target_type"]) + " / " + str(r["organism"])
				} else if p := parentOf(r); p != str(r[e.idf]) {
					detail = "parent " + p
				}
				add(resolveMatch{ChEMBLID: str(r[e.idf]), EntityType: e.entity, Name: str(r["pref_name"]), MatchedBy: e.how, Detail: detail})
			}
		}
		if len(view.Matches) == 0 {
			for _, s := range []struct{ path, coll, idf, entity string }{{"/molecule/search", "molecules", "molecule_chembl_id", "COMPOUND"}, {"/target/search", "targets", "target_chembl_id", "TARGET"}} {
				rows, _, err := chemblPage(ctx, c, s.path, s.coll, map[string]string{"q": term, "limit": "3"})
				if err != nil {
					return view, err
				}
				for _, r := range rows {
					add(resolveMatch{ChEMBLID: str(r[s.idf]), EntityType: s.entity, Name: str(r["pref_name"]), MatchedBy: "free-text search", Detail: "score " + str(r["score"])})
				}
			}
		}
	}
	if limit > 0 && len(view.Matches) > limit {
		view.Matches = view.Matches[:limit]
	}
	if len(view.Matches) == 0 {
		view.Note = "no ChEMBL entity matched; check spelling or try 'lookup search'"
	}
	return view, nil
}

func newNovelLookupResolveCmd(flags *rootFlags) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "resolve [term]",
		Short: "Turn a drug name, gene symbol, UniProt accession, InChIKey or ChEMBL ID into ChEMBL IDs",
		Long: "Use this command to turn a name, gene, accession or InChIKey into a ChEMBL ID. Do NOT use it for free-text browsing across many hits; use 'lookup search' instead.\n\n" +
			"Detects the input shape and routes it: ChEMBL IDs go to the ID lookup, InChIKeys to molecule structures, UniProt accessions to target components, and names to exact molecule name, synonym and gene-symbol matches before falling back to free-text search.",
		Example: strings.Trim(`
  chembl-pp-cli lookup resolve imatinib --agent
  chembl-pp-cli lookup resolve P00533
  chembl-pp-cli lookup resolve BSYNRYMUTXBXSQ-UHFFFAOYSA-N`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "term=aspirin"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "lookup resolve")
			}
			term := strings.TrimSpace(strings.Join(args, " "))
			if term == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a name, gene, accession, InChIKey or ChEMBL ID is required"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view, err := resolveTerm(ctx, c, term, limit)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(view.Matches) == 0 {
				return notFoundErr(fmt.Errorf("no ChEMBL entity matches %q; check spelling or try 'lookup search %s'", term, term))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Matches) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			items := make([]map[string]any, 0, len(view.Matches))
			for _, m := range view.Matches {
				items = append(items, map[string]any{"chembl_id": m.ChEMBLID, "type": m.EntityType, "name": m.Name, "matched_by": m.MatchedBy, "detail": m.Detail})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum matches to return")
	return cmd
}
