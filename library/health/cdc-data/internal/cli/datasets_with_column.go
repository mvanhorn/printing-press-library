// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: find synced datasets by column name or type.
// pp:data-source local

package cli

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type datasetColumnMatch struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Column   string `json:"column"`
	Type     string `json:"type"`
	Category string `json:"category"`
}

// normalizeColumnType folds catalog display types ("Calendar date") and API
// type names ("calendar_date") to one comparable form.
func normalizeColumnType(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), " ", "_")
}

func newNovelDatasetsWithColumnCmd(flags *rootFlags) *cobra.Command {
	var flagType string
	var flagExact bool

	cmd := &cobra.Command{
		Use:   "with-column <field>",
		Short: "Find every synced CDC dataset that has a given column, such as county_fips or mmwr_week.",
		Long: "Use this command to find datasets by schema (column name or type). It reads the local catalog written by\n" +
			"'cdc-data-pp-cli sync', so run sync first. Matching is a case-insensitive substring unless --exact is set.\n" +
			"Do NOT use this command to find datasets by topic words; use 'datasets' instead.",
		Example:     "  cdc-data-pp-cli datasets with-column mmwr_week\n  cdc-data-pp-cli datasets with-column fips --type text",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "field=mmwr_week"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			needle := strings.ToLower(strings.TrimSpace(args[0]))
			if needle == "" {
				return usageErr(fmt.Errorf("column name must not be empty"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "datasets with-column")
			}
			db, err := openStoreForRead(cmd.Context(), "cdc-data-pp-cli")
			if err != nil {
				return err
			}
			out := []datasetColumnMatch{}
			if db == nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "hint: local store has not been synced yet. Run 'cdc-data-pp-cli sync' first.")
				return emitNovel(cmd, flags, out)
			}
			defer db.Close()
			if !hintIfUnsynced(cmd, db, "datasets") {
				hintIfStale(cmd, db, "datasets", flags.maxAge)
			}
			rows, err := db.DB().QueryContext(cmd.Context(), `SELECT data FROM resources WHERE resource_type = 'datasets'`)
			if err != nil {
				return err
			}
			blobs, err := scanDatasetBlobs(rows)
			if err != nil {
				return err
			}
			for _, b := range blobs {
				var d struct {
					Resource struct {
						ID     string   `json:"id"`
						Name   string   `json:"name"`
						Fields []string `json:"columns_field_name"`
						Types  []string `json:"columns_datatype"`
					} `json:"resource"`
					Classification struct {
						DomainCategory string `json:"domain_category"`
					} `json:"classification"`
				}
				if json.Unmarshal([]byte(b), &d) != nil {
					continue
				}
				for i, f := range d.Resource.Fields {
					lf := strings.ToLower(f)
					if (flagExact && lf != needle) || (!flagExact && !strings.Contains(lf, needle)) {
						continue
					}
					typ := ""
					if i < len(d.Resource.Types) {
						typ = d.Resource.Types[i]
					}
					if flagType != "" && normalizeColumnType(typ) != normalizeColumnType(flagType) {
						continue
					}
					out = append(out, datasetColumnMatch{ID: d.Resource.ID, Name: d.Resource.Name, Column: f, Type: typ, Category: d.Classification.DomainCategory})
				}
			}
			if len(out) == 0 && len(blobs) > 0 {
				return notFoundErr(fmt.Errorf("no synced dataset has a column matching %q", args[0]))
			}
			sort.Slice(out, func(a, b int) bool {
				if out[a].Name != out[b].Name {
					return out[a].Name < out[b].Name
				}
				if out[a].Column != out[b].Column {
					return out[a].Column < out[b].Column
				}
				return out[a].ID < out[b].ID
			})
			return emitNovel(cmd, flags, out)
		},
	}
	cmd.Flags().StringVar(&flagType, "type", "", "Only columns of this Socrata type (text, number, calendar_date, point, url, checkbox)")
	cmd.Flags().BoolVar(&flagExact, "exact", false, "Match the field name exactly instead of by substring")
	return cmd
}

// scanDatasetBlobs drains the data column and always closes rows, surfacing
// a close error when the scan itself succeeded.
func scanDatasetBlobs(rows *sql.Rows) (blobs []string, err error) {
	defer func() {
		if cerr := rows.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		blobs = append(blobs, s)
	}
	return blobs, rows.Err()
}
