// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newBatchCmd(flags))
	})
}

// fetchFailure names one input that failed in a fan-out command.
type fetchFailure struct {
	Input string `json:"input"`
	Error string `json:"error"`
}

type batchView struct {
	Kind          string         `json:"kind"`
	Inputs        int            `json:"inputs"`
	Unique        int            `json:"unique"`
	Checked       int            `json:"checked"`
	Reused        int            `json:"reused"`
	Resumed       int            `json:"resumed"`
	Skipped       int            `json:"skipped"`
	Failed        int            `json:"failed"`
	NotRun        int            `json:"not_run"`
	Credits       int            `json:"credits"`
	Estimated     int            `json:"estimated_credits"`
	Verdicts      map[string]int `json:"verdicts"`
	Out           string         `json:"out,omitempty"`
	OutError      string         `json:"out_error,omitempty"`
	Unsaved       int            `json:"unsaved,omitempty"`
	StoppedBy     string         `json:"stopped_by,omitempty"`
	Results       []checkResult  `json:"results,omitempty"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
}

// batchWriteLine appends one --out record; tests replace it to simulate a
// failed write.
var batchWriteLine = writeJSONLine

// batchRecord is one --out line: the answer plus the options that changed
// it (optionsKey), so a resume only skips answers made with the same options.
type batchRecord struct {
	checkResult
	Options string `json:"options,omitempty"`
}

// readDoneJSONL returns the inputs already answered in a previous --out
// file of the same kind and options (lines with ok=true). Lines written
// before options were recorded count as answered without options.
func readDoneJSONL(path, kind, options string) map[string]bool {
	done := map[string]bool{}
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return done
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
	for sc.Scan() {
		var r struct {
			Kind    string `json:"kind"`
			Input   string `json:"input"`
			OK      bool   `json:"ok"`
			Options string `json:"options"`
		}
		if json.Unmarshal(sc.Bytes(), &r) == nil && r.OK && r.Kind == kind && r.Options == options {
			done[r.Input] = true
		}
	}
	return done
}

func newBatchCmd(flags *rootFlags) *cobra.Command {
	var flagColumn, flagOut string
	var flagFiles []string
	var flagNoData, flagCertTransparency bool
	var fo fanOutFlags

	cmd := &cobra.Command{
		Use:   "batch [kind] [value...]",
		Short: "Check many emails, phones, IPs, domains, VAT numbers or IBANs with bounded concurrency, resume and a credit cap",
		Long: `Run one check kind (email, emailq, phone, ip, domain, vat, iban) once per
value, --concurrency at a time. Values come from the arguments (an argument
naming an existing file is read as a file), from --file (a plain list, or a
CSV/TSV file read through --column; repeatable) or from stdin with "-". Values are normalized and de-duplicated first; values that
cannot be valid (no @ in an email, a VAT number without a country prefix, a
phone number without its +country code) are reported as skipped without a
call. An answer stored locally within --reuse-within is reused for free.

The cost is estimated first; --max-credits refuses to start above the cap
and stops the run if spend reaches it. With --out results.jsonl every answer
is appended as one JSON line with the options that changed it, and a rerun
with the same --out and options skips values already answered (resume). If
writing --out fails, the unsaved answers stay in the report and the command
exits with the write error. A bad key, exhausted quota, rate limit, missing
plan feature or empty balance stops the batch.`,
		Example: strings.Trim(`
  veille-pp-cli batch vat IE6388047V LU26375245 --json --max-credits 2
  veille-pp-cli batch emailq --file leads.csv --column email --out leads.jsonl --max-credits 500
  cat ips.txt | veille-pp-cli batch ip - --concurrency 8 --no-data --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":   "true",
			"pp:data-source":  "live",
			"pp:happy-args":   "kind=vat;value=IE6388047V;--max-credits=2",
			"mcp:read-flags":  "file",
			"mcp:write-flags": "out",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "batch")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("batch needs a kind (%s) and values", strings.Join(kindNames, ", ")))
			}
			kind, err := lookupKind(args[0])
			if err != nil {
				return err
			}
			if err := fo.prepare(cmd, flags); err != nil {
				return err
			}
			files := append([]string{}, flagFiles...)
			inline := make([]string, 0)
			for _, a := range args[1:] {
				if a == "-" {
					files = append(files, "-")
				} else if st, err := os.Stat(a); err == nil && st.Mode().IsRegular() && inputProblem(kind.Name, normalizeInput(kind.Name, a)) != "" {
					// "batch ip ips.csv": a file passed where a value goes.
					files = append(files, a)
				} else {
					inline = append(inline, a)
				}
			}
			values, _, err := readValues(cmd, files, inline, flagColumn, kind.Name)
			if err != nil {
				return err
			}
			if len(values) == 0 {
				return usageErr(fmt.Errorf("no values to check: pass them as arguments, --file or - for stdin"))
			}
			if err := checkInputCount(len(values)); err != nil {
				return err
			}
			extra := map[string]string{}
			if flagCertTransparency && kind.Name == "domain" {
				extra["certificate_transparency"] = "true"
			}
			unique, _ := dedupeValues(kind.Name, values)
			view := batchView{Kind: kind.Name, Inputs: len(values), Unique: len(unique), Verdicts: map[string]int{}, Out: flagOut, Results: make([]checkResult, 0)}
			options := optionsKey(kind.Name, extra)
			done := map[string]bool{}
			if flagOut != "" {
				done = readDoneJSONL(flagOut, kind.Name, options)
			}
			todo := make([]checkJob, 0, len(unique))
			for _, v := range unique {
				if done[normalizeInput(kind.Name, v.Value)] {
					view.Resumed++
					continue
				}
				todo = append(todo, checkJob{Kind: kind.Name, Value: v.Value, Extra: extra})
			}
			plan := planCost(cmd.Context(), kind.Name, jobValues(todo), extra, fo.reuse)
			view.Estimated = plan.Credits
			if err := fo.checkEstimate(plan.Credits, fmt.Sprintf("this batch (%d calls at %d)", plan.ToCall, kind.Credits)); err != nil {
				return err
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			var outFile *os.File
			if flagOut != "" {
				f, err := openAppendJSONL(flagOut)
				if err != nil {
					return err
				}
				defer f.Close()
				outFile = f
			}
			run := runChecks(ctx, c, todo, fo.Concurrency, fo.cap, fo.reuse, "batch")
			view.NotRun, view.StoppedBy = run.NotRun, run.StoppedBy
			var outErr error
			for i, r := range run.Results {
				if !run.answered(i) {
					continue
				}
				if flagNoData {
					r.Data = nil
				}
				view.Credits += r.Credits
				switch {
				case r.Skipped != "":
					view.Skipped++
				case r.Error != "":
					view.Failed++
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Input: r.Input, Error: r.Error})
				default:
					view.Checked++
					if r.Reused {
						view.Reused++
					}
					view.Verdicts[r.Verdict]++
				}
				// Once a write to --out fails, every later answer stays in the
				// report too, so a paid answer is never in neither output.
				if outFile != nil && r.OK && outErr == nil {
					err := batchWriteLine(outFile, batchRecord{checkResult: r, Options: options})
					if err == nil {
						continue
					}
					outErr = err
					view.OutError = err.Error()
				}
				if outFile != nil && r.OK {
					view.Unsaved++
				}
				view.Results = append(view.Results, r)
			}
			var rows []map[string]any
			if outFile == nil || wantsHumanTable(cmd.OutOrStdout(), flags) || flags.csv {
				rows = make([]map[string]any, 0, len(view.Results))
				for _, r := range view.Results {
					rows = append(rows, checkRow(r))
				}
			}
			if err := emitResult(cmd, flags, view, rows, checkRowColumns, "no values were checked"); err != nil {
				return err
			}
			if err := run.err(); err != nil {
				return err
			}
			if outErr != nil {
				return fmt.Errorf("writing --out %s: %w (%d paid answer(s) are only in this report; a rerun with the same --out checks them again)", flagOut, outErr, view.Unsaved)
			}
			if view.Failed > 0 && view.Checked == 0 {
				return allFailedErr(view.FetchFailures)
			}
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&flagFiles, "file", nil, "Read values from this file: one per line, or a CSV/TSV read through --column (repeatable; - for stdin)")
	cmd.Flags().StringVar(&flagColumn, "column", "", "CSV column holding the values, by header name or 1-based number (default: guessed from the kind)")
	addFanOutFlags(cmd, &fo, "7d")
	cmd.Flags().StringVar(&flagOut, "out", "", "Append each answer as a JSON line to this file; a rerun with the same options skips values already in it")
	cmd.Flags().BoolVar(&flagNoData, "no-data", false, "Leave the full API answer out of each result (verdict, score and reasons only)")
	cmd.Flags().BoolVar(&flagCertTransparency, "certificate-transparency", false, "domain only: include certificate transparency data")
	return cmd
}

// jobValues turns jobs back into input values for cost planning.
func jobValues(jobs []checkJob) []inputValue {
	out := make([]inputValue, len(jobs))
	for i, j := range jobs {
		out[i] = inputValue{Value: j.Value}
	}
	return out
}

// openAppendJSONL opens --out for appending, first ending a partial last
// line (from an interrupted run) so the next record starts on its own line.
func openAppendJSONL(path string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return nil, usageErr(fmt.Errorf("opening --out: %w", err))
	}
	if st, err := f.Stat(); err == nil && st.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, st.Size()-1); err == nil && last[0] != '\n' {
			_, _ = f.Write([]byte("\n"))
		}
	}
	return f, nil
}

// checkRowColumns is the table and CSV column order of a checkResult row.
var checkRowColumns = []string{"kind", "input", "verdict", "score", "valid", "reasons", "reused", "credits", "skipped", "error"}

// checkRow flattens a checkResult for tables and CSV.
func checkRow(r checkResult) map[string]any {
	row := map[string]any{"kind": r.Kind, "input": r.Input, "verdict": r.Verdict, "score": "", "valid": "",
		"reasons": strings.Join(r.Reasons, "; "), "reused": r.Reused, "credits": r.Credits, "skipped": r.Skipped, "error": r.Error}
	if r.Score != nil {
		row["score"] = *r.Score
	}
	if r.Valid != nil {
		row["valid"] = *r.Valid
	}
	return row
}
