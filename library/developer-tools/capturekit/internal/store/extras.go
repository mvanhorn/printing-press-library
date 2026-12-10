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
		// ck_requests: every CaptureKit API call this CLI made, with the
		// credits it cost. The API has no request log, so this table is the
		// only spend history (spend) and the source of history's call rows.
		`CREATE TABLE IF NOT EXISTS ck_requests (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			at TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL DEFAULT '',
			params_json TEXT NOT NULL DEFAULT '',
			target_url TEXT NOT NULL DEFAULT '',
			host TEXT NOT NULL DEFAULT '',
			status INTEGER NOT NULL DEFAULT 0,
			credits INTEGER NOT NULL DEFAULT 0,
			reused INTEGER NOT NULL DEFAULT 0,
			command TEXT NOT NULL DEFAULT '',
			bytes INTEGER NOT NULL DEFAULT 0,
			content_type TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_ck_requests_at ON ck_requests(at)`,
		`CREATE INDEX IF NOT EXISTS idx_ck_requests_host ON ck_requests(host, at)`,
		// ck_captures: every screenshot or PDF received, keyed by the canonical
		// options hash so shot/matrix/batch can reuse an identical capture and
		// diff can compare a URL with its previous capture. The bytes live in
		// the blob folder beside the database (blob_path).
		`CREATE TABLE IF NOT EXISTS ck_captures (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			at TEXT NOT NULL DEFAULT '',
			url TEXT NOT NULL DEFAULT '',
			host TEXT NOT NULL DEFAULT '',
			options_hash TEXT NOT NULL DEFAULT '',
			options_json TEXT NOT NULL DEFAULT '',
			format TEXT NOT NULL DEFAULT '',
			device TEXT NOT NULL DEFAULT '',
			content_type TEXT NOT NULL DEFAULT '',
			bytes INTEGER NOT NULL DEFAULT 0,
			sha256 TEXT NOT NULL DEFAULT '',
			width INTEGER NOT NULL DEFAULT 0,
			height INTEGER NOT NULL DEFAULT 0,
			blob_path TEXT NOT NULL DEFAULT '',
			command TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_ck_captures_url ON ck_captures(url, at)`,
		`CREATE INDEX IF NOT EXISTS idx_ck_captures_opts ON ck_captures(options_hash, at)`,
		`CREATE INDEX IF NOT EXISTS idx_ck_captures_host ON ck_captures(host, at)`,
		// ck_documents: content and analyze answers per URL over time, for
		// page-diff, markdown, leads and history.
		`CREATE TABLE IF NOT EXISTS ck_documents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			at TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT '',
			url TEXT NOT NULL DEFAULT '',
			host TEXT NOT NULL DEFAULT '',
			options_json TEXT NOT NULL DEFAULT '',
			sha256 TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			summary TEXT NOT NULL DEFAULT '',
			body TEXT NOT NULL DEFAULT '',
			command TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_ck_documents_url ON ck_documents(kind, url, at)`,
		`CREATE INDEX IF NOT EXISTS idx_ck_documents_host ON ck_documents(host, at)`,
		// ck_changes: visual and content changes detected by diff and page-diff.
		`CREATE TABLE IF NOT EXISTS ck_changes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			at TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT '',
			url TEXT NOT NULL DEFAULT '',
			host TEXT NOT NULL DEFAULT '',
			previous_id INTEGER NOT NULL DEFAULT 0,
			current_id INTEGER NOT NULL DEFAULT 0,
			score REAL NOT NULL DEFAULT 0,
			detail_json TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_ck_changes_url ON ck_changes(url, at)`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}
