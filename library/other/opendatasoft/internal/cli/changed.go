// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/store"
)

type changedRow struct {
	DatasetID          string `json:"dataset_id"`
	Title              string `json:"title"`
	Modified           string `json:"modified"`
	RecordsCount       int64  `json:"records_count"`
	SyncedRecordsCount *int64 `json:"synced_records_count,omitempty"`
	RecordsDelta       *int64 `json:"records_delta,omitempty"`
	NotInMirror        bool   `json:"not_in_mirror,omitempty"`
}

type changedView struct {
	Since        string       `json:"since"`
	Window       string       `json:"window"`
	TotalChanged int64        `json:"total_changed"`
	Baseline     string       `json:"baseline"`
	Datasets     []changedRow `json:"datasets"`
}

// syncedRecordCounts returns dataset_id -> records_count from the local store,
// or nil when no mirror exists.
func syncedRecordCounts(ctx context.Context, dbPath string) (map[string]int64, error) {
	if _, err := os.Stat(dbPath); err != nil {
		return nil, nil
	}
	db, err := store.OpenReadOnlyContext(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	defer db.Close()
	datasets, err := loadSyncedDatasets(ctx, db)
	if err != nil {
		return nil, err
	}
	if len(datasets) == 0 {
		return nil, nil
	}
	out := make(map[string]int64, len(datasets))
	for _, ds := range datasets {
		out[ds.DatasetID] = ds.RecordsCount
	}
	return out, nil
}

func newNovelChangedCmd(flags *rootFlags) *cobra.Command {
	var since, dbPath string
	var limit int

	cmd := &cobra.Command{
		Use:   "changed",
		Short: "List datasets modified within a time window, with record-count change since your last sync",
		Long: "Query the portal for datasets whose modified date falls inside the window (newest first). When a local catalog " +
			"mirror exists, each row also carries the record count you synced and the delta since then.\n\n" +
			"Use this command to list datasets updated within a time window. " +
			"Do NOT use it for keyword discovery; use 'search' or 'catalog get-datasets' instead.",
		Example: strings.Trim(`
  opendatasoft-pp-cli changed --since 7d --agent
  opendatasoft-pp-cli changed --since 30d --limit 20`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "changed")
			}
			window, err := cliutil.ParseDurationLoose(since)
			if err != nil || window <= 0 {
				return usageErr(fmt.Errorf("--since must be a positive duration like 24h, 7d, or 2w (got %q)", since))
			}
			if limit <= 0 || limit > 100 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 100"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			cutoff := time.Now().UTC().Add(-window)
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.Get(ctx, "/catalog/datasets", map[string]string{
				"where":    fmt.Sprintf(`modified >= "%s"`, cutoff.Format("2006-01-02T15:04:05Z")),
				"order_by": "modified desc",
				"limit":    strconv.Itoa(limit),
			})
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			var page struct {
				TotalCount int64             `json:"total_count"`
				Results    []json.RawMessage `json:"results"`
			}
			if err := json.Unmarshal(data, &page); err != nil {
				return fmt.Errorf("decoding catalog page: %w", err)
			}
			if dbPath == "" {
				dbPath = defaultDBPath("opendatasoft-pp-cli")
			}
			baseline, err := syncedRecordCounts(ctx, dbPath)
			if err != nil {
				return err
			}
			view := changedView{
				Since:        cutoff.Format(time.RFC3339),
				Window:       since,
				TotalChanged: page.TotalCount,
				Baseline:     "none (run 'opendatasoft-pp-cli sync' to track record-count deltas)",
				Datasets:     make([]changedRow, 0, len(page.Results)),
			}
			if baseline != nil {
				view.Baseline = "local catalog mirror at " + dbPath
			}
			for _, raw := range page.Results {
				ds, err := parseODSDataset(raw)
				if err != nil {
					continue
				}
				row := changedRow{DatasetID: ds.DatasetID, Title: ds.Title, Modified: ds.Modified, RecordsCount: ds.RecordsCount}
				if baseline != nil {
					if prev, ok := baseline[ds.DatasetID]; ok {
						p := prev
						d := ds.RecordsCount - prev
						row.SyncedRecordsCount = &p
						row.RecordsDelta = &d
					} else {
						// Absent from the mirror: either created after the sync or skipped by a
						// partial sync, so report it as unsynced rather than new.
						row.NotInMirror = true
					}
				}
				view.Datasets = append(view.Datasets, row)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "synced_records_count", "records_delta", "not_in_mirror")
			}
			w := cmd.OutOrStdout()
			if len(view.Datasets) == 0 {
				fmt.Fprintf(w, "No datasets modified since %s.\n", view.Since)
				return nil
			}
			fmt.Fprintf(w, "%d datasets modified since %s (showing %d)\n", view.TotalChanged, view.Since, len(view.Datasets))
			items := make([]map[string]any, 0, len(view.Datasets))
			for _, r := range view.Datasets {
				delta := "-"
				if r.RecordsDelta != nil {
					delta = fmt.Sprintf("%+d", *r.RecordsDelta)
				} else if r.NotInMirror {
					delta = "not synced"
				}
				items = append(items, map[string]any{"modified": r.Modified, "dataset_id": r.DatasetID, "records": r.RecordsCount, "delta": delta})
			}
			return printAutoTable(w, items)
		},
	}
	cmd.Flags().StringVar(&since, "since", "7d", "Time window to look back, e.g. 24h, 7d, 2w")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum datasets to return (1-100)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database used as the record-count baseline (default: resolved data directory data.db)")
	return cmd
}
