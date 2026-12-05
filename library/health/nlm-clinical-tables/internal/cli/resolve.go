// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

type resolveRow struct {
	Input     string   `json:"input"`
	Found     bool     `json:"found"`
	Table     string   `json:"table,omitempty"`
	Code      string   `json:"code,omitempty"`
	Name      string   `json:"name,omitempty"`
	MatchedAs string   `json:"matched_as,omitempty"`
	Item      nlm.Item `json:"item,omitempty"`
	Error     string   `json:"error,omitempty"`
}

type resolveView struct {
	Table   string       `json:"table"`
	Total   int          `json:"total"`
	Found   int          `json:"found"`
	Unknown int          `json:"unknown"`
	Errors  int          `json:"errors"`
	Results []resolveRow `json:"results"`
}

func newNovelResolveCmd(flags *rootFlags) *cobra.Command {
	var file, column string
	var fromStdin, failOnUnknown bool
	cmd := &cobra.Command{
		Use:   "resolve <table> [codes...]",
		Short: "Name and validate one or many codes from args, stdin, or a CSV column, flagging unknown codes.",
		Long: "Resolve known codes in one code system to their names by exact match, trying dotted and undotted forms " +
			"(E119 matches E11.9). Use this command when you know the code system and have one or many codes to name or validate. " +
			"Do NOT use it for free-text phrases; use 'find'. Do NOT use it when the code system is unknown; use 'identify'. " +
			"The table 'npi' checks individual providers and then organizations.",
		Example: strings.Trim(`
  nlm-clinical-tables-pp-cli resolve icd10cm E11.9 I10 E119 --agent
  nlm-clinical-tables-pp-cli resolve icd10cm --file claims.csv --column dx --fail-on-unknown
  cat codes.txt | nlm-clinical-tables-pp-cli resolve loinc --stdin`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "table=icd10cm;codes=E11.9"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "resolve")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<table> is required (for example icd10cm, loinc, hpo, npi)"))
			}
			tableArg := args[0]
			t, err := lookupTableArg(tableArg)
			if err != nil {
				return err
			}
			tryOrg := strings.EqualFold(strings.TrimSpace(tableArg), "npi")
			codes := append([]string{}, args[1:]...)
			if column != "" && file == "" {
				return usageErr(fmt.Errorf("--column requires --file"))
			}
			if file != "" {
				fileCodes, err := readCodesFile(file, column)
				if err != nil {
					return err
				}
				codes = append(codes, fileCodes...)
			}
			if fromStdin {
				stdinCodes, err := readCodeLines(cmd.InOrStdin())
				if err != nil {
					return err
				}
				codes = append(codes, stdinCodes...)
			}
			if len(codes) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("no codes given; pass codes as arguments, --file, or --stdin"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := resolveView{Table: t.Command, Results: make([]resolveRow, 0, len(codes))}
			seen := map[string]resolveRow{}
			for _, code := range codes {
				if prev, ok := seen[code]; ok {
					view.Results = append(view.Results, prev)
					continue
				}
				row := resolveRow{Input: code}
				candidates := []nlm.Table{t}
				if tryOrg {
					org, _ := nlm.Lookup("npi-org")
					candidates = append(candidates, org)
				}
				// Bound each code separately so a long batch does not run
				// out of a single --timeout budget partway through.
				ctx, cancel := boundCtx(cmd.Context(), flags)
				for _, ct := range candidates {
					item, matched, err := nlmExact(ctx, c, ct, code)
					if err != nil {
						row.Error = err.Error()
						break
					}
					if item != nil {
						row.Found, row.Table, row.Code, row.Name, row.MatchedAs, row.Item = true, ct.Command, item.DisplayCode(), item.Name(ct), matched, item
						if row.Code == "" {
							row.Code = matched
						}
						break
					}
				}
				cancel()
				seen[code] = row
				view.Results = append(view.Results, row)
			}
			view.Total = len(view.Results)
			for _, r := range view.Results {
				switch {
				case r.Found:
					view.Found++
				case r.Error != "":
					view.Errors++
				default:
					view.Unknown++
				}
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				for _, r := range view.Results {
					status := "ok"
					if !r.Found {
						status = "UNKNOWN"
						if r.Error != "" {
							status = "ERROR " + r.Error
						}
					}
					fmt.Fprintf(cmd.OutOrStdout(), "%-14s %-8s %s\n", r.Input, status, r.Name)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "\n%d codes: %d found, %d unknown, %d errors\n", view.Total, view.Found, view.Unknown, view.Errors)
			} else if err := printJSONFiltered(cmd.OutOrStdout(), view, flags); err != nil {
				return err
			}
			if view.Errors > 0 {
				return apiErr(fmt.Errorf("%d of %d lookups failed (see the error field); results are incomplete", view.Errors, view.Total))
			}
			if failOnUnknown && view.Unknown > 0 {
				return notFoundErr(fmt.Errorf("%d of %d codes not found in %s", view.Unknown, view.Total, t.Command))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Read codes from a file (one per line, or a CSV with --column)")
	cmd.Flags().StringVar(&column, "column", "", "CSV column header holding the codes (requires --file)")
	cmd.Flags().BoolVar(&fromStdin, "stdin", false, "Read codes from stdin, one per line")
	cmd.Flags().BoolVar(&failOnUnknown, "fail-on-unknown", false, "Exit with code 3 when any code is not found")
	return cmd
}

func readCodeLines(r io.Reader) ([]string, error) {
	var out []string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if s := strings.TrimSpace(sc.Text()); s != "" {
			out = append(out, s)
		}
	}
	return out, sc.Err()
}

func readCodesFile(path, column string) ([]string, error) {
	fh, err := os.Open(filepath.Clean(path)) // user-supplied --file path; reading it is the feature
	if err != nil {
		return nil, usageErr(fmt.Errorf("opening --file: %w", err))
	}
	defer fh.Close()
	if column == "" {
		return readCodeLines(fh)
	}
	rd := csv.NewReader(fh)
	rd.FieldsPerRecord = -1
	header, err := rd.Read()
	if err != nil {
		return nil, usageErr(fmt.Errorf("reading CSV header from %s: %w", path, err))
	}
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff") // Excel UTF-8 BOM
	}
	idx := -1
	for i, h := range header {
		if strings.EqualFold(strings.TrimSpace(h), column) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, usageErr(fmt.Errorf("column %q not found in %s (columns: %s)", column, path, strings.Join(header, ", ")))
	}
	var out []string
	for {
		rec, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading %s: %w", path, err))
		}
		if idx < len(rec) {
			if s := strings.TrimSpace(rec[idx]); s != "" {
				out = append(out, s)
			}
		}
	}
	return out, nil
}
