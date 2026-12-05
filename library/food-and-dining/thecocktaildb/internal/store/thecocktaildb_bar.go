// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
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

// ClearResourceType deletes every stored row of one resource type. Used before
// a complete catalog sweep so edited upstream records do not leave stale copies.
func (s *Store) ClearResourceType(ctx context.Context, resourceType string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM resources WHERE resource_type = ?`, resourceType); err != nil {
		return fmt.Errorf("clearing %s: %w", resourceType, err)
	}
	return nil
}
