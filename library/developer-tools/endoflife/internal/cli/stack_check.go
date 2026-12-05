// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: batch EOL risk check for product@version pairs.
// pp:data-source live

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

type stackCheckRow struct {
	Input        string `json:"input"`
	Product      string `json:"product"`
	Cycle        string `json:"cycle"`
	Version      string `json:"version"`
	Status       string `json:"status"`
	EoasFrom     string `json:"eoas_from,omitempty"`
	EolFrom      string `json:"eol_from,omitempty"`
	EoesFrom     string `json:"eoes_from,omitempty"`
	DaysToEOL    *int   `json:"days_to_eol"`
	IsLts        bool   `json:"is_lts"`
	Latest       string `json:"latest,omitempty"`
	BehindLatest bool   `json:"behind_latest"`
	// LatestMismatch is set when the given version differs from the feed's
	// latest patch but the two cannot be ordered (non-numeric segments).
	LatestMismatch bool   `json:"latest_mismatch,omitempty"`
	Note           string `json:"note,omitempty"`
}

type stackCheckReport struct {
	CheckedAt  string          `json:"checked_at"`
	WarnDays   int             `json:"warn_days"`
	FailOn     string          `json:"fail_on"`
	DataAsOf   string          `json:"data_as_of"`
	Results    []stackCheckRow `json:"results"`
	Summary    map[string]int  `json:"summary"`
	ExitReason string          `json:"exit_reason,omitempty"`
}

var stackCheckKeep = []string{"input", "product", "cycle", "version", "status", "eol_from", "days_to_eol", "latest", "behind_latest", "latest_mismatch", "note"}

func newNovelStackCheckCmd(flags *rootFlags) *cobra.Command {
	var warnDays int
	var file string
	var failOn string

	cmd := &cobra.Command{
		Use:   "check [product@version...]",
		Short: "Check a whole list of product@version pairs for end-of-life risk in one call, with CI-friendly exit codes.",
		Long: `Use this command to check versions you already run. Do NOT use it to choose a target version; use 'upgrade-path' instead.

Each pair is product@version (python@3.9, nodejs@18.19.0, postgresql@13). Full
versions resolve to their release cycle, and the latest patch of that cycle is
reported so you can see patch lag. --file reads one pair per line and also
accepts .tool-versions lines ("nodejs 20.11.0").

Status values: ok, warn (EOL within --warn-days), extended (past upstream EOL;
only vendor or paid extended support remains), eol, unknown-product,
unknown-cycle.

Exit codes: 0 when nothing meets --fail-on, 1 when at least one pair meets it
(eol by default, which counts eol and extended because both are past upstream
end-of-life; warn also fails on warn), 3 when every pair was unknown, 2 on
usage errors.`,
		Example: strings.Trim(`
  endoflife-pp-cli stack check python@3.12 nodejs@22 postgresql@16 --warn-days 90
  endoflife-pp-cli stack check --file .tool-versions --fail-on warn --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:data-source":      "live",
			"pp:typed-exit-codes": "0,1,2,3",
			"pp:happy-args":       "<pair>=python@3.12;<pair>=nodejs@22;<pair>=postgresql@16",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "stack check")
			}
			switch failOn {
			case "eol", "warn", "none":
			default:
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--fail-on must be one of eol, warn, none (got %q)", failOn))
			}
			if warnDays < 0 {
				return usageErr(fmt.Errorf("--warn-days must be zero or positive"))
			}
			pairs := append([]string{}, args...)
			if file != "" {
				var f *os.File
				if file == "-" {
					f = os.Stdin
				} else {
					// #nosec G304 -- --file is a path the user chose; reading it is the command's purpose.
					opened, err := os.Open(filepath.Clean(file))
					if err != nil {
						return usageErr(fmt.Errorf("reading --file: %w", err))
					}
					defer opened.Close()
					f = opened
				}
				lines, err := readPairLines(f)
				if err != nil {
					return usageErr(fmt.Errorf("reading --file: %w", err))
				}
				pairs = append(pairs, lines...)
			}
			if len(pairs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("give at least one product@version pair or --file"))
			}

			snap, err := loadEOLSnapshot(cmd, flags)
			if err != nil {
				return err
			}
			today := eolToday()
			report := stackCheckReport{
				CheckedAt: today.Format(eolDateLayout),
				WarnDays:  warnDays,
				FailOn:    failOn,
				DataAsOf:  snap.GeneratedAt,
				Summary:   map[string]int{},
			}
			for _, pair := range pairs {
				name, version := splitProductVersion(pair)
				row := stackCheckRow{Input: pair, Product: name, Version: version}
				p := snap.product(name)
				switch {
				case p == nil:
					row.Status = "unknown-product"
					row.Note = "no endoflife.date product with this name or alias; list slugs with 'products products'"
				case version == "":
					row.Product = p.Name
					row.Status = "unknown-cycle"
					row.Note = "no version given; use product@version"
				default:
					row.Product = p.Name
					r := p.matchCycle(version)
					if r == nil {
						row.Status = "unknown-cycle"
						row.Note = fmt.Sprintf("no %s release cycle matches %q", p.Name, version)
						break
					}
					row.Cycle = r.Name
					row.Status, row.DaysToEOL = eolStatus(r, today, warnDays)
					row.EoasFrom = strPtrValue(r.EoasFrom)
					row.EolFrom = strPtrValue(r.EolFrom)
					row.EoesFrom = strPtrValue(r.EoesFrom)
					row.IsLts = r.IsLts
					row.Latest = latestName(r)
					trimmed := strings.TrimPrefix(version, "v")
					if row.Latest != "" && trimmed != r.Name && !strings.EqualFold(trimmed, row.Latest) {
						if cmp, ok := compareVersions(trimmed, row.Latest); ok {
							// Only an older install is behind; a newer patch than
							// the feed knows about (feed lag) is not.
							row.BehindLatest = cmp < 0
						} else {
							row.LatestMismatch = true
						}
					}
				}
				report.Summary[row.Status]++
				report.Results = append(report.Results, row)
			}

			headers := []string{"INPUT", "PRODUCT", "CYCLE", "STATUS", "EOL", "DAYS", "LATEST"}
			var rows [][]string
			for _, r := range report.Results {
				latest := dashIfEmpty(r.Latest)
				if r.BehindLatest {
					latest += " (behind)"
				} else if r.LatestMismatch {
					latest += " (differs)"
				}
				rows = append(rows, []string{r.Input, r.Product, dashIfEmpty(r.Cycle), r.Status, dashIfEmpty(r.EolFrom), intPtrString(r.DaysToEOL), latest})
			}

			// extended means upstream support has ended and only vendor or
			// paid support remains, so the default eol gate counts it too.
			risky := report.Summary["eol"] + report.Summary["extended"]
			if failOn == "warn" {
				risky += report.Summary["warn"]
			}
			unknown := report.Summary["unknown-product"] + report.Summary["unknown-cycle"]
			var exitErr error
			switch {
			case failOn != "none" && risky > 0:
				report.ExitReason = fmt.Sprintf("%d of %d pairs meet --fail-on %s", risky, len(report.Results), failOn)
				exitErr = &cliError{code: 1, err: &thresholdMet{reason: report.ExitReason}}
			case unknown == len(report.Results):
				report.ExitReason = "no pair matched an endoflife.date product and cycle"
				exitErr = notFoundErr(fmt.Errorf("%s", report.ExitReason))
			}
			if err := printEOLRows(cmd, flags, report, headers, rows, stackCheckKeep); err != nil {
				return err
			}
			return exitErr
		},
	}
	cmd.Flags().IntVar(&warnDays, "warn-days", 90, "Flag pairs whose end-of-life date is within this many days as warn")
	cmd.Flags().StringVar(&file, "file", "", "Read product@version pairs from a file, one per line (- for stdin); .tool-versions lines work")
	cmd.Flags().StringVar(&failOn, "fail-on", "eol", "Exit 1 when any pair is at this level: eol (eol or extended), warn (warn, extended or eol), or none")
	return cmd
}
