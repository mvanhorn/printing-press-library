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
		// piloterr_requests: every Piloterr API call this CLI made, with the
		// credits it cost. Piloterr has no request-log endpoint, so this table
		// is the only spend history and the cache the workflow commands reuse.
		`CREATE TABLE IF NOT EXISTS piloterr_requests (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			at TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL DEFAULT '',
			params_json TEXT NOT NULL DEFAULT '',
			request_key TEXT NOT NULL DEFAULT '',
			status INTEGER NOT NULL DEFAULT 0,
			credits INTEGER NOT NULL DEFAULT 0,
			cache_hit INTEGER NOT NULL DEFAULT 0,
			command TEXT NOT NULL DEFAULT '',
			bytes INTEGER NOT NULL DEFAULT 0,
			body TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_piloterr_requests_key ON piloterr_requests(request_key, at)`,
		`CREATE INDEX IF NOT EXISTS idx_piloterr_requests_at ON piloterr_requests(at)`,
		// piloterr_serp_snapshots: ranked organic results per query, country,
		// language and location, for serp track diffs.
		`CREATE TABLE IF NOT EXISTS piloterr_serp_snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			snapshot_key TEXT NOT NULL DEFAULT '',
			query TEXT NOT NULL DEFAULT '',
			gl TEXT NOT NULL DEFAULT '',
			hl TEXT NOT NULL DEFAULT '',
			location TEXT NOT NULL DEFAULT '',
			taken_at TEXT NOT NULL DEFAULT '',
			results_json TEXT NOT NULL DEFAULT '[]'
		)`,
		`CREATE INDEX IF NOT EXISTS idx_piloterr_serp_key ON piloterr_serp_snapshots(snapshot_key, taken_at)`,
		// piloterr_price_snapshots: product price, seller and stock per run,
		// for price track diffs and history.
		`CREATE TABLE IF NOT EXISTS piloterr_price_snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			product_key TEXT NOT NULL DEFAULT '',
			retailer TEXT NOT NULL DEFAULT '',
			input TEXT NOT NULL DEFAULT '',
			taken_at TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			price REAL,
			currency TEXT NOT NULL DEFAULT '',
			seller TEXT NOT NULL DEFAULT '',
			availability TEXT NOT NULL DEFAULT '',
			rating REAL,
			reviews INTEGER,
			offers INTEGER,
			lowest_offer REAL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_piloterr_price_key ON piloterr_price_snapshots(product_key, taken_at)`,
		// piloterr_companies: merged enrichment profile per domain.
		`CREATE TABLE IF NOT EXISTS piloterr_companies (
			domain TEXT PRIMARY KEY,
			profile_json TEXT NOT NULL DEFAULT '{}',
			credits INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL DEFAULT ''
		)`,
		// Piloterr multiplied its credit unit by 100 in December 2026. Rows
		// written before that hold the old unit, so convert them or history
		// --credits adds the two units together. One call cost 1 to 3 old
		// credits and costs 100 or more now, so the value tells the units
		// apart and a converted row never matches again.
		`UPDATE piloterr_requests SET credits = credits * 100 WHERE credits BETWEEN 1 AND 3`,
		// A profile's total is a sum over its enrich runs, 7 old credits each
		// at most; every new-unit total is 100 or more.
		`UPDATE piloterr_companies SET credits = credits * 100 WHERE credits BETWEEN 1 AND 99`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}
