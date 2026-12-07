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
		// vl_requests: every Veille API call this CLI made, with the credits
		// it cost (0 for free endpoints and for answers reused from vl_checks).
		// The API keeps no per-call log, so this ledger is the only spend
		// history (spend) and the source of preflight's reuse estimate.
		`CREATE TABLE IF NOT EXISTS vl_requests (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			at TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT '',
			input TEXT NOT NULL DEFAULT '',
			status INTEGER NOT NULL DEFAULT 0,
			credits INTEGER NOT NULL DEFAULT 0,
			reused INTEGER NOT NULL DEFAULT 0,
			command TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_vl_requests_at ON vl_requests(at)`,
		// vl_checks: every successful check answer (email, emailq, phone, ip,
		// domain, vat, iban) per normalized input over time. signup, clean,
		// kyb and batch reuse recent answers from here instead of paying
		// again; recheck diffs a new answer with the previous one; asn
		// aggregates the ip rows.
		`CREATE TABLE IF NOT EXISTS vl_checks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			at TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT '',
			input TEXT NOT NULL DEFAULT '',
			options TEXT NOT NULL DEFAULT '',
			score INTEGER NOT NULL DEFAULT -1,
			valid INTEGER NOT NULL DEFAULT -1,
			verdict TEXT NOT NULL DEFAULT '',
			body TEXT NOT NULL DEFAULT '',
			command TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_vl_checks_input ON vl_checks(kind, input, at)`,
		`CREATE INDEX IF NOT EXISTS idx_vl_checks_at ON vl_checks(kind, at)`,
		// vl_changes: differences recheck found between two answers for the
		// same input.
		`CREATE TABLE IF NOT EXISTS vl_changes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			at TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT '',
			input TEXT NOT NULL DEFAULT '',
			previous_id INTEGER NOT NULL DEFAULT 0,
			current_id INTEGER NOT NULL DEFAULT 0,
			changes_json TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_vl_changes_input ON vl_changes(kind, input, at)`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}
