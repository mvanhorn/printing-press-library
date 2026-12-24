// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type confidenceSegment struct {
	Start     int     `json:"start"`
	End       int     `json:"end"`
	Length    int     `json:"length"`
	MeanPLDDT float64 `json:"mean_plddt"`
	MinPLDDT  float64 `json:"min_plddt"`
}

type regionsResult struct {
	Accession     string              `json:"accession"`
	ModelID       string              `json:"model_id"`
	Version       *int                `json:"version"`
	Threshold     float64             `json:"threshold"`
	MinLength     int                 `json:"min_length"`
	Residues      int                 `json:"residues"`
	LowResidues   int                 `json:"low_residues"`
	LowSegments   []confidenceSegment `json:"low_segments"`
	KeepSegments  []confidenceSegment `json:"keep_segments"`
	Selection     string              `json:"selection"`
	SelectionMode string              `json:"selection_format"`
}

// computeSegments run-length-encodes residues into segments that are below
// (low=true) or at/above (low=false) the threshold. Low runs shorter than
// minLength are absorbed into the surrounding keep segments.
func computeSegments(rc residueConfidence, threshold float64, minLength int) (low, keep []confidenceSegment) {
	low = make([]confidenceSegment, 0)
	keep = make([]confidenceSegment, 0)
	n := len(rc.ResidueNumber)
	if n == 0 {
		return
	}
	isLow := make([]bool, n)
	for i := 0; i < n; i++ {
		isLow[i] = rc.ConfidenceScore[i] < threshold
	}
	// Absorb short low runs.
	if minLength > 1 {
		for i := 0; i < n; {
			if !isLow[i] {
				i++
				continue
			}
			j := i
			for j < n && isLow[j] {
				j++
			}
			if j-i < minLength {
				for k := i; k < j; k++ {
					isLow[k] = false
				}
			}
			i = j
		}
	}
	for i := 0; i < n; {
		j := i
		for j < n && isLow[j] == isLow[i] && (j == i || rc.ResidueNumber[j] == rc.ResidueNumber[j-1]+1) {
			j++
		}
		sum, minV := 0.0, rc.ConfidenceScore[i]
		for k := i; k < j; k++ {
			sum += rc.ConfidenceScore[k]
			if rc.ConfidenceScore[k] < minV {
				minV = rc.ConfidenceScore[k]
			}
		}
		seg := confidenceSegment{Start: rc.ResidueNumber[i], End: rc.ResidueNumber[j-1], Length: j - i, MeanPLDDT: roundTo(sum/float64(j-i), 2), MinPLDDT: minV}
		if isLow[i] {
			low = append(low, seg)
		} else {
			keep = append(keep, seg)
		}
		i = j
	}
	return
}

func formatSelection(segs []confidenceSegment, mode string) string {
	if len(segs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(segs))
	for _, s := range segs {
		if s.Start == s.End {
			parts = append(parts, fmt.Sprintf("%d", s.Start))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", s.Start, s.End))
		}
	}
	switch mode {
	case "pymol":
		return "select confident, polymer and resi " + strings.Join(parts, "+")
	case "chimerax":
		return "select :" + strings.Join(parts, ",")
	default:
		return strings.Join(parts, ",")
	}
}

func newNovelRegionsCmd(flags *rootFlags) *cobra.Command {
	var below float64
	var minLength int
	var format, modelID string

	cmd := &cobra.Command{
		Use:   "regions [accession]",
		Short: "Turn per-residue pLDDT into contiguous low- and high-confidence segments, with ready PyMOL or ChimeraX selections.",
		Long: "Fetch the model's per-residue pLDDT file and collapse it into contiguous low-confidence segments (below --below) and keep segments.\n" +
			"Use this command to find WHERE confidence is low along the chain. Do NOT use it for whole-model mean pLDDT or band fractions; use 'confidence' instead.",
		Example: strings.Trim(`
  alphafold-db-pp-cli regions P00520 --below 70 --agent
  alphafold-db-pp-cli regions P00520 --below 70 --min-length 5 --format pymol`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "accession=P00520"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "regions")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("accession is required"))
			}
			q, err := normalizeQualifier(args[0])
			if err != nil {
				return usageErr(err)
			}
			if below <= 0 || below > 100 {
				return usageErr(fmt.Errorf("--below must be between 0 and 100, got %v", below))
			}
			if minLength < 1 {
				return usageErr(fmt.Errorf("--min-length must be at least 1"))
			}
			format = strings.ToLower(format)
			if format != "ranges" && format != "pymol" && format != "chimerax" {
				return usageErr(fmt.Errorf("--format must be ranges, pymol or chimerax"))
			}
			p, err := lookupModel(cmd.Context(), flags, q, modelID)
			if err != nil {
				return err
			}
			data, err := fetchFile(cmd.Context(), flags, p.PlddtDocURL)
			if err != nil {
				return err
			}
			rc, err := parseResidueConfidence(data)
			if err != nil {
				return apiErr(err)
			}
			low, keep := computeSegments(rc, below, minLength)
			lowCount := 0
			for _, s := range low {
				lowCount += s.Length
			}
			res := regionsResult{
				Accession: q, ModelID: p.id(), Version: p.LatestVersion, Threshold: below, MinLength: minLength,
				Residues: len(rc.ResidueNumber), LowResidues: lowCount, LowSegments: low, KeepSegments: keep,
				Selection: formatSelection(keep, format), SelectionMode: format,
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			if format != "ranges" {
				fmt.Fprintln(cmd.OutOrStdout(), res.Selection)
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s (v%s): %d of %d residues below pLDDT %.0f\n", res.ModelID, intPtrString(res.Version), lowCount, res.Residues, below)
			for _, s := range low {
				fmt.Fprintf(cmd.OutOrStdout(), "  low   %d-%d  (%d residues, mean %.1f)\n", s.Start, s.End, s.Length, s.MeanPLDDT)
			}
			for _, s := range keep {
				fmt.Fprintf(cmd.OutOrStdout(), "  keep  %d-%d  (%d residues, mean %.1f)\n", s.Start, s.End, s.Length, s.MeanPLDDT)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "keep ranges: %s\n", res.Selection)
			return nil
		},
	}
	cmd.Flags().Float64Var(&below, "below", 70, "pLDDT threshold; residues below it are low confidence (AlphaFold bands: 50, 70, 90)")
	cmd.Flags().IntVar(&minLength, "min-length", 1, "Ignore low-confidence runs shorter than this many residues")
	cmd.Flags().StringVar(&format, "format", "ranges", "Selection format for keep segments: ranges, pymol or chimerax")
	cmd.Flags().StringVar(&modelID, "model", "", "Model ID to use instead of the canonical F1 model (for example AF-Q5VSL9-2-F1)")
	return cmd
}
