// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"fmt"
)

// EnsureTflStatusSnapshots creates the line status snapshot table used by the
// changed and reliability commands. It is idempotent.
func EnsureTflStatusSnapshots(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS tfl_status_snapshots (
		run_id TEXT NOT NULL,
		fetched_at TEXT NOT NULL,
		line_id TEXT NOT NULL,
		line_name TEXT NOT NULL,
		mode TEXT NOT NULL,
		severity INTEGER NOT NULL,
		status TEXT NOT NULL,
		reason TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (run_id, line_id)
	)`)
	if err != nil {
		return fmt.Errorf("creating tfl_status_snapshots: %w", err)
	}
	_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_tfl_status_snapshots_line_time ON tfl_status_snapshots(line_id, fetched_at)`)
	if err != nil {
		return fmt.Errorf("indexing tfl_status_snapshots: %w", err)
	}
	return nil
}

// HasTflStatusSnapshots reports whether the snapshot table exists. It only
// reads sqlite_master, so it is safe on a read-only connection.
func HasTflStatusSnapshots(ctx context.Context, db *sql.DB) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'tfl_status_snapshots'`).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("checking tfl_status_snapshots: %w", err)
	}
	return n > 0, nil
}
