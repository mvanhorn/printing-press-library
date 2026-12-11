// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type hotspotRow struct {
	Position          int     `json:"position"`
	Reference         string  `json:"reference"`
	MeanPathogenicity float64 `json:"mean_am_pathogenicity"`
	PathogenicCount   int     `json:"likely_pathogenic_substitutions"`
	Substitutions     int     `json:"substitutions"`
	ResiduePLDDT      float64 `json:"residue_plddt"`
}

type hotspotsResult struct {
	Accession        string       `json:"accession"`
	ModelID          string       `json:"model_id"`
	MinPLDDT         float64      `json:"min_plddt"`
	PositionsScored  int          `json:"positions_scored"`
	PositionsKept    int          `json:"positions_kept"`
	PositionsSkipped int          `json:"positions_skipped_low_plddt"`
	Results          []hotspotRow `json:"results"`
	Note             string       `json:"note,omitempty"`
}

// rankHotspots averages AlphaMissense scores per position, drops positions
// whose pLDDT is below minPLDDT (or unknown), and sorts by mean descending.
func rankHotspots(rows []amRow, scores map[int]float64, minPLDDT float64, top int) (kept []hotspotRow, scored, skipped int) {
	type agg struct {
		ref   string
		sum   float64
		n     int
		lpath int
	}
	by := map[int]*agg{}
	for _, r := range rows {
		a := by[r.Position]
		if a == nil {
			a = &agg{ref: r.Reference}
			by[r.Position] = a
		}
		a.sum += r.Pathogenicity
		a.n++
		if r.Class == "likely_pathogenic" {
			a.lpath++
		}
	}
	kept = make([]hotspotRow, 0)
	for pos, a := range by {
		scored++
		pl, ok := scores[pos]
		if !ok || pl < minPLDDT {
			skipped++
			continue
		}
		kept = append(kept, hotspotRow{Position: pos, Reference: a.ref, MeanPathogenicity: roundTo(a.sum/float64(a.n), 4), PathogenicCount: a.lpath, Substitutions: a.n, ResiduePLDDT: pl})
	}
	sort.Slice(kept, func(i, j int) bool {
		if kept[i].MeanPathogenicity != kept[j].MeanPathogenicity {
			return kept[i].MeanPathogenicity > kept[j].MeanPathogenicity
		}
		return kept[i].Position < kept[j].Position
	})
	if top > 0 && len(kept) > top {
		kept = kept[:top]
	}
	return kept, scored, skipped
}

func newNovelHotspotsCmd(flags *rootFlags) *cobra.Command {
	var minPLDDT float64
	var top int
	var modelID string
	cmd := &cobra.Command{
		Use:   "hotspots [accession]",
		Short: "Rank residue positions by mean AlphaMissense pathogenicity, keeping only well-modelled residues.",
		Long: "Average AlphaMissense pathogenicity across all substitutions at each position, drop positions below --min-plddt, and rank the rest.\n" +
			"Use this command to rank positions across a whole protein. Do NOT use it for a single known variant; use 'missense' instead.",
		Example:     "  alphafold-db-pp-cli hotspots P00519 --min-plddt 70 --top 10 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "accession=Q5VSL9;--top=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "hotspots")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("accession is required"))
			}
			q, err := normalizeQualifier(args[0])
			if err != nil {
				return usageErr(err)
			}
			if minPLDDT < 0 || minPLDDT > 100 {
				return usageErr(fmt.Errorf("--min-plddt must be between 0 and 100"))
			}
			if top < 1 {
				return usageErr(fmt.Errorf("--top must be at least 1"))
			}
			p, err := lookupModel(cmd.Context(), flags, q, modelID)
			if err != nil {
				return err
			}
			rows, scores, err := alphaMissenseForModel(cmd, flags, p)
			if err != nil {
				return err
			}
			if len(scores) == 0 {
				return apiErr(fmt.Errorf("per-residue pLDDT is unavailable for %s, so positions cannot be filtered by confidence", p.id()))
			}
			kept, scored, skipped := rankHotspots(rows, scores, minPLDDT, top)
			res := hotspotsResult{Accession: q, ModelID: p.id(), MinPLDDT: minPLDDT, PositionsScored: scored, PositionsKept: scored - skipped, PositionsSkipped: skipped, Results: kept}
			if len(kept) == 0 {
				res.Note = fmt.Sprintf("no position reaches pLDDT %.0f; lower --min-plddt to include less confident residues", minPLDDT)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			if len(kept) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), res.Note)
				return nil
			}
			table := make([][]string, 0, len(kept))
			for _, r := range kept {
				table = append(table, []string{fmt.Sprintf("%s%d", r.Reference, r.Position), fmt.Sprintf("%.4f", r.MeanPathogenicity), fmt.Sprintf("%d/%d", r.PathogenicCount, r.Substitutions), fmt.Sprintf("%.1f", r.ResiduePLDDT)})
			}
			if err := flags.printTable(cmd, []string{"RESIDUE", "MEAN_AM", "LIKELY_PATH", "PLDDT"}, table); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "\n%s: %d positions scored, %d below pLDDT %.0f skipped\n", strings.ToUpper(p.id()), scored, skipped, minPLDDT)
			return nil
		},
	}
	cmd.Flags().Float64Var(&minPLDDT, "min-plddt", 70, "Only rank residues with pLDDT at or above this value")
	cmd.Flags().IntVar(&top, "top", 20, "Number of positions to return")
	cmd.Flags().StringVar(&modelID, "model", "", "Model ID to use instead of the canonical F1 model")
	return cmd
}
