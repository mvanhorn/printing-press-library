// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type dossierLink struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Frequency string   `json:"frequency,omitempty"`
	Sources   []string `json:"sources"`
}

type dossierSection struct {
	Category        string `json:"category"`
	Total           int    `json:"total"`
	AssociationRows int    `json:"association_rows"`
	Shown           int    `json:"shown"`
	// Truncated is true when items is not the complete distinct list, either
	// because --top cut it or because the association fetch hit its page cap.
	Truncated bool `json:"truncated"`
	// FetchIncomplete is true only when the association fetch hit its page
	// cap, so total itself undercounts the upstream rows.
	FetchIncomplete bool          `json:"fetch_incomplete"`
	Items           []dossierLink `json:"items"`
}

type dossierBodySystem struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type dossierResult struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Category    string              `json:"category"`
	Taxon       string              `json:"taxon,omitempty"`
	Description string              `json:"description,omitempty"`
	Synonyms    []string            `json:"synonyms"`
	Xrefs       []string            `json:"xrefs"`
	Genes       *dossierSection     `json:"causal_genes,omitempty"`
	Diseases    *dossierSection     `json:"diseases,omitempty"`
	Phenotypes  *dossierSection     `json:"phenotypes,omitempty"`
	BodySystems []dossierBodySystem `json:"body_systems,omitempty"`
}

func capStrings(in []string, n int) []string {
	out := make([]string, 0)
	for _, s := range in {
		if len(out) >= n {
			break
		}
		out = append(out, s)
	}
	return out
}

func newNovelDossierCmd(flags *rootFlags) *cobra.Command {
	var top int

	cmd := &cobra.Command{
		Use:   "dossier [curie-or-name]",
		Short: "One-shot summary of a disease or gene: identity, synonyms, top causal genes, top phenotypes, and body-system breakdown.",
		Long: "Build a compact summary of one Monarch entity. Diseases get causal genes, phenotypes (most frequent first) and a body-system breakdown; genes get the diseases they cause and their phenotypes; phenotypes get the diseases that list them. Names are resolved with autocomplete.\n\n" +
			"Use this command for a compact one-shot summary of a disease or gene. Do NOT use it for full paged association lists; use 'entity association-table' instead.",
		Example: strings.Trim(`
  monarch-initiative-pp-cli dossier MONDO:0007947 --agent
  monarch-initiative-pp-cli dossier HGNC:3603 --top 10
  monarch-initiative-pp-cli dossier "marfan syndrome" --json --select name,causal_genes.items`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "entity=MONDO:0007947",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "dossier")
			}
			input := strings.TrimSpace(strings.Join(args, " "))
			if input == "" {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("pass a CURIE (e.g. MONDO:0007947) or a name (e.g. \"marfan syndrome\")")))
			}
			if top < 1 || top > 100 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--top must be between 1 and 100, got %d", top)))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "dossier")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			id, err := kgResolve(ctx, c, input)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			e, err := kgGetEntity(ctx, c, id)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			name := e.Name
			if name == "" {
				name = e.Symbol
			}
			res := dossierResult{ID: e.ID, Name: name, Category: e.Category, Taxon: e.InTaxon, Description: e.Description,
				Synonyms: capStrings(e.Synonym, 10), Xrefs: capStrings(e.Xref, 15)}

			section := func(category string, phenotypeSort bool) (*dossierSection, error) {
				// Fetch one full page so totals count distinct entities, not
				// per-source association rows, and sources merge per item.
				rowsTotal, rows, err := kgAssocTable(ctx, c, e.ID, category, kgMaxPageSize, true)
				if err != nil {
					return nil, err
				}
				index := map[string]int{}
				srcs := map[string]map[string]bool{}
				links := make([]dossierLink, 0)
				ranks := map[string]int{}
				for _, r := range rows {
					if kgExcluded(r) {
						continue
					}
					oid, olabel := kgOtherSide(r, e.ID)
					if oid == "" {
						continue
					}
					if idx, ok := index[oid]; !ok {
						index[oid] = len(links)
						srcs[oid] = map[string]bool{}
						links = append(links, dossierLink{ID: oid, Label: olabel, Frequency: r.FrequencyQualifierLabel})
						ranks[oid] = frequencyRank(r.FrequencyQualifier)
					} else {
						if links[idx].Label == "" && olabel != "" {
							links[idx].Label = olabel
						}
						if fr := frequencyRank(r.FrequencyQualifier); fr < ranks[oid] || (fr == ranks[oid] && links[idx].Frequency == "" && r.FrequencyQualifierLabel != "") {
							ranks[oid] = fr
							links[idx].Frequency = r.FrequencyQualifierLabel
						}
					}
					srcs[oid][r.PrimaryKnowledgeSource] = true
				}
				for i := range links {
					links[i].Sources = sortedKeys(srcs[links[i].ID])
				}
				distinct := len(links)
				if phenotypeSort {
					sort.SliceStable(links, func(i, j int) bool { return ranks[links[i].ID] < ranks[links[j].ID] })
				}
				if len(links) > top {
					links = links[:top]
				}
				fetchIncomplete := rowsTotal > len(rows)
				return &dossierSection{Category: category, Total: distinct, AssociationRows: rowsTotal, Shown: len(links), Truncated: fetchIncomplete || len(links) < distinct, FetchIncomplete: fetchIncomplete, Items: links}, nil
			}

			switch e.Category {
			case "biolink:Disease":
				if res.Genes, err = section(kgCausalGene, false); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if res.Phenotypes, err = section(kgDiseasePheno, true); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				data, err := c.Get(ctx, replacePathParam("/v3/api/histopheno/{id}", "id", e.ID), nil)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				var hp struct {
					Items []dossierBodySystem `json:"items"`
				}
				if err := json.Unmarshal(data, &hp); err != nil {
					return fmt.Errorf("decoding histopheno: %w", err)
				}
				res.BodySystems = make([]dossierBodySystem, 0)
				for _, b := range hp.Items {
					if b.Count > 0 {
						res.BodySystems = append(res.BodySystems, b)
					}
				}
			case "biolink:Gene":
				if res.Diseases, err = section(kgCausalGene, false); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if res.Phenotypes, err = section(kgGenePheno, false); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
			case "biolink:PhenotypicFeature":
				if res.Diseases, err = section(kgDiseasePheno, false); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
			}

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if flags.csv || flags.plain || flags.quiet {
					for _, s := range []struct {
						title string
						sec   *dossierSection
					}{{"causal_genes", res.Genes}, {"diseases", res.Diseases}, {"phenotypes", res.Phenotypes}} {
						if s.sec != nil && s.sec.FetchIncomplete {
							fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s truncated: %d distinct in the first %d of %d associations\n", s.title, s.sec.Total, kgMaxPageSize, s.sec.AssociationRows)
						}
					}
				}
				return printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, "frequency")
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s  %s  (%s)\n", scrub(res.ID), scrub(res.Name), scrub(res.Category))
			if res.Description != "" {
				fmt.Fprintf(w, "%s\n", scrub(res.Description))
			}
			if len(res.Synonyms) > 0 {
				fmt.Fprintf(w, "Synonyms: %s\n", scrub(strings.Join(res.Synonyms, "; ")))
			}
			for _, s := range []struct {
				title string
				sec   *dossierSection
			}{{"Causal genes", res.Genes}, {"Diseases", res.Diseases}, {"Phenotypes", res.Phenotypes}} {
				if s.sec == nil {
					continue
				}
				if s.sec.FetchIncomplete {
					fmt.Fprintf(w, "\n%s (%d distinct in the first %d of %d associations):\n", s.title, s.sec.Total, kgMaxPageSize, s.sec.AssociationRows)
				} else {
					fmt.Fprintf(w, "\n%s (%d total):\n", s.title, s.sec.Total)
				}
				for _, it := range s.sec.Items {
					line := "  " + scrub(it.ID) + "  " + scrub(it.Label)
					if it.Frequency != "" {
						line += "  [" + scrub(it.Frequency) + "]"
					}
					fmt.Fprintln(w, line)
				}
			}
			if len(res.BodySystems) > 0 {
				fmt.Fprintln(w, "\nBody systems:")
				for _, b := range res.BodySystems {
					fmt.Fprintf(w, "  %-20s %s\n", scrub(b.Label), strconv.Itoa(b.Count))
				}
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&top, "top", 5, "Items to keep per section (1-100)")
	return cmd
}
