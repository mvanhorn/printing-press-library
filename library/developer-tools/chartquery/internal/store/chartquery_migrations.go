// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"fmt"
)

// chartQueryMigrations are the hand-written ChartQuery tables. They live in
// their own file (not the generated migration slice) and are created lazily
// by EnsureChartQueryTables, so regeneration never drops them.
var chartQueryMigrations = []string{
	// cq_ledger: every billable ChartQuery call this CLI made (typed endpoint
	// commands, novel commands and MCP tools) plus renders served from the
	// local store (reused=1, credits=0) and free public re-renders (refill).
	// The API keeps no per-call log, so this is the only spend history.
	`CREATE TABLE IF NOT EXISTS cq_ledger (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		at TEXT NOT NULL DEFAULT '',
		endpoint TEXT NOT NULL DEFAULT '',
		method TEXT NOT NULL DEFAULT '',
		kind TEXT NOT NULL DEFAULT '',
		credits INTEGER NOT NULL DEFAULT 0,
		reused INTEGER NOT NULL DEFAULT 0,
		command TEXT NOT NULL DEFAULT '',
		status INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_cq_ledger_at ON cq_ledger(at)`,
	// cq_renders: every image received, keyed by the canonical request hash
	// (method, path, query and sorted JSON body), so an identical request is
	// answered from the blob folder beside the database for 0 credits.
	`CREATE TABLE IF NOT EXISTS cq_renders (
		hash TEXT PRIMARY KEY,
		kind TEXT NOT NULL DEFAULT '',
		request_json TEXT NOT NULL DEFAULT '',
		format TEXT NOT NULL DEFAULT '',
		path TEXT NOT NULL DEFAULT '',
		sha256 TEXT NOT NULL DEFAULT '',
		bytes INTEGER NOT NULL DEFAULT 0,
		credits INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL DEFAULT ''
	)`,
	// cq_shares: every share=true answer (id and links), with its expiry; the
	// API has no endpoint that lists shares.
	`CREATE TABLE IF NOT EXISTS cq_shares (
		id TEXT PRIMARY KEY,
		kind TEXT NOT NULL DEFAULT '',
		view_url TEXT NOT NULL DEFAULT '',
		render_url TEXT NOT NULL DEFAULT '',
		embed_url TEXT NOT NULL DEFAULT '',
		request_hash TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		expires_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS idx_cq_shares_created ON cq_shares(kind, created_at)`,
	// cq_build: the source hash of every diagram file the build command
	// rendered, per output format, so a re-run renders only changed sources.
	`CREATE TABLE IF NOT EXISTS cq_build (
		source_path TEXT NOT NULL,
		format TEXT NOT NULL,
		source_sha TEXT NOT NULL DEFAULT '',
		engine TEXT NOT NULL DEFAULT '',
		output_path TEXT NOT NULL DEFAULT '',
		rendered_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (source_path, format)
	)`,
}

// EnsureChartQueryTables creates the ChartQuery tables when they are
// missing. It is idempotent and cheap, and is called once per opened store.
func (s *Store) EnsureChartQueryTables(ctx context.Context) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	for _, m := range chartQueryMigrations {
		if _, err := s.db.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("chartquery migration failed: %w", err)
		}
	}
	return nil
}
