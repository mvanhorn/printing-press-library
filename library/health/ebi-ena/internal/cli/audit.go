// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/health/ebi-ena/internal/cliutil"

	"github.com/spf13/cobra"
)

// auditCountBudget bounds the advisory /count cross-check in audit.
const auditCountBudget = 5 * time.Second

var auditDefaultFields = map[string]string{
	"sample":   "sample_accession,scientific_name,tax_id,collection_date,country,host,isolation_source,sex,tissue_type,lat,lon",
	"read_run": "run_accession,sample_accession,library_strategy,library_source,library_layout,instrument_platform,instrument_model,tax_id,collection_date,country",
}

var auditPrimaryField = map[string]string{
	"sample":   "sample_accession",
	"read_run": "run_accession",
}

type auditField struct {
	Field          string   `json:"field"`
	Filled         int      `json:"filled"`
	FillRate       float64  `json:"fill_rate"`
	DistinctValues int      `json:"distinct_values"`
	TopValues      []string `json:"top_values,omitempty"`
	Missing        []string `json:"missing_accessions,omitempty"`
	MissingMore    int      `json:"missing_more,omitempty"`
}

type auditView struct {
	Target      string       `json:"target"`
	Query       string       `json:"query"`
	Result      string       `json:"result"`
	RowsScanned int          `json:"rows_scanned"`
	MaxRows     int          `json:"max_rows"`
	Truncated   bool         `json:"truncated"`
	ENACount    *int64       `json:"ena_count,omitempty"`
	Fields      []auditField `json:"fields"`
	Note        string       `json:"note,omitempty"`
}

func newNovelAuditCmd(flags *rootFlags) *cobra.Command {
	var flagResult string
	var flagFields string
	var flagMaxRows int
	var flagMissing int

	cmd := &cobra.Command{
		Use:   "audit [study-or-query]",
		Short: "Report per-field fill rate, distinct values and missing accessions for a study's sample or run metadata.",
		Long: `Use this command to check how complete a study's sample/run metadata is.
Do NOT use this command for file links; use 'runs-for' instead.

The argument is a study accession (PRJ*, ERP/SRP/DRP) or a raw ENA query.`,
		Example: strings.Trim(`
  ebi-ena-pp-cli audit PRJEB1787 --result sample --agent
  ebi-ena-pp-cli audit PRJNA335681 --result read_run --fields run_accession,instrument_model,collection_date
  ebi-ena-pp-cli audit 'tax_tree(9606) AND country="Kenya"' --result sample --max-rows 200`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "target=PRJNA335681;--result=read_run;--max-rows=50"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a study accession or ENA query is required"))
			}
			if flagResult != "sample" && flagResult != "read_run" {
				return usageErr(fmt.Errorf("invalid --result %q: must be sample or read_run", flagResult))
			}
			if flagMissing < 0 {
				return usageErr(fmt.Errorf("--show-missing must be 0 or more"))
			}
			if flagMaxRows < 1 {
				return usageErr(fmt.Errorf("--max-rows must be at least 1"))
			}
			target := strings.TrimSpace(strings.Join(args, " "))
			query := target
			if kind, ok := classifyAccession(target); ok {
				if kind.Result != "study" {
					return usageErr(fmt.Errorf("%s looks like a %s accession; audit takes a study accession or an ENA query such as 'sample_accession=\"%s\"'", target, kind.Kind, target))
				}
				query = fmt.Sprintf(`%s="%s"`, kind.Field, strings.ToUpper(target))
			}
			fields := splitCSVArg(flagFields)
			if len(fields) == 0 {
				fields = splitCSVArg(auditDefaultFields[flagResult])
			}
			primary := auditPrimaryField[flagResult]
			if !containsString(fields, primary) {
				fields = append([]string{primary}, fields...)
			}
			maxRows := flagMaxRows
			if cliutil.IsDogfoodEnv() && maxRows > 200 {
				maxRows = 200
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "audit")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			searchParams := map[string]string{
				"result": flagResult,
				"query":  query,
				"fields": strings.Join(fields, ","),
				"limit":  strconv.Itoa(maxRows),
			}
			rows, err := enaGetRows(ctx, c, "/search", searchParams)
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			// Cross-check against ENA's own count. A short or long page means
			// a stale cache entry or a flaky ENA response, so retry once
			// against the wire and warn if the two still disagree.
			// The check is advisory: ENA's /count can be slower than /search,
			// so give it a short budget and skip the check when it runs over.
			var enaTotal *int64
			countCtx, countCancel := context.WithTimeout(ctx, auditCountBudget)
			n, cerr := enaCount(countCtx, c, flagResult, query)
			countCancel()
			if cerr == nil {
				enaTotal = &n
				if want := min(n, int64(maxRows)); int64(len(rows)) != want {
					if fresh, ferr := enaGetRowsFresh(ctx, c, "/search", searchParams); ferr == nil {
						rows = fresh
					}
				}
			}
			view := auditView{Target: target, Query: query, Result: flagResult, RowsScanned: len(rows), MaxRows: maxRows, Truncated: len(rows) >= maxRows, ENACount: enaTotal, Fields: []auditField{}}
			if enaTotal != nil {
				if want := min(*enaTotal, int64(maxRows)); int64(len(rows)) != want {
					view.Note = fmt.Sprintf("ENA /count reports %d records but /search returned %d (expected %d); rerun later, ENA may be returning partial pages", *enaTotal, len(rows), want)
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", view.Note)
				}
			}
			if len(rows) == 0 {
				if view.Note != "" {
					return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "field", "fill_rate")
				}
				view.Note = "no records matched; check the accession or query"
				return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "field", "fill_rate")
			}
			for _, f := range fields {
				if f == primary {
					continue
				}
				af := auditField{Field: f}
				counts := map[string]int{}
				for _, r := range rows {
					v := rowString(r, f)
					if v == "" {
						if len(af.Missing) < flagMissing {
							af.Missing = append(af.Missing, rowString(r, primary))
						} else {
							af.MissingMore++
						}
						continue
					}
					af.Filled++
					counts[v]++
				}
				af.FillRate = float64(af.Filled) / float64(len(rows))
				af.DistinctValues = len(counts)
				af.TopValues = topValues(counts, 3)
				view.Fields = append(view.Fields, af)
			}
			sort.SliceStable(view.Fields, func(i, j int) bool { return view.Fields[i].FillRate < view.Fields[j].FillRate })
			if view.Truncated {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: reached --max-rows %d, so more records may exist; raise --max-rows to cover them\n", maxRows)
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "field", "filled", "fill_rate", "distinct_values", "top_values", "missing_accessions")
		},
	}
	cmd.Flags().StringVar(&flagResult, "result", "sample", "Record type to audit: sample or read_run")
	cmd.Flags().StringVar(&flagFields, "fields", "", "Comma-separated fields to audit (defaults to a curated key-field set per result type)")
	cmd.Flags().IntVar(&flagMaxRows, "max-rows", 1000, "Maximum records to pull and audit")
	cmd.Flags().IntVar(&flagMissing, "show-missing", 10, "Maximum missing accessions to list per field")
	return cmd
}

func containsString(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func topValues(counts map[string]int, n int) []string {
	type kv struct {
		k string
		v int
	}
	var kvs []kv
	for k, v := range counts {
		kvs = append(kvs, kv{k, v})
	}
	sort.Slice(kvs, func(i, j int) bool {
		if kvs[i].v != kvs[j].v {
			return kvs[i].v > kvs[j].v
		}
		return kvs[i].k < kvs[j].k
	})
	var out []string
	for i := 0; i < len(kvs) && i < n; i++ {
		out = append(out, fmt.Sprintf("%s (%d)", kvs[i].k, kvs[i].v))
	}
	return out
}
