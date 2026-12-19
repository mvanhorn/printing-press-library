// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type missenseRow struct {
	Variant       string   `json:"variant"`
	Position      int      `json:"position"`
	Reference     string   `json:"reference"`
	Alternate     string   `json:"alternate"`
	Pathogenicity float64  `json:"am_pathogenicity"`
	Class         string   `json:"am_class"`
	ResiduePLDDT  *float64 `json:"residue_plddt"`
	ResidueBand   string   `json:"residue_band"`
}

type missenseResult struct {
	Accession string        `json:"accession"`
	ModelID   string        `json:"model_id"`
	Query     string        `json:"query"`
	Results   []missenseRow `json:"results"`
}

var positionPattern = regexp.MustCompile(`^[A-Z]?([0-9]+)$`)

// alphaMissenseForModel loads AlphaMissense rows and the per-residue pLDDT map
// for one model.
func alphaMissenseForModel(cmd *cobra.Command, flags *rootFlags, p afPrediction) ([]amRow, map[int]float64, error) {
	if p.AMAnnotationsURL == "" {
		return nil, nil, notFoundErr(fmt.Errorf("%s has no AlphaMissense annotations (published for human reference proteome models only)", p.id()))
	}
	csvData, err := fetchFile(cmd.Context(), flags, p.AMAnnotationsURL)
	if err != nil {
		return nil, nil, err
	}
	rows, err := parseAlphaMissenseCSV(csvData)
	if err != nil {
		return nil, nil, apiErr(err)
	}
	scores := map[int]float64{}
	if p.PlddtDocURL != "" {
		if data, err := fetchFile(cmd.Context(), flags, p.PlddtDocURL); err == nil {
			if rc, err := parseResidueConfidence(data); err == nil {
				scores = rc.scoreMap()
			} else {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: per-residue pLDDT for %s could not be parsed, so residue bands are unknown: %v\n", p.id(), err)
			}
		} else {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: per-residue pLDDT unavailable for %s: %v\n", p.id(), err)
		}
	}
	return rows, scores, nil
}

func plddtAt(scores map[int]float64, pos int) (*float64, string) {
	v, ok := scores[pos]
	if !ok {
		return nil, "unknown"
	}
	return &v, plddtBand(&v)
}

func newNovelMissenseCmd(flags *rootFlags) *cobra.Command {
	var modelID string
	cmd := &cobra.Command{
		Use:   "missense [accession] [variant-or-position]",
		Short: "Get the AlphaMissense pathogenicity score and class for a substitution, or all substitutions at a position, next to that residue's pLDDT.",
		Long: "Look up AlphaMissense scores from the model's substitutions file. Pass a variant like G321E for one substitution, or a position like 321 for all 19.\n" +
			"Use this command for a specific variant or residue position. Do NOT use it to rank a whole protein's positions; use 'hotspots' instead.",
		Example: strings.Trim(`
  alphafold-db-pp-cli missense P00519 T315I --agent
  alphafold-db-pp-cli missense P00519 315 --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "accession=Q5VSL9;variant=M1A"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "missense")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("accession and a variant (G321E) or position (321) are required"))
			}
			q, err := normalizeQualifier(args[0])
			if err != nil {
				return usageErr(err)
			}
			query := strings.ToUpper(strings.TrimSpace(args[1]))
			var wantVariant, wantRef string
			wantPos := 0
			if m := variantPattern.FindStringSubmatch(query); m != nil {
				wantVariant = m[0]
				wantPos, _ = strconv.Atoi(m[2])
			} else if m := positionPattern.FindStringSubmatch(query); m != nil {
				wantPos, _ = strconv.Atoi(m[1])
				if len(query) > len(m[1]) {
					wantRef = query[:1]
				}
			} else {
				return usageErr(fmt.Errorf("%q is not a substitution like G321E or a position like 321", args[1]))
			}
			p, err := lookupModel(cmd.Context(), flags, q, modelID)
			if err != nil {
				return err
			}
			rows, scores, err := alphaMissenseForModel(cmd, flags, p)
			if err != nil {
				return err
			}
			res := missenseResult{Accession: q, ModelID: p.id(), Query: query, Results: make([]missenseRow, 0)}
			refAtPos := ""
			for _, r := range rows {
				if r.Position != wantPos {
					continue
				}
				refAtPos = r.Reference
				if wantVariant != "" && r.Variant != wantVariant {
					continue
				}
				v, band := plddtAt(scores, r.Position)
				res.Results = append(res.Results, missenseRow{Variant: r.Variant, Position: r.Position, Reference: r.Reference, Alternate: r.Alternate, Pathogenicity: r.Pathogenicity, Class: r.Class, ResiduePLDDT: v, ResidueBand: band})
			}
			if wantRef != "" && refAtPos != "" && refAtPos != wantRef {
				return usageErr(fmt.Errorf("residue %d of %s is %s, not %s; try %s%d", wantPos, p.id(), refAtPos, wantRef, refAtPos, wantPos))
			}
			if len(res.Results) == 0 {
				if refAtPos != "" && wantVariant != "" && refAtPos != wantVariant[:1] {
					return usageErr(fmt.Errorf("residue %d of %s is %s, not %s; try %s%d%s", wantPos, p.id(), refAtPos, wantVariant[:1], refAtPos, wantPos, wantVariant[len(wantVariant)-1:]))
				}
				return notFoundErr(fmt.Errorf("no AlphaMissense score for %s in %s", query, p.id()))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			table := make([][]string, 0, len(res.Results))
			for _, r := range res.Results {
				table = append(table, []string{r.Variant, fmt.Sprintf("%.4f", r.Pathogenicity), r.Class, floatPtrString(r.ResiduePLDDT), r.ResidueBand})
			}
			return flags.printTable(cmd, []string{"VARIANT", "AM_PATHOGENICITY", "AM_CLASS", "PLDDT", "BAND"}, table)
		},
	}
	cmd.Flags().StringVar(&modelID, "model", "", "Model ID to use instead of the canonical F1 model")
	return cmd
}
