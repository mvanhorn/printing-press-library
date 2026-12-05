// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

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
		// hunt_jobs: every download job this CLI submitted or polled. The API has
		// no list-jobs endpoint, so this table is the only job history.
		`CREATE TABLE IF NOT EXISTS hunt_jobs (
			id TEXT PRIMARY KEY,
			endpoint TEXT NOT NULL DEFAULT '',
			query TEXT NOT NULL DEFAULT '',
			canonical_url TEXT NOT NULL DEFAULT '',
			args_json TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			progress INTEGER NOT NULL DEFAULT 0,
			success INTEGER,
			response_url TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			channel TEXT NOT NULL DEFAULT '',
			duration REAL NOT NULL DEFAULT 0,
			extractor TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			local_path TEXT NOT NULL DEFAULT '',
			sha256 TEXT NOT NULL DEFAULT '',
			bytes INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL DEFAULT '',
			completed_at TEXT NOT NULL DEFAULT '',
			submitted_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_hunt_jobs_canonical ON hunt_jobs(canonical_url)`,
		`CREATE INDEX IF NOT EXISTS idx_hunt_jobs_status ON hunt_jobs(status)`,
		// hunt_metadata: free media-metadata snapshots, keyed by canonical URL.
		`CREATE TABLE IF NOT EXISTS hunt_metadata (
			canonical_url TEXT PRIMARY KEY,
			query TEXT NOT NULL DEFAULT '',
			available INTEGER NOT NULL DEFAULT 1,
			error TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			channel TEXT NOT NULL DEFAULT '',
			duration REAL NOT NULL DEFAULT 0,
			filesize INTEGER NOT NULL DEFAULT 0,
			filesize_human TEXT NOT NULL DEFAULT '',
			extractor TEXT NOT NULL DEFAULT '',
			upload_date TEXT NOT NULL DEFAULT '',
			raw_json TEXT NOT NULL DEFAULT '',
			fetched_at TEXT NOT NULL DEFAULT ''
		)`,
		// hunt_usage_snapshots: one row per usage read, for spend history and drift.
		`CREATE TABLE IF NOT EXISTS hunt_usage_snapshots (
			taken_at TEXT PRIMARY KEY,
			remaining INTEGER NOT NULL DEFAULT 0,
			total_used INTEGER NOT NULL DEFAULT 0,
			renewal_date TEXT NOT NULL DEFAULT '',
			raw_json TEXT NOT NULL DEFAULT ''
		)`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}
