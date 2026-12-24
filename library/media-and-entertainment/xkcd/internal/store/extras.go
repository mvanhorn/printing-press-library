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
		`CREATE TABLE IF NOT EXISTS xkcd_comics (
			num INTEGER PRIMARY KEY,
			title TEXT NOT NULL DEFAULT '',
			safe_title TEXT NOT NULL DEFAULT '',
			alt TEXT NOT NULL DEFAULT '',
			transcript TEXT NOT NULL DEFAULT '',
			img TEXT NOT NULL DEFAULT '',
			link TEXT NOT NULL DEFAULT '',
			news TEXT NOT NULL DEFAULT '',
			year TEXT NOT NULL DEFAULT '',
			month TEXT NOT NULL DEFAULT '',
			day TEXT NOT NULL DEFAULT '',
			pub_date TEXT NOT NULL DEFAULT '',
			fetched_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_xkcd_comics_pub_date ON xkcd_comics(pub_date)`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS xkcd_comics_fts USING fts5(
			num UNINDEXED, title, safe_title, alt, transcript,
			tokenize = 'porter unicode61'
		)`,
		`CREATE TABLE IF NOT EXISTS xkcd_meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT ''
		)`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}
