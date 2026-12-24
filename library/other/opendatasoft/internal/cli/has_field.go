// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/store"
)

type hasFieldRow struct {
	DatasetID    string `json:"dataset_id"`
	Title        string `json:"title"`
	Field        string `json:"field"`
	Label        string `json:"label,omitempty"`
	Type         string `json:"type"`
	RecordsCount int64  `json:"records_count"`
}

// loadSyncedDatasets reads every synced catalog dataset from the local store
// using the drain-first pattern.
func loadSyncedDatasets(ctx context.Context, db *store.Store) ([]odsDataset, error) {
	rows, err := db.DB().QueryContext(ctx, `SELECT data FROM resources WHERE resource_type IN ('catalog', 'datasets')`)
	if err != nil {
		return nil, fmt.Errorf("query local catalog: %w", err)
	}
	raws := make([]string, 0)
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan row: %w", err)
		}
		raws = append(raws, data)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate rows: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close rows: %w", err)
	}
	out := make([]odsDataset, 0, len(raws))
	for _, raw := range raws {
		ds, err := parseODSDataset(json.RawMessage(raw))
		if err != nil || ds.DatasetID == "" {
			continue
		}
		out = append(out, ds)
	}
	return out, nil
}

// matchFields returns the rows of datasets whose field name or label contains
// pattern (case-insensitive), optionally restricted to one field type.
func matchFields(datasets []odsDataset, pattern, fieldType string) []hasFieldRow {
	p := strings.ToLower(strings.TrimSpace(pattern))
	t := strings.ToLower(strings.TrimSpace(fieldType))
	out := make([]hasFieldRow, 0)
	for _, ds := range datasets {
		for _, f := range ds.Fields {
			if t != "" && strings.ToLower(f.Type) != t {
				continue
			}
			if p != "" && !strings.Contains(strings.ToLower(f.Name), p) && !strings.Contains(strings.ToLower(f.Label), p) {
				continue
			}
			out = append(out, hasFieldRow{DatasetID: ds.DatasetID, Title: ds.Title, Field: f.Name, Label: f.Label, Type: f.Type, RecordsCount: ds.RecordsCount})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RecordsCount != out[j].RecordsCount {
			return out[i].RecordsCount > out[j].RecordsCount
		}
		if out[i].DatasetID != out[j].DatasetID {
			return out[i].DatasetID < out[j].DatasetID
		}
		return out[i].Field < out[j].Field
	})
	return out
}

func newNovelHasFieldCmd(flags *rootFlags) *cobra.Command {
	var flagType, dbPath string
	var limit, maxScanPages int

	cmd := &cobra.Command{
		Use:   "has-field [pattern]",
		Short: "Find synced datasets that have a column matching a name or label, optionally by field type",
		Long: "Search the synced catalog for datasets whose schema has a column whose name or label contains the pattern. " +
			"Without a synced catalog it scans live catalog pages (bounded by --max-scan-pages); run 'opendatasoft-pp-cli sync' for full offline coverage.\n\n" +
			"Exits 3 when no dataset matches. Use this command to find datasets by column name or column type. " +
			"Do NOT use it for keyword search over titles and descriptions; use 'search' instead.",
		Example: strings.Trim(`
  opendatasoft-pp-cli has-field population --type int --agent
  opendatasoft-pp-cli has-field --type geo_point_2d --limit 20`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "pattern=population",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "has-field")
			}
			pattern := ""
			if len(args) > 0 {
				pattern = args[0]
			}
			if strings.TrimSpace(pattern) == "" && strings.TrimSpace(flagType) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass a column name pattern or --type"))
			}
			if limit <= 0 {
				return usageErr(fmt.Errorf("--limit must be positive"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			if dbPath == "" {
				dbPath = defaultDBPath("opendatasoft-pp-cli")
			}
			var datasets []odsDataset
			source := "synced"
			_, statErr := os.Stat(dbPath)
			haveMirror := statErr == nil
			if haveMirror && flags.dataSource != "live" {
				db, err := store.OpenReadOnlyContext(ctx, dbPath)
				if err != nil {
					return fmt.Errorf("opening database: %w", err)
				}
				// In auto mode, a store with no recorded catalog sync only holds
				// incidental rows cached by other commands, so it is not a
				// coverage basis: fall through to the live scan instead.
				syncState, stateErr := readSyncHintState(db, "catalog")
				catalogSynced := stateErr == nil && syncState.hasState
				if catalogSynced || flags.dataSource == "local" {
					if !hintIfUnsynced(cmd, db, "catalog") {
						hintIfStale(cmd, db, "catalog", flags.maxAge)
					}
					datasets, err = loadSyncedDatasets(ctx, db)
					if err == nil && len(datasets) > 0 {
						// Answered from the saved catalog, not the portal.
						flags.agentSource = "local"
					}
				}
				_ = db.Close()
				if err != nil {
					return err
				}
			}
			if len(datasets) == 0 {
				if flags.dataSource == "local" {
					fmt.Fprintf(cmd.ErrOrStderr(), "no synced catalog at %s\nrun: opendatasoft-pp-cli sync --resources catalog --db %s\n", dbPath, dbPath)
					if !wantsHumanTable(cmd.OutOrStdout(), flags) {
						return printJSONFiltered(cmd.OutOrStdout(), make([]hasFieldRow, 0), flags)
					}
					return nil
				}
				var err error
				source = "live-scanned"
				flags.agentSource = "live"
				datasets, err = scanLiveCatalog(ctx, flags, maxScanPages)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "scanned %d datasets live (run 'opendatasoft-pp-cli sync' for full offline coverage)\n", len(datasets))
			}
			rows := matchFields(datasets, pattern, flagType)
			if len(rows) > limit {
				rows = rows[:limit]
			}
			if len(rows) == 0 {
				// Nothing matched: print the empty result, then exit 3 (not found)
				// so scripts can tell a miss from a hit.
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					_ = printJSONFiltered(cmd.OutOrStdout(), rows, flags)
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "No %s dataset has a column matching %q (searched %d datasets).\n", source, pattern, len(datasets))
				}
				return notFoundErr(fmt.Errorf("no %s dataset has a column matching %q", source, pattern))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			items := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				items = append(items, map[string]any{"dataset_id": r.DatasetID, "field": r.Field, "type": r.Type, "records": r.RecordsCount, "title": r.Title})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	cmd.Flags().StringVar(&flagType, "type", "", "Only match fields of this ODS type: text, int, double, date, datetime, geo_point_2d, geo_shape, file")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum matching columns to return")
	cmd.Flags().IntVar(&maxScanPages, "max-scan-pages", 5, "When no synced catalog exists, scan at most this many live catalog pages (100 datasets each)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

// scanLiveCatalog pages through /catalog/datasets (100 per page) up to
// maxPages pages and returns the parsed datasets with their schemas.
func scanLiveCatalog(ctx context.Context, flags *rootFlags, maxPages int) ([]odsDataset, error) {
	if maxPages <= 0 {
		maxPages = 1
	}
	// ODS rejects offset+limit > 10000, so 100 pages of 100 is the ceiling.
	if maxPages > 100 {
		maxPages = 100
	}
	if cliutil.IsDogfoodEnv() && maxPages > 2 {
		maxPages = 2
	}
	c, err := flags.newClient()
	if err != nil {
		return nil, err
	}
	out := make([]odsDataset, 0)
	for page := 0; page < maxPages; page++ {
		data, err := c.Get(ctx, "/catalog/datasets", map[string]string{"limit": "100", "offset": strconv.Itoa(page * 100)})
		if err != nil {
			if len(out) > 0 {
				// Keep what was already scanned; a later page failing should
				// not discard earlier results.
				return out, nil
			}
			return nil, classifyAPIErrorOnly(err)
		}
		var resp struct {
			Results []json.RawMessage `json:"results"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return nil, fmt.Errorf("decoding catalog page: %w", err)
		}
		for _, raw := range resp.Results {
			if ds, err := parseODSDataset(raw); err == nil && ds.DatasetID != "" {
				out = append(out, ds)
			}
		}
		if len(resp.Results) < 100 {
			break
		}
	}
	return out, nil
}
