// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type differentialMatch struct {
	QueryTerm      string  `json:"query_term"`
	QueryLabel     string  `json:"query_label"`
	MatchedTerm    string  `json:"matched_term"`
	MatchedLabel   string  `json:"matched_label"`
	Score          float64 `json:"score"`
	SharedAncestor string  `json:"shared_ancestor_label,omitempty"`
}

type differentialRow struct {
	Rank                 int                 `json:"rank"`
	ID                   string              `json:"id"`
	Name                 string              `json:"name"`
	Score                float64             `json:"score"`
	CausalGenes          []string            `json:"causal_genes"`
	GeneCount            int                 `json:"causal_gene_count"`
	CausalGenesTruncated bool                `json:"causal_genes_truncated"`
	Matches              []differentialMatch `json:"matches"`
}

type differentialResult struct {
	Group   string            `json:"group"`
	Terms   []string          `json:"terms"`
	Results []differentialRow `json:"results"`
}

type semsimSearchHit struct {
	Subject struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Symbol string `json:"symbol"`
	} `json:"subject"`
	Score      float64 `json:"score"`
	Similarity struct {
		ObjectBestMatches map[string]struct {
			MatchSource        string  `json:"match_source"`
			MatchSourceLabel   string  `json:"match_source_label"`
			MatchTarget        string  `json:"match_target"`
			MatchTargetLabel   string  `json:"match_target_label"`
			Score              float64 `json:"score"`
			MatchSubsumerLabel string  `json:"match_subsumer_label"`
		} `json:"object_best_matches"`
	} `json:"similarity"`
}

func newNovelDifferentialCmd(flags *rootFlags) *cobra.Command {
	var fromText, group string
	var top, genesPer int
	var includeObsolete bool

	cmd := &cobra.Command{
		Use:   "differential [HP:...,HP:...]",
		Short: "Rank candidate diseases for a list of HPO phenotypes and see each candidate's causal genes in the same table.",
		Long: "Rank candidate diseases (or genes, with --group) for a phenotype profile using Monarch semantic similarity, then attach each candidate disease's causal genes and the per-phenotype best matches.\n\n" +
			"Ranking is Monarch semsim similarity passed through unchanged; it favors sparsely annotated rare diseases, so a well-known diagnosis can rank below narrower entities. Check a suspected diagnosis directly with 'explain-match <MONDO-id> --patient <HP-ids>'.\n\n" +
			"Use this command to rank candidate diseases for a patient phenotype list. Do NOT use it to score one known disease against a patient; use 'explain-match' instead.",
		Example: strings.Trim(`
  monarch-initiative-pp-cli differential HP:0001166,HP:0001519,HP:0000545 --top 5 --agent
  monarch-initiative-pp-cli differential --from-text "tall stature, arachnodactyly and myopia"
  monarch-initiative-pp-cli differential HP:0001166,HP:0001519 --group "Human Genes"`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "terms=HP:0001166,HP:0001519,HP:0000545;--top=3",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "differential")
			}
			g, err := normalizeSemsimGroup(group)
			if err != nil {
				return dryRunValidationErr(cmd, flags, usageErr(err))
			}
			if top < 1 || top > 50 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--top must be between 1 and 50, got %d", top)))
			}
			if genesPer < 0 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--genes must be >= 0, got %d", genesPer)))
			}
			terms := splitTerms(args)
			for _, t := range terms {
				if !looksLikeCURIE(t) {
					return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("%q is not a CURIE; use phenotype IDs like HP:0001166 or --from-text", t)))
				}
			}
			if len(terms) == 0 && strings.TrimSpace(fromText) == "" {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("pass phenotype CURIEs (e.g. HP:0001166,HP:0001519) or --from-text \"...\"")))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "differential")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			if strings.TrimSpace(fromText) != "" {
				grounded, err := groundPhenotypes(ctx, c, fromText)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				terms = splitTerms(append(terms, grounded...))
			}
			if len(terms) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass phenotype CURIEs (e.g. HP:0001166,HP:0001519) or --from-text \"...\""))
			}
			for _, t := range terms {
				if !looksLikeCURIE(t) {
					return usageErr(fmt.Errorf("%q is not a CURIE; use phenotype IDs like HP:0001166 or --from-text", t))
				}
			}

			// Upstream ranking depends on the requested limit, so always ask for
			// the maximum and cut locally; --top then never changes the order.
			const fetch = 50
			path := replacePathParam(replacePathParam("/v3/api/semsim/search/{termset}/{group}", "termset", strings.Join(terms, ",")), "group", g)
			data, err := c.Get(ctx, path, map[string]string{"limit": strconv.Itoa(fetch)})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var hits []semsimSearchHit
			if err := json.Unmarshal(data, &hits); err != nil {
				return fmt.Errorf("decoding semsim search results: %w", err)
			}

			res := differentialResult{Group: g, Terms: terms, Results: make([]differentialRow, 0)}
			for _, h := range hits {
				if len(res.Results) >= top {
					break
				}
				name := h.Subject.Name
				if name == "" {
					name = h.Subject.Symbol
				}
				if !includeObsolete && strings.HasPrefix(strings.ToLower(name), "obsolete") {
					continue
				}
				row := differentialRow{Rank: len(res.Results) + 1, ID: h.Subject.ID, Name: name, Score: h.Score, CausalGenes: make([]string, 0), Matches: make([]differentialMatch, 0)}
				for _, t := range terms {
					m, ok := h.Similarity.ObjectBestMatches[t]
					if !ok {
						continue
					}
					row.Matches = append(row.Matches, differentialMatch{QueryTerm: t, QueryLabel: m.MatchSourceLabel, MatchedTerm: m.MatchTarget, MatchedLabel: m.MatchTargetLabel, Score: m.Score, SharedAncestor: m.MatchSubsumerLabel})
				}
				if g == "Human Diseases" && genesPer > 0 {
					genes, n, trunc, err := causalGeneSymbols(ctx, c, h.Subject.ID, genesPer)
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					row.CausalGenes, row.GeneCount, row.CausalGenesTruncated = genes, n, trunc
				}
				res.Results = append(res.Results, row)
			}

			var truncatedDiseases []string
			for _, r := range res.Results {
				if r.CausalGenesTruncated {
					truncatedDiseases = append(truncatedDiseases, r.ID)
				}
			}
			if len(truncatedDiseases) > 0 && (flags.csv || flags.plain || flags.quiet || wantsHumanTable(cmd.OutOrStdout(), flags)) {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: causal gene list truncated at %d association rows for %s\n", kgMaxPageSize, scrub(strings.Join(truncatedDiseases, ", ")))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, "causal_genes_truncated")
			}
			if len(res.Results) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No candidates matched these phenotypes.")
				return nil
			}
			rows := make([][]string, 0, len(res.Results))
			for _, r := range res.Results {
				rows = append(rows, []string{strconv.Itoa(r.Rank), r.ID, r.Name, strconv.FormatFloat(r.Score, 'f', 2, 64), strings.Join(r.CausalGenes, ",")})
			}
			printRows(cmd.OutOrStdout(), []string{"RANK", "ID", "NAME", "SCORE", "CAUSAL_GENES"}, rows)
			return nil
		},
	}
	cmd.Flags().StringVar(&fromText, "from-text", "", "Free-text clinical description; phenotype terms are grounded to HPO via Monarch's annotator")
	cmd.Flags().StringVar(&group, "group", "Human Diseases", "Entities to rank: Human Diseases, Human Genes, Mouse Genes, Rat Genes, Zebrafish Genes, C. Elegans Genes")
	cmd.Flags().IntVar(&top, "top", 10, "Number of ranked candidates to return (1-50)")
	cmd.Flags().IntVar(&genesPer, "genes", 5, "Causal genes to list per candidate disease (0 skips the gene lookup)")
	cmd.Flags().BoolVar(&includeObsolete, "include-obsolete", false, "Keep candidates whose name marks them obsolete")
	return cmd
}

// causalGeneSymbols returns up to max distinct positive causal gene symbols for
// a disease, the total distinct count seen in the fetched page, and whether the
// upstream association table exceeded the fetch cap.
func causalGeneSymbols(ctx context.Context, c kgGetter, diseaseID string, max int) ([]string, int, bool, error) {
	rowsTotal, rows, err := kgAssocTable(ctx, c, diseaseID, kgCausalGene, kgMaxPageSize, true)
	if err != nil {
		return nil, 0, false, err
	}
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, r := range rows {
		if kgExcluded(r) {
			continue
		}
		id, label := kgOtherSide(r, diseaseID)
		if label == "" {
			label = id
		}
		if label == "" || seen[label] {
			continue
		}
		seen[label] = true
		if len(out) < max {
			out = append(out, label)
		}
	}
	return out, len(seen), rowsTotal > len(rows), nil
}

// groundPhenotypes maps free text to HPO CURIEs with the annotate/entities endpoint.
func groundPhenotypes(ctx context.Context, c kgGetter, text string) ([]string, error) {
	data, err := c.Get(ctx, "/v3/api/annotate/entities", map[string]string{"text": text})
	if err != nil {
		return nil, err
	}
	var spans []struct {
		Tokens []struct {
			ID string `json:"id"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(data, &spans); err != nil {
		return nil, fmt.Errorf("decoding annotation results: %w", err)
	}
	out := make([]string, 0)
	for _, s := range spans {
		for _, t := range s.Tokens {
			if strings.HasPrefix(t.ID, "HP:") {
				out = append(out, t.ID)
				break
			}
		}
	}
	return out, nil
}
