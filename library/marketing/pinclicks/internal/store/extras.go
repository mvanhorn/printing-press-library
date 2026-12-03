// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.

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
		`CREATE TABLE IF NOT EXISTS top_pins_snapshots (keyword_norm TEXT NOT NULL, keyword TEXT NOT NULL, captured_at TEXT NOT NULL, pins_json TEXT NOT NULL, PRIMARY KEY(keyword_norm, captured_at))`,
		`CREATE TABLE IF NOT EXISTS keyword_metrics (keyword_norm TEXT NOT NULL, keyword TEXT NOT NULL, interest_id TEXT, search_volume INTEGER, follower_count INTEGER, captured_at TEXT NOT NULL, PRIMARY KEY(keyword_norm, captured_at))`,
		`CREATE TABLE IF NOT EXISTS resource_snapshots (kind TEXT NOT NULL, key TEXT NOT NULL, captured_at TEXT NOT NULL, data_json TEXT NOT NULL, PRIMARY KEY(kind, key, captured_at))`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}
