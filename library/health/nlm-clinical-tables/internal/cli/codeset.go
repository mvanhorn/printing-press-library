// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

type codesetEntry struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type codesetView struct {
	Table        string         `json:"table"`
	Prefix       string         `json:"prefix,omitempty"`
	Terms        string         `json:"terms,omitempty"`
	Count        int            `json:"count"`
	ServerTotal  int            `json:"server_total"`
	ScannedPages int            `json:"scanned_pages"`
	MaxScanPages int            `json:"max_scan_pages"`
	Truncated    bool           `json:"truncated"`
	Note         string         `json:"note,omitempty"`
	Codes        []codesetEntry `json:"codes"`
}

func newNovelCodesetCmd(flags *rootFlags) *cobra.Command {
	var prefix, terms string
	var maxScanPages, pageSize int
	cmd := &cobra.Command{
		Use:   "codeset <table>",
		Short: "Pull a complete, deduplicated list of codes under a prefix or matching terms, with a warning when results are truncated.",
		Long: "Page through the service's 7,500-result window to build a deduplicated code list, filtered by code prefix " +
			"(--prefix) or by search terms (--terms), and say plainly when the service caps cut results off. " +
			"Use this command to pull a complete list of codes under a prefix or matching a term set. " +
			"Do NOT use it to name a known list of codes; use 'resolve'.",
		Example: strings.Trim(`
  nlm-clinical-tables-pp-cli codeset icd10cm --prefix E11 --agent
  nlm-clinical-tables-pp-cli codeset hpo --terms seizure --csv`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "table=icd10cm;--prefix=E11"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "codeset")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<table> is required"))
			}
			t, err := lookupTableArg(args[0])
			if err != nil {
				return err
			}
			prefix, terms = strings.TrimSpace(prefix), strings.TrimSpace(terms)
			if (prefix == "") == (terms == "") {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one of --prefix or --terms"))
			}
			if pageSize < 1 || pageSize > 500 {
				return usageErr(fmt.Errorf("--page-size must be between 1 and 500"))
			}
			if maxScanPages < 1 {
				return usageErr(fmt.Errorf("--max-scan-pages must be at least 1"))
			}
			if cliutil.IsDogfoodEnv() && maxScanPages > 1 {
				maxScanPages = 1
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			params := map[string]string{"count": itoa(pageSize)}
			field := nlm.ExactField(t)
			if prefix != "" {
				params["terms"] = prefix
				params["sf"] = field
			} else {
				params["terms"] = terms
			}
			view := codesetView{Table: t.Command, Prefix: prefix, Terms: terms, MaxScanPages: maxScanPages, Codes: make([]codesetEntry, 0)}
			seen := map[string]bool{}
			exhausted := false
			windowHit := false
			for page := 0; page < maxScanPages; page++ {
				offset := page * pageSize
				if offset >= nlm.WindowCap {
					windowHit = true
					break
				}
				count := pageSize
				if offset+count > nlm.WindowCap {
					count = nlm.WindowCap - offset
				}
				params["offset"] = itoa(offset)
				params["count"] = itoa(count)
				res, err := nlmSearch(ctx, c, t, params)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), fmt.Errorf("fetching %s page %d: %w", t.Command, page+1, err), flags)
				}
				view.ScannedPages++
				view.ServerTotal = res.Total
				for _, it := range res.Items {
					code := it.Code()
					if prefix != "" {
						display, _ := it[nlm.FieldKey(field)].(string)
						if !strings.HasPrefix(strings.ToUpper(code), strings.ToUpper(prefix)) && !strings.HasPrefix(strings.ToUpper(display), strings.ToUpper(prefix)) {
							continue
						}
					}
					if seen[code] {
						continue
					}
					seen[code] = true
					view.Codes = append(view.Codes, codesetEntry{Code: it.DisplayCode(), Name: it.Name(t)})
				}
				if offset+len(res.Items) >= res.Total || len(res.Items) < count {
					exhausted = true
					break
				}
				if offset+count >= nlm.WindowCap {
					windowHit = true
					break
				}
			}
			view.Count = len(view.Codes)
			switch {
			case !exhausted && windowHit:
				view.Truncated = true
				view.Note = fmt.Sprintf("the service pages at most %d results and this query matches %d; narrow the prefix or terms for a complete list", nlm.WindowCap, view.ServerTotal)
			case !exhausted:
				view.Truncated = true
				view.Note = fmt.Sprintf("stopped after %d pages (%d of %d results scanned); raise --max-scan-pages or narrow the query (the service pages at most %d results)", view.ScannedPages, view.ScannedPages*pageSize, view.ServerTotal, nlm.WindowCap)
			}
			if view.Truncated {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: code set may be incomplete: %s\n", view.Note)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if flags.csv {
					return printJSONFiltered(cmd.OutOrStdout(), view.Codes, flags)
				}
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			for _, e := range view.Codes {
				fmt.Fprintf(cmd.OutOrStdout(), "%-14s %s\n", e.Code, e.Name)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "\n%d codes (server total %d)\n", view.Count, view.ServerTotal)
			return nil
		},
	}
	cmd.Flags().StringVar(&prefix, "prefix", "", "Code prefix to collect, e.g. E11")
	cmd.Flags().StringVar(&terms, "terms", "", "Search terms to collect codes for, e.g. seizure")
	cmd.Flags().IntVar(&maxScanPages, "max-scan-pages", 15, "Maximum pages to fetch (pages x page size is capped at 7500)")
	cmd.Flags().IntVar(&pageSize, "page-size", 500, "Results per page (1-500)")
	return cmd
}
