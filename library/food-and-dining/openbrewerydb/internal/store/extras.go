// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"fmt"
)

// migrateExtras runs after the generated store migrations and before the
// schema-version stamp. It is the canonical place for novel-feature auxiliary
// tables that need to live in the local store.
//
// Edit this file when adding tables for novel commands. Keep migrations
// idempotent with CREATE TABLE IF NOT EXISTS / CREATE INDEX IF NOT EXISTS so
// every store open can safely re-run them.
func (s *Store) migrateExtras(ctx context.Context, conn *sql.Conn) error {
	migrations := []string{
		// brewery_baseline holds the snapshot the 'changes' command diffs
		// the current synced breweries against.
		`CREATE TABLE IF NOT EXISTS brewery_baseline (
			id TEXT PRIMARY KEY,
			data JSON NOT NULL,
			saved_at DATETIME NOT NULL
		)`,
		// brewery_mirror records the last complete, unfiltered breweries
		// sync. sync_state alone cannot prove coverage: a filtered
		// 'sync --param by_state=...' walk also finishes "complete".
		`CREATE TABLE IF NOT EXISTS brewery_mirror (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			completed_at DATETIME NOT NULL,
			row_count INTEGER NOT NULL
		)`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}
