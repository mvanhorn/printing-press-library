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
		// station_snapshots holds one row per station per live fetch so the
		// history command can show availability over time (the API keeps none).
		`CREATE TABLE IF NOT EXISTS station_snapshots (
			network_id TEXT NOT NULL,
			station_id TEXT NOT NULL,
			station_name TEXT,
			observed_at TEXT NOT NULL,
			free_bikes INTEGER NOT NULL,
			empty_slots INTEGER,
			ebikes INTEGER NOT NULL DEFAULT 0,
			captured_at TEXT NOT NULL,
			PRIMARY KEY (network_id, station_id, observed_at)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_station_snapshots_network_time ON station_snapshots (network_id, observed_at)`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}
