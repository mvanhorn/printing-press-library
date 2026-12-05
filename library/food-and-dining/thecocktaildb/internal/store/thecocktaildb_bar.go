// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// BarItem is one ingredient the user has on hand.
type BarItem struct {
	Name    string `json:"name"`
	AddedAt string `json:"added_at"`
}

func (s *Store) ensureBarTable(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS bar_items (
		norm TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		added_at TEXT NOT NULL
	)`)
	if err != nil {
		return fmt.Errorf("creating bar_items table: %w", err)
	}
	return nil
}

func normBarName(name string) string {
	name = strings.ToLower(strings.ReplaceAll(name, "_", " "))
	return strings.Join(strings.Fields(name), " ")
}

// AddBarItems records ingredients in the local bar inventory. Returns the
// number of names that were new.
func (s *Store) AddBarItems(ctx context.Context, names []string) (int, error) {
	if err := s.ensureBarTable(ctx); err != nil {
		return 0, err
	}
	s.lockForWrite()
	defer s.unlockAfterWrite()
	added := 0
	now := time.Now().UTC().Format(time.RFC3339)
	for _, n := range names {
		norm := normBarName(n)
		if norm == "" {
			continue
		}
		res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO bar_items (norm, name, added_at) VALUES (?, ?, ?)`, norm, strings.TrimSpace(n), now)
		if err != nil {
			return added, fmt.Errorf("adding %q: %w", n, err)
		}
		if c, _ := res.RowsAffected(); c > 0 {
			added++
		}
	}
	return added, nil
}

// RemoveBarItems deletes ingredients from the bar. Returns the number removed.
func (s *Store) RemoveBarItems(ctx context.Context, names []string) (int, error) {
	if err := s.ensureBarTable(ctx); err != nil {
		return 0, err
	}
	s.lockForWrite()
	defer s.unlockAfterWrite()
	removed := 0
	for _, n := range names {
		res, err := s.db.ExecContext(ctx, `DELETE FROM bar_items WHERE norm = ?`, normBarName(n))
		if err != nil {
			return removed, fmt.Errorf("removing %q: %w", n, err)
		}
		if c, _ := res.RowsAffected(); c > 0 {
			removed++
		}
	}
	return removed, nil
}

// ListBarItems returns the bar inventory sorted by name.
func (s *Store) ListBarItems(ctx context.Context) ([]BarItem, error) {
	if err := s.ensureBarTable(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT name, added_at FROM bar_items ORDER BY norm`)
	if err != nil {
		return nil, fmt.Errorf("listing bar: %w", err)
	}
	defer rows.Close()
	items := make([]BarItem, 0)
	for rows.Next() {
		var it BarItem
		if err := rows.Scan(&it.Name, &it.AddedAt); err != nil {
			return nil, fmt.Errorf("scanning bar item: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ListResourceData returns the raw JSON of every stored row of resourceType.
func (s *Store) ListResourceData(ctx context.Context, resourceType string) ([][]byte, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT data FROM resources WHERE resource_type = ? ORDER BY updated_at, rowid`, resourceType)
	if err != nil {
		return nil, fmt.Errorf("listing %s: %w", resourceType, err)
	}
	defer rows.Close()
	out := make([][]byte, 0)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, fmt.Errorf("scanning %s row: %w", resourceType, err)
		}
		out = append(out, data)
	}
	return out, rows.Err()
}

// PruneResourcesBefore deletes rows of one resource type last written before
// cutoff (RFC3339, UTC), together with their search-index and typed-table rows,
// in one transaction. A complete catalog sweep upserts the new rows first and
// prunes afterwards, so a failed or interrupted refresh never loses the old
// catalog.
func (s *Store) PruneResourcesBefore(ctx context.Context, resourceType, cutoff string) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("starting prune of %s: %w", resourceType, err)
	}
	defer tx.Rollback()
	n, err := pruneResourcesBeforeTx(ctx, tx, resourceType, cutoff)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("committing prune of %s: %w", resourceType, err)
	}
	return n, nil
}

func pruneResourcesBeforeTx(ctx context.Context, tx *sql.Tx, resourceType, cutoff string) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM resources WHERE resource_type = ? AND updated_at < ?`, resourceType, cutoff)
	if err != nil {
		return 0, fmt.Errorf("listing stale %s: %w", resourceType, err)
	}
	stale := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scanning stale %s: %w", resourceType, err)
		}
		stale = append(stale, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	typedTable := map[string]string{"drinks": "drinks", "ingredients": "ingredients", "lists": "lists"}[resourceType]
	for _, id := range stale {
		if _, err := tx.ExecContext(ctx, `DELETE FROM resources WHERE resource_type = ? AND id = ?`, resourceType, id); err != nil {
			return 0, fmt.Errorf("pruning %s/%s: %w", resourceType, id, err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM resources_fts WHERE rowid = ?`, ftsRowID(resourceType, id)); err != nil {
			return 0, fmt.Errorf("pruning search index for %s/%s: %w", resourceType, id, err)
		}
		if typedTable != "" {
			// Table name comes from the fixed map above, never from input.
			if _, err := tx.ExecContext(ctx, `DELETE FROM "`+typedTable+`" WHERE id = ?`, id); err != nil && !strings.Contains(err.Error(), "no such table") {
				return 0, fmt.Errorf("pruning typed %s/%s: %w", resourceType, id, err)
			}
		}
	}
	return len(stale), nil
}

// CompleteCatalogSweep finishes a first-letter sweep in one transaction: it
// prunes rows not rewritten since cutoff (the sweep start) and clears the
// pending-letter and sweep-start markers, so either everything is applied or
// the store keeps its previous state.
func (s *Store) CompleteCatalogSweep(ctx context.Context, resourceType, cutoff string) (int, error) {
	if _, err := s.db.ExecContext(ctx, catalogMetaDDL); err != nil {
		return 0, fmt.Errorf("creating catalog_meta: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("starting sweep completion: %w", err)
	}
	defer tx.Rollback()
	n, err := pruneResourcesBeforeTx(ctx, tx, resourceType, cutoff)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM catalog_meta WHERE key IN ('pending_letters', 'sweep_started')`); err != nil {
		return 0, fmt.Errorf("clearing sweep markers: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("committing sweep completion: %w", err)
	}
	return n, nil
}

const catalogMetaDDL = `CREATE TABLE IF NOT EXISTS catalog_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`

// CatalogMeta reads one catalog bookkeeping value ("" when unset).
func (s *Store) CatalogMeta(ctx context.Context, key string) (string, error) {
	if _, err := s.db.ExecContext(ctx, catalogMetaDDL); err != nil {
		return "", fmt.Errorf("creating catalog_meta: %w", err)
	}
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM catalog_meta WHERE key = ?`, key).Scan(&v)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("reading catalog %s: %w", key, err)
	}
	return v, nil
}

// SetCatalogMeta stores one catalog bookkeeping value; "" deletes it.
func (s *Store) SetCatalogMeta(ctx context.Context, key, value string) error {
	if _, err := s.db.ExecContext(ctx, catalogMetaDDL); err != nil {
		return fmt.Errorf("creating catalog_meta: %w", err)
	}
	if value == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM catalog_meta WHERE key = ?`, key)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO catalog_meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// CatalogPending returns the first letters whose last catalog fetch failed and
// still need a retry.
func (s *Store) CatalogPending(ctx context.Context) (string, error) {
	return s.CatalogMeta(ctx, "pending_letters")
}

// SetCatalogPending records the letters still to retry; "" clears it.
func (s *Store) SetCatalogPending(ctx context.Context, letters string) error {
	return s.SetCatalogMeta(ctx, "pending_letters", letters)
}

// CatalogSweepStarted returns the start time (RFC3339) of a complete sweep
// that ended with pending letters, or "" when no sweep is unfinished.
func (s *Store) CatalogSweepStarted(ctx context.Context) (string, error) {
	return s.CatalogMeta(ctx, "sweep_started")
}

// SetCatalogSweepStarted records the start of a complete sweep that still has
// pending letters, so the retry that finishes it can prune like a full sweep.
func (s *Store) SetCatalogSweepStarted(ctx context.Context, cutoff string) error {
	return s.SetCatalogMeta(ctx, "sweep_started", cutoff)
}
