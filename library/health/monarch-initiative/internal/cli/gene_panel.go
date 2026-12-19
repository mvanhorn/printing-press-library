// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type genePanelRow struct {
	Gene         string   `json:"gene"`
	Symbol       string   `json:"symbol"`
	Relation     string   `json:"relation"`
	DiseaseCount int      `json:"disease_count"`
	Diseases     []string `json:"diseases"`
	Sources      []string `json:"sources"`
}

// genePanelFetchCap bounds association rows fetched per disease and relation.
const genePanelFetchCap = 2000

type genePanelResult struct {
	Diseases []string       `json:"input_diseases"`
	Genes    []genePanelRow `json:"genes"`
	// Truncated is true when any disease had more association rows than the
	// fetch cap, so the panel may be missing genes.
	Truncated          bool     `json:"truncated"`
	IncompleteDiseases []string `json:"incomplete_diseases"`
}

// buildGenePanel folds per-disease association rows into one deduped panel.
// rows maps disease CURIE -> (relation -> associations).
func buildGenePanel(rows map[string]map[string][]kgAssoc, diseases []string) []genePanelRow {
	type acc struct {
		symbol   string
		relation string
		diseases map[string]bool
		sources  map[string]bool
	}
	genes := map[string]*acc{}
	for _, d := range diseases {
		for relation, list := range rows[d] {
			for _, a := range list {
				if kgExcluded(a) {
					continue
				}
				gid, glabel := kgOtherSide(a, d)
				if gid == "" {
					continue
				}
				g, ok := genes[gid]
				if !ok {
					g = &acc{symbol: glabel, relation: relation, diseases: map[string]bool{}, sources: map[string]bool{}}
					genes[gid] = g
				} else if g.symbol == "" && glabel != "" {
					g.symbol = glabel
				}
				if relation == "causal" {
					g.relation = "causal"
				}
				g.diseases[d] = true
				g.sources[a.PrimaryKnowledgeSource] = true
			}
		}
	}
	out := make([]genePanelRow, 0, len(genes))
	for id, g := range genes {
		ds := sortedKeys(g.diseases)
		out = append(out, genePanelRow{Gene: id, Symbol: g.symbol, Relation: g.relation, DiseaseCount: len(ds), Diseases: ds, Sources: sortedKeys(g.sources)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DiseaseCount != out[j].DiseaseCount {
			return out[i].DiseaseCount > out[j].DiseaseCount
		}
		if out[i].Relation != out[j].Relation {
			return out[i].Relation == "causal"
		}
		if out[i].Symbol != out[j].Symbol {
			return out[i].Symbol < out[j].Symbol
		}
		return out[i].Gene < out[j].Gene
	})
	return out
}

func newNovelGenePanelCmd(flags *rootFlags) *cobra.Command {
	var includeCorrelated, descendants bool

	cmd := &cobra.Command{
		Use:   "gene-panel [disease-curie...]",
		Short: "Union of causal genes across several diseases, deduped, with the diseases each gene supports.",
		Long:  "Fetch the causal (and optionally correlated) genes for each disease and merge them into one deduped panel, sorted by how many of the input diseases each gene supports.",
		Example: strings.Trim(`
  monarch-initiative-pp-cli gene-panel MONDO:0007947 MONDO:0007525 --agent
  monarch-initiative-pp-cli gene-panel MONDO:0007947,MONDO:0007525 --include-correlated --csv`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "diseases=MONDO:0007947,MONDO:0007525",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "gene-panel")
			}
			diseases := splitTerms(args)
			if len(diseases) == 0 {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("pass one or more disease CURIEs, e.g. gene-panel MONDO:0007947 MONDO:0007525")))
			}
			for _, d := range diseases {
				if !looksLikeCURIE(d) {
					return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("%q is not a CURIE; resolve names first with 'terms autocomplete --q <name>'", d)))
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "gene-panel")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Association tables return an empty 200 for unknown IDs, so check
			// each input exists first; a typo must not silently drop a disease.
			for i, d := range diseases {
				e, err := kgGetEntity(ctx, c, d)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				diseases[i] = e.ID
			}
			rows := map[string]map[string][]kgAssoc{}
			incomplete := make([]string, 0)
			for _, d := range diseases {
				rows[d] = map[string][]kgAssoc{}
				causalTotal, causal, err := kgAssocTable(ctx, c, d, kgCausalGene, genePanelFetchCap, !descendants)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				rows[d]["causal"] = causal
				capped := causalTotal > len(causal)
				if includeCorrelated {
					corrTotal, corr, err := kgAssocTable(ctx, c, d, kgCorrelatedGen, genePanelFetchCap, !descendants)
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					rows[d]["correlated"] = corr
					capped = capped || corrTotal > len(corr)
				}
				if capped {
					incomplete = append(incomplete, d)
				}
			}
			res := genePanelResult{Diseases: diseases, Genes: buildGenePanel(rows, diseases), Truncated: len(incomplete) > 0, IncompleteDiseases: incomplete}
			if res.Truncated && (flags.csv || flags.plain || flags.quiet || wantsHumanTable(cmd.OutOrStdout(), flags)) {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: panel may be incomplete; more than %d association rows for %s\n", genePanelFetchCap, scrub(strings.Join(incomplete, ", ")))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if flags.csv {
					flat := make([]map[string]any, 0, len(res.Genes))
					for _, g := range res.Genes {
						flat = append(flat, map[string]any{"symbol": g.Symbol, "gene": g.Gene, "relation": g.Relation, "disease_count": g.DiseaseCount,
							"diseases": strings.Join(g.Diseases, ";"), "sources": strings.Join(g.Sources, ";")})
					}
					return printJSONFiltered(cmd.OutOrStdout(), flat, flags)
				}
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			if len(res.Genes) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No genes are associated with these diseases.")
				return nil
			}
			out := make([][]string, 0, len(res.Genes))
			for _, g := range res.Genes {
				out = append(out, []string{g.Symbol, g.Gene, g.Relation, strconv.Itoa(g.DiseaseCount), strings.Join(g.Diseases, ",")})
			}
			printRows(cmd.OutOrStdout(), []string{"SYMBOL", "GENE", "RELATION", "DISEASES", "DISEASE_IDS"}, out)
			return nil
		},
	}
	cmd.Flags().BoolVar(&includeCorrelated, "include-correlated", false, "Also include genes correlated with (not causal for) each disease")
	cmd.Flags().BoolVar(&descendants, "descendants", false, "Include genes annotated to subtypes of each disease")
	return cmd
}
