// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/client"
	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/cliutil"
)

type shapeTopValue struct {
	Value any   `json:"value"`
	Count int64 `json:"count"`
}

type shapeField struct {
	Name      string          `json:"name"`
	Type      string          `json:"type"`
	Label     string          `json:"label,omitempty"`
	NonNull   *int64          `json:"non_null,omitempty"`
	Nulls     *int64          `json:"nulls,omitempty"`
	NullPct   *float64        `json:"null_pct,omitempty"`
	Min       any             `json:"min,omitempty"`
	Max       any             `json:"max,omitempty"`
	TopValues []shapeTopValue `json:"top_values,omitempty"`
}

// shapeKeepFields are sparse per-field statistics that --agent/--compact
// must retain: they are present only on the columns that were profiled
// successfully, so frequency-based compaction would otherwise drop them.
var shapeKeepFields = []string{"label", "non_null", "nulls", "null_pct", "min", "max", "top_values", "fetch_failures"}

type shapeFailure struct {
	Field string `json:"field"`
	Error string `json:"error"`
}

type shapeView struct {
	DatasetID     string         `json:"dataset_id"`
	Title         string         `json:"title"`
	Publisher     string         `json:"publisher,omitempty"`
	Modified      string         `json:"modified,omitempty"`
	License       string         `json:"license,omitempty"`
	RecordsCount  int64          `json:"records_count"`
	FieldCount    int            `json:"field_count"`
	ProfiledCount int            `json:"profiled_fields"`
	Fields        []shapeField   `json:"fields"`
	FetchFailures []shapeFailure `json:"fetch_failures,omitempty"`
}

// odsqlIdent backquotes a field name for safe use inside ODSQL.
func odsqlIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "") + "`"
}

type shapeFieldStats struct {
	nonNull   *int64
	top       []shapeTopValue
	firstErr  error
	fieldName string
}

func shapeOneField(ctx context.Context, c *client.Client, id string, f odsField, top int) (shapeFieldStats, error) {
	st := shapeFieldStats{fieldName: f.Name}
	path := datasetPath(id) + "/records"
	data, err := c.Get(ctx, path, map[string]string{
		"select": "count(*) as n",
		"where":  odsqlIdent(f.Name) + " is not null",
		"limit":  "1",
	})
	if err != nil {
		return st, err
	}
	var cnt struct {
		Results []struct {
			N json.Number `json:"n"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &cnt); err == nil && len(cnt.Results) > 0 {
		if n, err := cnt.Results[0].N.Int64(); err == nil {
			st.nonNull = &n
		}
	}
	if top > 0 && !isGeoType(f.Type) && f.Type != "file" && f.Type != "json" {
		data, err := c.Get(ctx, path, map[string]string{
			"select":   "count(*) as n",
			"group_by": odsqlIdent(f.Name) + " as value",
			"order_by": "n desc",
			"limit":    strconv.Itoa(top + 1), // one extra in case a null bucket is dropped
		})
		if err != nil {
			st.firstErr = err
			return st, nil
		}
		var grp struct {
			Results []struct {
				Value any         `json:"value"`
				N     json.Number `json:"n"`
			} `json:"results"`
		}
		if err := json.Unmarshal(data, &grp); err == nil {
			repeated := false
			for _, r := range grp.Results {
				// Nulls are already reported through nulls/null_pct.
				if r.Value == nil || len(st.top) >= top {
					continue
				}
				n, _ := r.N.Int64()
				if n > 1 {
					repeated = true
				}
				st.top = append(st.top, shapeTopValue{Value: r.Value, Count: n})
			}
			// When even the most frequent values occur once, the column is
			// effectively unique (an ID); a top-values list would be noise.
			if !repeated {
				st.top = nil
			}
		}
	}
	return st, nil
}

func newNovelShapeCmd(flags *rootFlags) *cobra.Command {
	var maxFields, top int

	cmd := &cobra.Command{
		Use:   "shape [dataset_id]",
		Short: "Shape report for one dataset: record count, field types, null counts, min/max and top values",
		Long: "Profile a dataset before querying it: metadata, then per field the type, non-null and null counts, " +
			"min/max for numeric and date fields, and the most frequent values.\n\n" +
			"Use this command to understand a dataset's columns, null rates and value distributions before querying. " +
			"Do NOT use it to fetch rows; use 'catalog get-records' instead.",
		Example: strings.Trim(`
  opendatasoft-pp-cli shape geonames-all-cities-with-a-population-1000 --agent
  opendatasoft-pp-cli shape geonames-all-cities-with-a-population-1000 --max-fields 5 --top 3`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "dataset_id=geonames-all-cities-with-a-population-1000;--max-fields=5;--top=3",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "shape")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("dataset_id is required (find one with 'opendatasoft-pp-cli catalog get-datasets')"))
			}
			if maxFields <= 0 {
				return usageErr(fmt.Errorf("--max-fields must be positive"))
			}
			if top < 0 || top > 50 {
				return usageErr(fmt.Errorf("--top must be between 0 and 50"))
			}
			if cliutil.IsDogfoodEnv() && maxFields > 5 {
				maxFields = 5
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			// The fan-out is already bounded to 8 concurrent requests and portals
			// allow millions of anonymous calls per day, so skip the auto pacer
			// unless the caller set --rate-limit explicitly.
			if !cmd.Flags().Changed("rate-limit") {
				flags.rateLimit = 0
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			id := args[0]
			ds, err := fetchODSDataset(ctx, c, id)
			if err != nil {
				return err
			}
			view := shapeView{
				DatasetID: ds.DatasetID, Title: ds.Title, Publisher: ds.Publisher, Modified: ds.Modified,
				License: ds.License, RecordsCount: ds.RecordsCount, FieldCount: len(ds.Fields),
				Fields: make([]shapeField, 0), FetchFailures: make([]shapeFailure, 0),
			}
			fields := ds.Fields
			if len(fields) > maxFields {
				fields = fields[:maxFields]
			}
			view.ProfiledCount = len(fields)

			// One aggregate call for min/max of every numeric and date field.
			ranges := map[string][2]any{}
			sel := []string{}
			idx := map[string]string{}
			for i, f := range fields {
				if isRangeType(f.Type) {
					k := fmt.Sprintf("f%d", i)
					idx[k] = f.Name
					sel = append(sel, fmt.Sprintf("min(%s) as %s_min, max(%s) as %s_max", odsqlIdent(f.Name), k, odsqlIdent(f.Name), k))
				}
			}
			if len(sel) > 0 {
				data, err := c.Get(ctx, datasetPath(id)+"/records", map[string]string{"select": strings.Join(sel, ", "), "limit": "1"})
				if err != nil {
					view.FetchFailures = append(view.FetchFailures, shapeFailure{Field: "(min/max)", Error: err.Error()})
				} else {
					var agg struct {
						Results []map[string]any `json:"results"`
					}
					if json.Unmarshal(data, &agg) == nil && len(agg.Results) > 0 {
						for k, name := range idx {
							ranges[name] = [2]any{agg.Results[0][k+"_min"], agg.Results[0][k+"_max"]}
						}
					}
				}
			}

			results, errs := cliutil.FanoutRun(ctx, fields,
				func(f odsField) string { return f.Name },
				func(ctx context.Context, f odsField) (shapeFieldStats, error) {
					return shapeOneField(ctx, c, id, f, top)
				},
				cliutil.WithConcurrency(8),
			)
			stats := map[string]shapeFieldStats{}
			for _, r := range results {
				stats[r.Source] = r.Value
				if r.Value.firstErr != nil {
					view.FetchFailures = append(view.FetchFailures, shapeFailure{Field: r.Source, Error: "top values: " + r.Value.firstErr.Error()})
				}
			}
			for _, e := range errs {
				view.FetchFailures = append(view.FetchFailures, shapeFailure{Field: e.Source, Error: e.Err.Error()})
			}
			for _, f := range fields {
				sf := shapeField{Name: f.Name, Type: f.Type, Label: f.Label}
				if st, ok := stats[f.Name]; ok {
					sf.NonNull = st.nonNull
					if st.nonNull != nil && ds.RecordsCount > 0 {
						nulls := max(ds.RecordsCount-*st.nonNull, 0)
						pct := float64(nulls) * 100 / float64(ds.RecordsCount)
						pct = float64(int(pct*10+0.5)) / 10
						sf.Nulls = &nulls
						sf.NullPct = &pct
					}
					sf.TopValues = st.top
				}
				if r, ok := ranges[f.Name]; ok {
					sf.Min, sf.Max = r[0], r[1]
				}
				view.Fields = append(view.Fields, sf)
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d field probes failed; affected fields have no counts\n", len(view.FetchFailures), len(fields))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, shapeKeepFields...)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s\n%s | %d records | %d fields (profiled %d) | modified %s\n\n", ds.Title, ds.DatasetID, ds.RecordsCount, len(ds.Fields), len(fields), ds.Modified)
			items := make([]map[string]any, 0, len(view.Fields))
			for _, f := range view.Fields {
				row := map[string]any{"field": f.Name, "type": f.Type}
				if f.NullPct != nil {
					row["null_pct"] = fmt.Sprintf("%.1f%%", *f.NullPct)
				}
				if f.Min != nil || f.Max != nil {
					row["range"] = fmt.Sprintf("%v .. %v", f.Min, f.Max)
				}
				if len(f.TopValues) > 0 {
					parts := make([]string, 0, len(f.TopValues))
					for _, t := range f.TopValues {
						parts = append(parts, fmt.Sprintf("%v (%d)", t.Value, t.Count))
					}
					row["top"] = strings.Join(parts, ", ")
				}
				items = append(items, row)
			}
			return printAutoTable(w, items)
		},
	}
	cmd.Flags().IntVar(&maxFields, "max-fields", 8, "Profile at most this many fields (in schema order)")
	cmd.Flags().IntVar(&top, "top", 5, "Number of most frequent values to report per field (0 disables)")
	return cmd
}
