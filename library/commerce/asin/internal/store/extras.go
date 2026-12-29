// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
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
		// Every price point read from GET /history, GET /products/{id} and
		// the product answers of POST /products, PATCH and check, keyed by
		// the moment Amazon was read so repeated reads never duplicate.
		`CREATE TABLE IF NOT EXISTS as_price_points (
			asin TEXT NOT NULL,
			marketplace TEXT NOT NULL,
			checked_at TEXT NOT NULL,
			price REAL,
			in_stock INTEGER,
			seller TEXT,
			coupon TEXT,
			currency TEXT,
			recorded_at TEXT NOT NULL,
			PRIMARY KEY (asin, marketplace, checked_at)
		)`,
		// One row per distinct offers read (fetched_at) of an ASIN.
		`CREATE TABLE IF NOT EXISTS as_offer_snapshots (
			asin TEXT NOT NULL,
			marketplace TEXT NOT NULL,
			fetched_at TEXT NOT NULL,
			currency TEXT,
			amazon_price REAL,
			lowest_new_price REAL,
			lowest_used_price REAL,
			offers TEXT NOT NULL,
			recorded_at TEXT NOT NULL,
			PRIMARY KEY (asin, marketplace, fetched_at)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_as_offer_snapshots_recent ON as_offer_snapshots (asin, marketplace, fetched_at DESC)`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}

// ReplaceProduct stores a whole product answer as the product's new state.
// Unlike UpsertProducts it does not merge with the stored copy: the Asin API
// always returns the full product, and null is a real value there (a cleared
// target_price, a fixed last_error, no current price).
func (s *Store) ReplaceProduct(data json.RawMessage) error {
	obj, err := DecodeJSONObject(data)
	if err != nil {
		return fmt.Errorf("unmarshaling products: %w", err)
	}
	id := ResolveStorageID("products", obj)
	if id == "" {
		return fmt.Errorf("missing id for products")
	}
	storageID := resourceStorageID("products", id, obj)

	s.lockForWrite()
	defer s.unlockAfterWrite()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.upsertGenericResourceTx(tx, "products", storageID, data); err != nil {
		return err
	}
	if err := s.upsertProductsTx(tx, storageID, obj, data); err != nil {
		return err
	}
	return tx.Commit()
}
