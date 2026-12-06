// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source computed

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

// triageBuckets lists buckets in precedence order; a row lands in the first
// bucket whose rule it fails.
var triageBuckets = []string{"not_found", "low", "ambiguous", "postcode_mismatch", "street_fallback", "ok"}

var leadingHouseNumber = regexp.MustCompile(`^\s*\d+`)

type triageRow struct {
	Line    int      `json:"line"`
	Bucket  string   `json:"bucket"`
	Reasons []string `json:"reasons"`
	Label   string   `json:"result_label"`
	Score   string   `json:"result_score"`
	Type    string   `json:"result_type"`
}

type triageReport struct {
	File     string         `json:"file"`
	Total    int            `json:"total"`
	Counts   map[string]int `json:"counts"`
	OutDir   string         `json:"out_dir,omitempty"`
	Rows     []triageRow    `json:"rows"`
	Warnings []string       `json:"warnings,omitempty"`
}

type triageRules struct {
	MinScore       float64
	MinGap         float64
	PostcodeColumn string
	AddressColumn  string
}

// classifyTriageRow applies the triage rules to one geocoded row.
func classifyTriageRow(t csvTable, row []string, r triageRules) (string, []string) {
	reasons := make([]string, 0)
	status := strings.TrimSpace(t.get(row, "result_status"))
	label := strings.TrimSpace(t.get(row, "result_label"))
	if label == "" || (status != "" && status != "ok") {
		if status == "" {
			status = "no result"
		}
		return "not_found", append(reasons, "result_status "+status)
	}
	score := parseFloatOr(t.get(row, "result_score"), 0)
	next := parseFloatOr(t.get(row, "result_score_next"), 0)
	if score < r.MinScore {
		reasons = append(reasons, fmt.Sprintf("score %.3f < %.2f", score, r.MinScore))
	}
	if strings.TrimSpace(t.get(row, "result_score_next")) != "" && score-next < r.MinGap {
		reasons = append(reasons, fmt.Sprintf("runner-up within %.3f", score-next))
	}
	if r.PostcodeColumn != "" {
		in := strings.TrimSpace(t.get(row, r.PostcodeColumn))
		out := strings.TrimSpace(t.get(row, "result_postcode"))
		if in != "" && out != "" && in != out {
			reasons = append(reasons, fmt.Sprintf("input postcode %s, matched %s", in, out))
		}
	}
	rtype := strings.TrimSpace(t.get(row, "result_type"))
	addr := t.get(row, r.AddressColumn)
	if r.AddressColumn != "" && rtype != "" && rtype != "housenumber" && leadingHouseNumber.MatchString(addr) {
		reasons = append(reasons, "input has a house number but matched a "+rtype)
	}
	if len(reasons) == 0 {
		return "ok", reasons
	}
	switch {
	case strings.HasPrefix(reasons[0], "score"):
		return "low", reasons
	case strings.HasPrefix(reasons[0], "runner-up"):
		return "ambiguous", reasons
	case strings.HasPrefix(reasons[0], "input postcode"):
		return "postcode_mismatch", reasons
	default:
		return "street_fallback", reasons
	}
}

func newNovelTriageCmd(flags *rootFlags) *cobra.Command {
	var minScore, minGap float64
	var outDir, postcodeColumn, addressColumn string
	var summary bool

	cmd := &cobra.Command{
		Use:   "triage <geocoded.csv>",
		Short: "Split a geocoded CSV into ok, ambiguous, low, street_fallback, postcode_mismatch and not_found buckets with counts.",
		Long: strings.Trim(`
Read a CSV already enriched by 'geocode search-csv' or 'batch geocode'
(result_score, result_score_next, result_type, result_postcode, result_status
columns) and sort every row into one review bucket, in this precedence:
not_found, low, ambiguous, postcode_mismatch, street_fallback, ok.
With --out-dir, one CSV per bucket is written (header-only when empty).
Works offline; no API call is made.

Use this command to sort a CSV that is already geocoded. Do NOT use this command to geocode a file; use 'batch geocode' first.`, "\n"),
		Example: strings.Trim(`
  ban-adresse-pp-cli triage examples/sample-geocoded.csv --postcode-column cp --address-column adresse
  ban-adresse-pp-cli triage results.csv --min-score 0.7 --out-dir review --summary`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only": "true",
			// Reads a local CSV path; MCP runs in an empty sandbox dir, so hide it there.
			"mcp:hidden":     "true",
			"pp:data-source": "computed",
			"pp:happy-args":  "file=examples/sample-geocoded.csv;--postcode-column=cp;--address-column=adresse",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if err := requireFiniteFlags(map[string]float64{"min-score": minScore, "min-gap": minGap}); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "triage")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a geocoded CSV file argument is required"))
			}
			t, err := readCSVFile(args[0])
			if err != nil {
				return usageErr(err)
			}
			if t.index("result_score") < 0 || t.index("result_status") < 0 {
				return usageErr(fmt.Errorf("%s has no result_score/result_status columns; geocode it first with 'batch geocode'", args[0]))
			}
			for _, col := range []string{postcodeColumn, addressColumn} {
				if col != "" && t.index(col) < 0 {
					return usageErr(fmt.Errorf("column %q is not in the CSV header", col))
				}
			}
			rules := triageRules{MinScore: minScore, MinGap: minGap, PostcodeColumn: postcodeColumn, AddressColumn: addressColumn}
			rep := triageReport{File: args[0], Counts: map[string]int{}, Rows: make([]triageRow, 0)}
			for _, b := range triageBuckets {
				rep.Counts[b] = 0
			}
			perBucket := map[string][][]string{}
			for i, row := range t.Rows {
				bucket, reasons := classifyTriageRow(t, row, rules)
				rep.Counts[bucket]++
				perBucket[bucket] = append(perBucket[bucket], row)
				rep.Rows = append(rep.Rows, triageRow{
					Line: t.lineOf(i), Bucket: bucket, Reasons: reasons,
					Label: t.get(row, "result_label"), Score: t.get(row, "result_score"), Type: t.get(row, "result_type"),
				})
			}
			rep.Total = len(t.Rows)
			if outDir != "" {
				if err := os.MkdirAll(outDir, 0o750); err != nil {
					return err
				}
				// Write every bucket, header-only when empty, so files from an
				// earlier run never linger as if they were current.
				for _, bucket := range triageBuckets {
					rows := perBucket[bucket]
					f, err := os.Create(filepath.Join(outDir, bucket+".csv")) // #nosec G304 -- outDir is the user-chosen --out-dir; bucket names are fixed constants
					if err != nil {
						return err
					}
					werr := writeCSVTable(f, csvTable{Header: t.Header, Rows: rows})
					cerr := f.Close()
					if werr != nil {
						return werr
					}
					if cerr != nil {
						return cerr
					}
				}
				rep.OutDir = outDir
			}
			if summary {
				rep.Rows = make([]triageRow, 0)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%d rows in %s\n", rep.Total, args[0])
			for _, b := range triageBuckets {
				fmt.Fprintf(w, "  %-18s %d\n", b, rep.Counts[b])
			}
			for _, r := range rep.Rows {
				if r.Bucket != "ok" {
					fmt.Fprintf(w, "line %d  %-17s %s (%s)\n", r.Line, r.Bucket, r.Label, strings.Join(r.Reasons, "; "))
				}
			}
			if rep.OutDir != "" {
				fmt.Fprintf(w, "bucket files written to %s\n", rep.OutDir)
			}
			return nil
		},
	}
	cmd.Flags().Float64Var(&minScore, "min-score", 0.7, "Rows below this result_score go to the low bucket")
	cmd.Flags().Float64Var(&minGap, "min-gap", 0.1, "Rows whose result_score minus result_score_next is below this go to ambiguous")
	cmd.Flags().StringVar(&postcodeColumn, "postcode-column", "", "Input column holding the expected postal code (enables postcode_mismatch)")
	cmd.Flags().StringVar(&addressColumn, "address-column", "", "Input column holding the street address; enables the street_fallback check")
	cmd.Flags().StringVar(&outDir, "out-dir", "", "Write one CSV per bucket into this directory")
	cmd.Flags().BoolVar(&summary, "summary", false, "Print counts only, without per-row detail")
	return cmd
}
