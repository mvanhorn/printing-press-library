// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

type findTableHits struct {
	Table       string     `json:"table"`
	Title       string     `json:"title"`
	Total       int        `json:"total"`
	TotalCapped bool       `json:"total_capped,omitempty"`
	Items       []nlm.Item `json:"items"`
}

type findFailure struct {
	Table string `json:"table"`
	Error string `json:"error"`
}

type findView struct {
	Terms         string          `json:"terms"`
	Tables        []findTableHits `json:"tables"`
	FetchFailures []findFailure   `json:"fetch_failures"`
}

var defaultFindTables = []string{"icd10cm", "icd11", "conditions", "hpo", "loinc", "rxterms"}

func newNovelFindCmd(flags *rootFlags) *cobra.Command {
	var tablesFlag string
	var max int
	cmd := &cobra.Command{
		Use:   "find <query>",
		Short: "Search one phrase across ICD-10-CM, ICD-11, conditions, HPO, LOINC, and RxTerms at once, with hits grouped by table.",
		Long: "Search free text across several code systems at once. Do NOT use it when you already have a code; " +
			"use 'resolve' (known table) or 'identify' (unknown table) instead. Within each table, hits whose name contains the " +
			"whole query phrase are listed first; the rest keep the service's own ranking, which can put loosely related items " +
			"first. Raise --max or narrow --tables when the top hits look off.",
		Example: strings.Trim(`
  nlm-clinical-tables-pp-cli find "type 2 diabetes" --agent
  nlm-clinical-tables-pp-cli find asthma --tables icd10cm,hpo,conditions --max 3`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "query=asthma"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "find")
			}
			terms := strings.TrimSpace(strings.Join(args, " "))
			if terms == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<terms> is required"))
			}
			if max < 1 || max > 500 {
				return usageErr(fmt.Errorf("--max must be between 1 and 500"))
			}
			names := defaultFindTables
			if strings.TrimSpace(tablesFlag) != "" {
				names = strings.Split(tablesFlag, ",")
			}
			var tables []nlm.Table
			seenTables := map[string]bool{}
			for _, n := range names {
				if strings.TrimSpace(n) == "" {
					continue
				}
				t, err := lookupTableArg(strings.TrimSpace(n))
				if err != nil {
					return err
				}
				if seenTables[t.Command] {
					continue
				}
				seenTables[t.Command] = true
				tables = append(tables, t)
			}
			if len(tables) == 0 {
				return usageErr(fmt.Errorf("--tables named no tables"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			hits := make([]findTableHits, len(tables))
			errs := make([]error, len(tables))
			var wg sync.WaitGroup
			for i, t := range tables {
				wg.Add(1)
				go func(i int, t nlm.Table) {
					defer wg.Done()
					res, err := nlmSearch(ctx, c, t, map[string]string{"terms": terms, "maxList": itoa(max)})
					if err != nil {
						errs[i] = err
						return
					}
					hits[i] = findTableHits{Table: t.Command, Title: t.Title, Total: res.Total, TotalCapped: res.TotalCapped, Items: phraseFirst(res.Items, t, terms)}
				}(i, t)
			}
			wg.Wait()
			view := findView{Terms: terms, Tables: make([]findTableHits, 0, len(tables)), FetchFailures: make([]findFailure, 0)}
			for i, t := range tables {
				if errs[i] != nil {
					view.FetchFailures = append(view.FetchFailures, findFailure{Table: t.Command, Error: errs[i].Error()})
					continue
				}
				view.Tables = append(view.Tables, hits[i])
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d table searches failed; see fetch_failures\n", len(view.FetchFailures), len(tables))
				if len(view.Tables) == 0 {
					return apiErr(fmt.Errorf("all %d table searches failed: %s", len(tables), view.FetchFailures[0].Error))
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			for _, h := range view.Tables {
				t, _ := nlm.Lookup(h.Table)
				fmt.Fprintf(cmd.OutOrStdout(), "%s (%s): %d total\n", h.Table, h.Title, h.Total)
				for _, it := range h.Items {
					fmt.Fprintf(cmd.OutOrStdout(), "  %-14s %s\n", it.Code(), it.Name(t))
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&tablesFlag, "tables", "", "Comma-separated tables to search (default icd10cm,icd11,conditions,hpo,loinc,rxterms)")
	cmd.Flags().IntVar(&max, "max", 5, "Maximum hits per table (1-500)")
	return cmd
}

// phraseFirst moves items whose display name contains the whole query phrase
// (case-insensitive) ahead of the rest. It is a stable partition: within each
// group the service's own order is preserved.
func phraseFirst(items []nlm.Item, t nlm.Table, terms string) []nlm.Item {
	phrase := strings.ToLower(strings.TrimSpace(terms))
	if phrase == "" || len(items) < 2 {
		return items
	}
	matched := make([]nlm.Item, 0, len(items))
	rest := make([]nlm.Item, 0, len(items))
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.Name(t)), phrase) {
			matched = append(matched, it)
		} else {
			rest = append(rest, it)
		}
	}
	return append(matched, rest...)
}
