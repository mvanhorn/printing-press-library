// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// cleanVerdicts are the output buckets of clean, in file order.
var cleanVerdicts = []string{"valid", "risky", "invalid", "disposable", "unknown"}

// cleanNotRun is the file of addresses a stopped run never checked.
const cleanNotRun = "not_run"

type cleanRow struct {
	Email      string   `json:"email"`
	Normalized string   `json:"normalized"`
	Verdict    string   `json:"verdict"`
	Score      *int     `json:"risk_score,omitempty"`
	DidYouMean string   `json:"did_you_mean,omitempty"`
	Reasons    []string `json:"reasons"`
	Reused     bool     `json:"reused"`
	Error      string   `json:"error,omitempty"`
	row        []string
}

type cleanView struct {
	Engine        string            `json:"engine"`
	Inputs        int               `json:"inputs"`
	Unique        int               `json:"unique"`
	Duplicates    int               `json:"duplicates"`
	Checked       int               `json:"checked"`
	Reused        int               `json:"reused"`
	NotRun        int               `json:"not_run"`
	Credits       int               `json:"credits"`
	Estimated     int               `json:"estimated_credits"`
	Counts        map[string]int    `json:"counts"`
	Files         map[string]string `json:"files,omitempty"`
	StoppedBy     string            `json:"stopped_by,omitempty"`
	Results       []cleanRow        `json:"results,omitempty"`
	FetchFailures []fetchFailure    `json:"fetch_failures,omitempty"`
}

// cleanBucket maps a check result to its output bucket.
func cleanBucket(r checkResult) string {
	switch {
	case r.Skipped != "":
		return "invalid"
	case !r.OK:
		return "unknown"
	}
	for _, v := range cleanVerdicts {
		if r.Verdict == v {
			return v
		}
	}
	return "unknown"
}

// writeCleanFiles writes one CSV per non-empty bucket into dir: the
// original columns (or "email" for plain lists) plus the Veille verdict.
// Bucket files left by an earlier run are removed first, so the directory
// always reflects this run; addresses a stopped run never checked go to
// not_run.csv.
func writeCleanFiles(dir string, header []string, rows []cleanRow) (map[string]string, error) {
	if err := os.MkdirAll(filepath.Clean(dir), 0o700); err != nil {
		return nil, usageErr(fmt.Errorf("creating --out-dir: %w", err))
	}
	for _, v := range append(append([]string{}, cleanVerdicts...), cleanNotRun) {
		if err := os.Remove(filepath.Join(dir, v+".csv")); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("clearing %s: %w", filepath.Join(dir, v+".csv"), err)
		}
	}
	if header == nil {
		header = []string{"email"}
	}
	cols := append(append([]string{}, header...), "veille_verdict", "veille_risk_score", "veille_did_you_mean", "veille_reasons")
	byVerdict := map[string][]cleanRow{}
	for _, r := range rows {
		byVerdict[r.Verdict] = append(byVerdict[r.Verdict], r)
	}
	files := map[string]string{}
	for _, v := range append(append([]string{}, cleanVerdicts...), cleanNotRun) {
		list := byVerdict[v]
		if len(list) == 0 {
			continue
		}
		p := filepath.Join(dir, v+".csv")
		f, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) // #nosec G304 -- dir is the user's own --out-dir and the base name comes from the fixed cleanVerdicts list
		if err != nil {
			return files, fmt.Errorf("writing %s: %w", p, err)
		}
		writeCSVRow(f, cols)
		for _, r := range list {
			base := r.row
			if base == nil {
				base = []string{r.Email}
			}
			cells := make([]string, max(len(header), len(base)))
			copy(cells, base)
			score := ""
			if r.Score != nil {
				score = fmt.Sprint(*r.Score)
			}
			reasons := strings.Join(r.Reasons, "; ")
			if r.Error != "" {
				reasons = "check failed: " + r.Error
			}
			writeCSVRow(f, append(cells, r.Verdict, score, r.DidYouMean, reasons))
		}
		if err := f.Close(); err != nil {
			return files, err
		}
		files[v] = p
	}
	return files, nil
}

func newNovelCleanCmd(flags *rootFlags) *cobra.Command {
	var flagColumn, flagOutDir, flagEngine string
	var flagEmails []string
	var fo fanOutFlags

	cmd := &cobra.Command{
		Use:   "clean [file...]",
		Short: "Split an email list into valid, risky, invalid, disposable and unknown files, de-duplicated by normalized email",
		Long: `Use this command to split an email list into verdict files
(valid/risky/invalid/disposable), de-duplicated by normalized email. Do NOT
use this command for phone, IP, domain, VAT or IBAN lists, or when you want
raw per-line JSONL verdicts; use 'batch' instead.

Emails come from files (a CSV/TSV read through --column, guessed from an
"email" header when omitted, or a plain list; "-" is stdin) and from
--email. Each address is checked once: duplicates (by lowercase address)
are dropped, addresses without a valid shape go straight to invalid without
a call, and an answer stored within --reuse-within is reused for free. The
default emailq engine probes the mailbox over SMTP (5 credits); --engine
email skips the probe (3 credits).

With --out-dir, valid.csv, risky.csv, invalid.csv, disposable.csv and
unknown.csv keep the original columns plus veille_verdict,
veille_risk_score, veille_did_you_mean (typo suggestion) and
veille_reasons. --max-credits refuses to start when the estimate is higher.`,
		Example: strings.Trim(`
  veille-pp-cli clean --email jane.doe@example.com --engine email --max-credits 3 --json
  veille-pp-cli clean leads.csv --column email --out-dir clean --max-credits 500
  cat emails.txt | veille-pp-cli clean - --out-dir clean`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":      "true",
			"pp:data-source":     "live",
			"pp:happy-args":      "--email=jane.doe@example.com;--engine=email;--max-credits=3",
			"pp:live-happy-path": "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "clean")
			}
			engine := strings.ToLower(strings.TrimSpace(flagEngine))
			if engine != "email" && engine != "emailq" {
				return usageErr(fmt.Errorf("--engine must be emailq (SMTP probe, 5 credits) or email (3 credits)"))
			}
			if err := fo.prepare(cmd, flags); err != nil {
				return err
			}
			values, header, err := readValues(cmd, args, flagEmails, flagColumn, engine)
			if err != nil {
				return err
			}
			if len(values) == 0 {
				return usageErr(fmt.Errorf("no emails to clean: pass a file, - for stdin, or --email"))
			}
			if err := checkInputCount(len(values)); err != nil {
				return err
			}
			if header != nil {
				for _, v := range values {
					if v.Row == nil {
						return usageErr(fmt.Errorf("a CSV file cannot be mixed with a plain list or --email (%s): put every address in the CSV", v.Source))
					}
				}
			}
			unique, dups := dedupeValues(engine, values)
			plan := planCost(cmd.Context(), engine, unique, nil, fo.reuse)
			view := cleanView{Engine: engine, Inputs: len(values), Unique: len(unique), Duplicates: dups,
				Estimated: plan.Credits, Counts: map[string]int{}}
			for _, v := range cleanVerdicts {
				view.Counts[v] = 0
			}
			if err := fo.checkEstimate(plan.Credits, fmt.Sprintf("cleaning these %d addresses (%d calls at %d; --engine email costs 3)", len(unique), plan.ToCall, checkKinds[engine].Credits)); err != nil {
				return err
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			jobs := make([]checkJob, len(unique))
			for i, v := range unique {
				jobs[i] = checkJob{Kind: engine, Value: v.Value}
			}
			run := runChecks(ctx, c, jobs, fo.Concurrency, fo.cap, fo.reuse, "clean")
			view.NotRun, view.StoppedBy = run.NotRun, run.StoppedBy
			rows := make([]cleanRow, 0, len(unique))
			for i, r := range run.Results {
				if !run.answered(i) {
					rows = append(rows, cleanRow{Email: unique[i].Value, Normalized: normalizeInput(engine, unique[i].Value),
						Verdict: cleanNotRun, Reasons: []string{"not checked: " + firstNonEmpty(run.StoppedBy, "run stopped")}, row: unique[i].Row})
					continue
				}
				row := cleanRow{Email: unique[i].Value, Normalized: r.Input, Verdict: cleanBucket(r), Score: r.Score,
					Reasons: r.Reasons, Reused: r.Reused, Error: r.Error, row: unique[i].Row}
				if row.Reasons == nil {
					row.Reasons = []string{}
				}
				if r.Skipped != "" {
					row.Reasons = []string{r.Skipped}
				}
				if m := r.object(); m != nil {
					row.DidYouMean = strings.TrimSpace(jsonString(m, "did_you_mean"))
				}
				if r.Error != "" {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Input: r.Input, Error: r.Error})
				} else if r.Skipped == "" {
					view.Checked++
				}
				if r.Reused {
					view.Reused++
				}
				view.Credits += r.Credits
				view.Counts[row.Verdict]++
				rows = append(rows, row)
			}
			if flagOutDir != "" {
				files, err := writeCleanFiles(flagOutDir, header, rows)
				if err != nil {
					return err
				}
				view.Files = files
			} else {
				view.Results = rows
			}
			tableRows := make([]map[string]any, 0, len(rows))
			if flagOutDir == "" {
				for _, r := range rows {
					score := any("")
					if r.Score != nil {
						score = *r.Score
					}
					tableRows = append(tableRows, map[string]any{"email": r.Email, "verdict": r.Verdict, "risk_score": score,
						"did_you_mean": r.DidYouMean, "reasons": strings.Join(r.Reasons, "; "), "reused": r.Reused})
				}
			} else if flags.csv || wantsHumanTable(cmd.OutOrStdout(), flags) {
				for _, v := range cleanVerdicts {
					tableRows = append(tableRows, map[string]any{"verdict": v, "count": view.Counts[v], "file": view.Files[v]})
				}
				if view.NotRun > 0 {
					tableRows = append(tableRows, map[string]any{"verdict": cleanNotRun, "count": view.NotRun, "file": view.Files[cleanNotRun]})
				}
			}
			if !flags.csv && flagOutDir != "" && !wantsHumanTable(cmd.OutOrStdout(), flags) {
				tableRows = nil
			}
			cols := []string{"email", "verdict", "risk_score", "did_you_mean", "reasons", "reused"}
			if flagOutDir != "" {
				cols = []string{"verdict", "count", "file"}
			}
			if err := emitResult(cmd, flags, view, tableRows, cols, "no emails were checked"); err != nil {
				return err
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.ErrOrStderr(), "%d unique of %d, %d duplicates dropped, %d reused, %d credits\n",
					view.Unique, view.Inputs, view.Duplicates, view.Reused, view.Credits)
			}
			if err := run.err(); err != nil {
				return err
			}
			if view.Checked == 0 && view.Reused == 0 && len(view.FetchFailures) > 0 {
				return allFailedErr(view.FetchFailures)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagColumn, "column", "", "CSV column holding the emails, by header name or 1-based number (default: an email-like header)")
	cmd.Flags().StringArrayVar(&flagEmails, "email", nil, "An email to clean (repeatable, or comma-separated)")
	cmd.Flags().StringVar(&flagOutDir, "out-dir", "", "Write one CSV per verdict that has rows (valid, risky, invalid, disposable, unknown; not_run after a stopped run) into this directory")
	cmd.Flags().StringVar(&flagEngine, "engine", "emailq", "emailq (SMTP mailbox probe, 5 credits) or email (no probe, 3 credits)")
	addFanOutFlags(cmd, &fo, "7d")
	return cmd
}
