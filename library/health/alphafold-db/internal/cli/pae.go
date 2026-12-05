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

type residueRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

func parseResidueRange(s string) (residueRange, error) {
	parts := strings.SplitN(strings.TrimSpace(s), "-", 2)
	if len(parts) != 2 {
		return residueRange{}, fmt.Errorf("range %q must look like START-END (for example 1-120)", s)
	}
	a, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	b, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || a < 1 || b < a {
		return residueRange{}, fmt.Errorf("range %q must look like START-END with 1 <= START <= END", s)
	}
	return residueRange{Start: a, End: b}, nil
}

type paeBlock struct {
	Name   string  `json:"name"`
	Mean   float64 `json:"mean"`
	Median float64 `json:"median"`
	Max    float64 `json:"max"`
	Pairs  int     `json:"pairs"`
	sum    float64
}

type paeResult struct {
	Accession   string       `json:"accession"`
	ModelID     string       `json:"model_id"`
	Version     *int         `json:"version"`
	Residues    int          `json:"residues"`
	RangeA      residueRange `json:"range_a"`
	RangeB      residueRange `json:"range_b"`
	Blocks      []paeBlock   `json:"blocks"`
	InterMean   float64      `json:"inter_mean_pae"`
	Verdict     string       `json:"verdict"`
	VerdictNote string       `json:"verdict_note"`
}

// parsePAE reads the AlphaFold PAE JSON: either a list with one object or a
// bare object holding predicted_aligned_error as an N x N matrix.
func parsePAE(data []byte) ([][]float64, error) {
	type doc struct {
		Matrix [][]float64 `json:"predicted_aligned_error"`
	}
	var list []doc
	if err := json.Unmarshal(data, &list); err == nil && len(list) > 0 && len(list[0].Matrix) > 0 {
		return list[0].Matrix, nil
	}
	var one doc
	if err := json.Unmarshal(data, &one); err == nil && len(one.Matrix) > 0 {
		return one.Matrix, nil
	}
	return nil, fmt.Errorf("PAE file has no predicted_aligned_error matrix")
}

// paeBlockStats summarises matrix[i][j] for residues i in rows, j in cols
// (1-based residue numbers). Diagonal entries are skipped.
func paeBlockStats(m [][]float64, name string, rows, cols residueRange) paeBlock {
	vals := make([]float64, 0)
	for i := rows.Start; i <= rows.End && i <= len(m); i++ {
		row := m[i-1]
		for j := cols.Start; j <= cols.End && j <= len(row); j++ {
			if i == j {
				continue
			}
			vals = append(vals, row[j-1])
		}
	}
	b := paeBlock{Name: name, Pairs: len(vals)}
	if len(vals) == 0 {
		return b
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
		if v > b.Max {
			b.Max = v
		}
	}
	sort.Float64s(vals)
	mid := len(vals) / 2
	if len(vals)%2 == 0 {
		b.Median = (vals[mid-1] + vals[mid]) / 2
	} else {
		b.Median = vals[mid]
	}
	b.sum = sum
	b.Mean = roundTo(sum/float64(len(vals)), 2)
	b.Median = roundTo(b.Median, 2)
	return b
}

func paeVerdict(inter float64) (string, string) {
	switch {
	case inter < 5:
		return "confident", "relative placement of the two ranges is reliable (mean inter-range PAE under 5 A)"
	case inter < 10:
		return "moderate", "relative placement is roughly right but not precise (mean inter-range PAE 5-10 A)"
	default:
		return "low", "relative placement of the two ranges should not be trusted (mean inter-range PAE 10 A or more)"
	}
}

func newNovelPaeCmd(flags *rootFlags) *cobra.Command {
	var between []string
	var modelID string

	cmd := &cobra.Command{
		Use:   "pae [accession]",
		Short: "Get mean, median and max predicted aligned error between two residue ranges to judge whether two domains are placed reliably.",
		Long: "Fetch the model's predicted aligned error (PAE) matrix and summarise the block between two residue ranges, plus each range's internal PAE.\n" +
			"Low inter-range PAE means the relative position of the two ranges is reliable even if each is well modelled on its own.",
		Example:     "  alphafold-db-pp-cli pae P00520 --between 1-60 --between 240-500 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "accession=P00520;--between=1-60;--between=240-500"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pae")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("accession is required"))
			}
			q, err := normalizeQualifier(args[0])
			if err != nil {
				return usageErr(err)
			}
			ranges := make([]string, 0, 2)
			for _, b := range between {
				for _, part := range strings.Fields(strings.ReplaceAll(b, ",", " ")) {
					ranges = append(ranges, part)
				}
			}
			ranges = append(ranges, args[1:]...)
			if len(ranges) != 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--between needs exactly two ranges, for example --between 1-120 --between 200-310"))
			}
			ra, err := parseResidueRange(ranges[0])
			if err != nil {
				return usageErr(err)
			}
			rb, err := parseResidueRange(ranges[1])
			if err != nil {
				return usageErr(err)
			}
			p, err := lookupModel(cmd.Context(), flags, q, modelID)
			if err != nil {
				return err
			}
			data, err := fetchFile(cmd.Context(), flags, p.PaeDocURL)
			if err != nil {
				return err
			}
			m, err := parsePAE(data)
			if err != nil {
				return apiErr(err)
			}
			n := len(m)
			if ra.End > n || rb.End > n {
				return usageErr(fmt.Errorf("ranges must fall within residues 1-%d of %s", n, p.id()))
			}
			ab := paeBlockStats(m, "a_to_b", ra, rb)
			ba := paeBlockStats(m, "b_to_a", rb, ra)
			if ab.Pairs+ba.Pairs == 0 {
				return usageErr(fmt.Errorf("ranges %d-%d and %d-%d share no off-diagonal residue pairs; pass two different ranges", ra.Start, ra.End, rb.Start, rb.End))
			}
			inter := roundTo((ab.sum+ba.sum)/float64(ab.Pairs+ba.Pairs), 2)
			verdict, note := paeVerdict(inter)
			res := paeResult{
				Accession: q, ModelID: p.id(), Version: p.LatestVersion, Residues: n, RangeA: ra, RangeB: rb,
				Blocks:    []paeBlock{ab, ba, paeBlockStats(m, "within_a", ra, ra), paeBlockStats(m, "within_b", rb, rb)},
				InterMean: inter, Verdict: verdict, VerdictNote: note,
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: ranges %d-%d and %d-%d\n", res.ModelID, ra.Start, ra.End, rb.Start, rb.End)
			for _, b := range res.Blocks {
				fmt.Fprintf(cmd.OutOrStdout(), "  %-9s mean %.2f  median %.2f  max %.2f  (%d pairs)\n", b.Name, b.Mean, b.Median, b.Max, b.Pairs)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "verdict: %s - %s\n", verdict, note)
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&between, "between", nil, "Residue range START-END; pass twice (or once as '1-120,200-310') to compare two ranges")
	cmd.Flags().StringVar(&modelID, "model", "", "Model ID to use instead of the canonical F1 model")
	return cmd
}
