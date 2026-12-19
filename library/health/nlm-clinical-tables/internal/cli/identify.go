// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

type identifyMatch struct {
	Table string `json:"table"`
	Title string `json:"title"`
	Code  string `json:"code"`
	Name  string `json:"name"`
}

type identifyRow struct {
	Input      string          `json:"input"`
	Candidates []string        `json:"candidates"`
	Matches    []identifyMatch `json:"matches"`
	Errors     []string        `json:"errors,omitempty"`
	Note       string          `json:"note,omitempty"`
}

func identifyErr(rows []identifyRow, failed int) error {
	total := len(rows)
	if failed == 0 {
		for _, r := range rows {
			if len(r.Matches) > 0 {
				return nil
			}
		}
		if total > 0 {
			return notFoundErr(fmt.Errorf("no input matched any code system"))
		}
		return nil
	}
	return apiErr(fmt.Errorf("lookups failed for %d of %d codes (see errors); results are incomplete", failed, total))
}

func newNovelIdentifyCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "identify <code> [more-codes...]",
		Short: "Tell which code system a bare code belongs to and what it means.",
		Long: "Detect likely code systems from a code's shape (ICD-10-CM, ICD-11, ICD-9-CM, LOINC, HPO, rsID, NPI, HCPCS, HGNC) " +
			"and confirm each candidate with an exact lookup. Use this command when you have a code but don't know its code system. " +
			"Do NOT use it when the table is known; use 'resolve'. Do NOT use it for free text; use 'find'. " +
			"Exits 3 when no input matched any code system, 5 when a lookup failed.",
		Example: strings.Trim(`
  nlm-clinical-tables-pp-cli identify 2345-7 HP:0001250 E11.9 --agent
  nlm-clinical-tables-pp-cli identify rs7412`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "codes=E11.9"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "identify")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one <code> is required"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			rows := make([]identifyRow, 0, len(args))
			failed := 0
			for _, code := range args {
				ctx, cancel := boundCtx(cmd.Context(), flags)
				row := identifyRow{Input: code, Candidates: nlm.CandidateTables(code), Matches: make([]identifyMatch, 0)}
				if row.Candidates == nil {
					row.Candidates = make([]string, 0)
				}
				for _, name := range row.Candidates {
					t, _ := nlm.Lookup(name)
					item, _, err := nlmExact(ctx, c, t, code)
					if err != nil {
						row.Errors = append(row.Errors, t.Command+": "+err.Error())
						continue
					}
					if item != nil {
						row.Matches = append(row.Matches, identifyMatch{Table: t.Command, Title: t.Title, Code: item.DisplayCode(), Name: item.Name(t)})
					}
				}
				cancel()
				if len(row.Errors) > 0 {
					failed++
				}
				switch {
				case len(row.Errors) > 0 && len(row.Matches) == 0:
					row.Note = "lookups failed; see errors"
				case len(row.Candidates) == 0:
					row.Note = "code shape not recognized; try 'find' for free text or 'resolve <table>' if you know the code system"
				case len(row.Matches) == 0:
					row.Note = "no exact match in " + strings.Join(row.Candidates, ", ")
				}
				rows = append(rows, row)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "note", "errors"); err != nil {
					return err
				}
				return identifyErr(rows, failed)
			}
			for _, r := range rows {
				if len(r.Matches) == 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "%-14s no match (%s)\n", r.Input, r.Note)
					continue
				}
				for _, m := range r.Matches {
					fmt.Fprintf(cmd.OutOrStdout(), "%-14s %-10s %s\n", r.Input, m.Table, m.Name)
				}
			}
			return identifyErr(rows, failed)
		},
	}
	return cmd
}
