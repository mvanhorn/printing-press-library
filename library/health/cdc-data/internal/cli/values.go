// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: profile the real values in a dataset's columns.
// pp:data-source live

package cli

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

var datasetIDPattern = regexp.MustCompile(`^[a-z0-9]{4}-[a-z0-9]{4}$`)

type columnProfile struct {
	Column    string           `json:"column"`
	Name      string           `json:"name"`
	Type      string           `json:"type"`
	TopValues []map[string]any `json:"top_values,omitempty"`
	Min       string           `json:"min,omitempty"`
	Max       string           `json:"max,omitempty"`
	NonNull   string           `json:"non_null,omitempty"`
}

type datasetProfile struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	RowCount string          `json:"row_count"`
	Columns  []columnProfile `json:"columns"`
}

func newNovelValuesCmd(flags *rootFlags) *cobra.Command {
	var flagColumns []string
	var flagTop int
	var flagMaxColumns int

	cmd := &cobra.Command{
		Use:   "values <dataset-id>",
		Short: "See the real values and ranges in each column of any CDC dataset before writing a filter.",
		Long: "Use this command to discover a dataset's actual values and ranges before writing a filter: top distinct values for text\n" +
			"columns and min/max for numeric and date columns, computed live with SoQL aggregates. Profiles the first\n" +
			"--max-columns columns unless --column is set; --csv emits the column rows only.\n" +
			"Do NOT use this command just for column names or descriptions; use 'views' instead.",
		Example:     "  cdc-data-pp-cli values xkb8-kh2a --top 5\n  cdc-data-pp-cli values xkb8-kh2a --column indicator --top 15",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "dataset-id=xkb8-kh2a"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			id := strings.ToLower(args[0])
			if !datasetIDPattern.MatchString(id) {
				return usageErr(fmt.Errorf("dataset id must look like xkb8-kh2a, got %q", args[0]))
			}
			if flagTop < 1 {
				return usageErr(fmt.Errorf("--top must be at least 1"))
			}
			if flagMaxColumns < 0 {
				return usageErr(fmt.Errorf("--max-columns must be 0 or greater, got %d", flagMaxColumns))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "values")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			var meta struct {
				Name    string `json:"name"`
				Columns []struct {
					FieldName    string `json:"fieldName"`
					Name         string `json:"name"`
					DataTypeName string `json:"dataTypeName"`
				} `json:"columns"`
			}
			if err := getJSON(ctx, flags, "/api/views/"+id+".json", nil, &meta); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			want := map[string]bool{}
			for _, c := range flagColumns {
				for _, part := range strings.Split(c, ",") {
					if p := strings.TrimSpace(part); p != "" {
						want[strings.ToLower(p)] = true
					}
				}
			}
			fieldNames := make([]string, 0, len(meta.Columns))
			for _, col := range meta.Columns {
				fieldNames = append(fieldNames, col.FieldName)
			}
			if err := checkRequestedColumns(id, want, fieldNames); err != nil {
				return usageErr(err)
			}
			out := datasetProfile{ID: id, Name: meta.Name, Columns: []columnProfile{}}
			if cnt, err := sodaRows(ctx, flags, id, map[string]string{"$select": "count(*) AS n"}); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: row count unavailable: %v\n", err)
			} else if len(cnt) > 0 {
				out.RowCount = cellString(cnt[0]["n"])
			}
			for _, col := range meta.Columns {
				if strings.HasPrefix(col.FieldName, ":") {
					continue
				}
				if len(want) > 0 && !want[strings.ToLower(col.FieldName)] {
					continue
				}
				if len(want) == 0 && flagMaxColumns > 0 && len(out.Columns) >= flagMaxColumns {
					break
				}
				p := columnProfile{Column: col.FieldName, Name: col.Name, Type: col.DataTypeName}
				switch col.DataTypeName {
				case "text", "checkbox":
					rows, err := sodaRows(ctx, flags, id, map[string]string{
						"$select": fmt.Sprintf("`%s` AS value, count(*) AS n", col.FieldName),
						"$group":  "`" + col.FieldName + "`",
						"$order":  "n DESC",
						"$limit":  fmt.Sprint(flagTop),
					})
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					p.TopValues = rows
				case "number", "calendar_date", "floating_timestamp", "money", "percent":
					rows, err := sodaRows(ctx, flags, id, map[string]string{
						"$select": fmt.Sprintf("min(`%[1]s`) AS mn, max(`%[1]s`) AS mx, count(`%[1]s`) AS nn", col.FieldName),
					})
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					if len(rows) > 0 {
						p.Min, p.Max, p.NonNull = cellString(rows[0]["mn"]), cellString(rows[0]["mx"]), cellString(rows[0]["nn"])
					}
				default:
					continue
				}
				out.Columns = append(out.Columns, p)
			}
			if len(want) > 0 && len(out.Columns) == 0 {
				return usageErr(fmt.Errorf("no matching profilable column in %s; run 'cdc-data-pp-cli views %s' to list columns", id, id))
			}
			return emitNovel(cmd, flags, out)
		},
	}
	cmd.Flags().StringSliceVar(&flagColumns, "column", nil, "Column field name(s) to profile (repeatable or comma-separated); default profiles the first columns")
	cmd.Flags().IntVar(&flagTop, "top", 10, "Distinct values to show per text column")
	cmd.Flags().IntVar(&flagMaxColumns, "max-columns", 5, "Max columns to profile when --column is not set (each costs one API call)")
	return cmd
}

// checkRequestedColumns rejects any --column value that is not a field of the
// dataset, naming each unknown column and up to three close matches, so a typo
// never silently drops a requested column from the profile.
func checkRequestedColumns(id string, want map[string]bool, fieldNames []string) error {
	if len(want) == 0 {
		return nil
	}
	known := map[string]bool{}
	for _, f := range fieldNames {
		known[strings.ToLower(f)] = true
	}
	var unknown []string
	for w := range want {
		if !known[w] {
			unknown = append(unknown, w)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	var parts []string
	for _, u := range unknown {
		type cand struct {
			name string
			dist int
		}
		var cands []cand
		for _, f := range fieldNames {
			if strings.HasPrefix(f, ":") {
				continue
			}
			lf := strings.ToLower(f)
			d := levenshteinDistance(u, lf)
			if d <= 3 || strings.Contains(lf, u) || strings.Contains(u, lf) {
				cands = append(cands, cand{f, d})
			}
		}
		sort.SliceStable(cands, func(i, j int) bool { return cands[i].dist < cands[j].dist })
		msg := fmt.Sprintf("%q", u)
		if len(cands) > 0 {
			var names []string
			for i := 0; i < len(cands) && i < 3; i++ {
				names = append(names, cands[i].name)
			}
			msg += " (did you mean " + strings.Join(names, ", ") + "?)"
		}
		parts = append(parts, msg)
	}
	return fmt.Errorf("unknown column(s) in %s: %s; run 'cdc-data-pp-cli views %s' to list columns", id, strings.Join(parts, "; "), id)
}
