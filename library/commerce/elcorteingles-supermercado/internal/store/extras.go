// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.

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
		// eci ledger: product payloads, daily price snapshots, cart/list write events.
		`CREATE TABLE IF NOT EXISTS eci_products (id TEXT PRIMARY KEY, sales_ref TEXT, description TEXT, brand TEXT, price REAL, sale_price REAL, unit_price REAL, unit TEXT, payload TEXT, seen_at TEXT)`,
		`CREATE INDEX IF NOT EXISTS eci_products_ref ON eci_products(sales_ref)`,
		`CREATE TABLE IF NOT EXISTS eci_price_snapshots (product_id TEXT, price REAL, sale_price REAL, seen_at TEXT)`,
		`CREATE INDEX IF NOT EXISTS eci_snap_pid ON eci_price_snapshots(product_id)`,
		`CREATE TABLE IF NOT EXISTS eci_events (product_id TEXT, description TEXT, qty REAL, target TEXT, at TEXT)`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}
