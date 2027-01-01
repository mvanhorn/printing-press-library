// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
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

// CatalogGenKey is the field each catalog row carries with the sweep
// generation that wrote it. Rows without it (live lookups, older versions)
// count as generation 0.
const CatalogGenKey = "_ppCatalogGen"

// CatalogCommitMode says how CommitCatalog treats the fetched letters.
type CatalogCommitMode int

const (
	// CatalogNewSweep starts a new generation covering every catalog letter;
	// the letters that failed become that generation's pending letters.
	CatalogNewSweep CatalogCommitMode = iota
	// CatalogRetry finishes letters of the generation it was started for. If
	// another sweep started a newer generation meanwhile, it writes nothing.
	CatalogRetry
	// CatalogSample stores a sampled subset of letters (dogfood) under the
	// current generation without touching pending letters or pruning.
	CatalogSample
)

// CatalogCommit is one catalog write: the drinks fetched for some letters.
type CatalogCommit struct {
	Mode   CatalogCommitMode
	Gen    int64             // CatalogRetry: the generation the retry was started for
	Done   string            // letters fetched successfully
	Failed string            // letters that failed (CatalogNewSweep: become pending)
	Items  []json.RawMessage // drinks fetched for Done
}

// CatalogCommitResult reports what CommitCatalog applied.
type CatalogCommitResult struct {
	Gen        int64  // generation the rows were written under
	Stored     int    // rows written
	Pending    string // letters still pending for Gen after this commit
	Completed  bool   // every letter of Gen is in; older rows were pruned
	Pruned     int    // rows of older generations removed
	Superseded bool   // a newer generation exists; nothing was written
}

// CatalogSweepState returns the active catalog generation and its pending
// letters (0 and "" before the first sweep).
func (s *Store) CatalogSweepState(ctx context.Context) (int64, string, error) {
	if _, err := s.db.ExecContext(ctx, catalogMetaDDL); err != nil {
		return 0, "", fmt.Errorf("creating catalog_meta: %w", err)
	}
	return readCatalogState(ctx, s.db)
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func readCatalogState(ctx context.Context, q queryRower) (int64, string, error) {
	var gen int64
	var pending string
	for key, dst := range map[string]any{"active_gen": &gen, "pending_letters": &pending} {
		err := q.QueryRowContext(ctx, `SELECT value FROM catalog_meta WHERE key = ?`, key).Scan(dst)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, "", fmt.Errorf("reading catalog %s: %w", key, err)
		}
	}
	return gen, pending, nil
}

// CommitCatalog applies one catalog write as a single exclusive transaction.
// The write DSN opens transactions with BEGIN IMMEDIATE, so every catalog
// writer (full sweep, pending retry, catalog refresh) in every process is
// serialized here: the generation check, the tagged upserts, the pending
// letters, the prune of older generations, and the sync state all commit
// together or not at all. Fetching happens before this call, outside the lock.
func (s *Store) CommitCatalog(ctx context.Context, resourceType string, c CatalogCommit) (CatalogCommitResult, error) {
	var res CatalogCommitResult
	s.lockForWrite()
	defer s.unlockAfterWrite()
	if _, err := s.db.ExecContext(ctx, catalogMetaDDL); err != nil {
		return res, fmt.Errorf("creating catalog_meta: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, fmt.Errorf("starting catalog write: %w", err)
	}
	defer tx.Rollback()

	active, pending, err := readCatalogState(ctx, tx)
	if err != nil {
		return res, err
	}
	switch c.Mode {
	case CatalogNewSweep:
		res.Gen = active + 1
		res.Pending = c.Failed
	case CatalogRetry:
		if c.Gen != active {
			res.Gen, res.Pending, res.Superseded = active, pending, true
			return res, nil
		}
		res.Gen = active
		res.Pending = removeLetters(pending, c.Done)
	case CatalogSample:
		res.Gen = active
		res.Pending = pending
	}

	for i, item := range c.Items {
		ok, err := s.upsertCatalogItemTx(tx, resourceType, item, res.Gen, i)
		if err != nil {
			return res, err
		}
		if ok {
			res.Stored++
		}
	}
	if c.Mode == CatalogSample {
		return res, commitCatalogTx(tx)
	}
	for key, value := range map[string]string{"active_gen": fmt.Sprint(res.Gen), "pending_letters": res.Pending} {
		if err := setCatalogMetaTx(ctx, tx, key, value); err != nil {
			return res, err
		}
	}
	if res.Pending == "" {
		if res.Pruned, err = pruneOlderGenerationsTx(ctx, tx, resourceType, res.Gen); err != nil {
			return res, err
		}
		var total int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM resources WHERE resource_type = ?`, resourceType).Scan(&total); err != nil {
			return res, fmt.Errorf("counting %s: %w", resourceType, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO sync_state (resource_type, last_cursor, last_synced_at, total_count, last_attempt_complete)
			 VALUES (?, '', ?, ?, 1)
			 ON CONFLICT(resource_type) DO UPDATE SET last_cursor = excluded.last_cursor,
			 last_synced_at = excluded.last_synced_at, total_count = excluded.total_count,
			 last_attempt_complete = 1`,
			resourceType, time.Now().UTC().Format(time.RFC3339), total); err != nil {
			return res, fmt.Errorf("saving sync state: %w", err)
		}
		res.Completed = true
	}
	return res, commitCatalogTx(tx)
}

func commitCatalogTx(tx *sql.Tx) error {
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing catalog write: %w", err)
	}
	return nil
}

// upsertCatalogItemTx stores one drink tagged with gen, mirroring
// UpsertBatchDetailed's id resolution and typed-table write.
func (s *Store) upsertCatalogItemTx(tx *sql.Tx, resourceType string, item json.RawMessage, gen int64, i int) (bool, error) {
	obj, err := DecodeJSONObject(item)
	if err != nil {
		return false, nil
	}
	obj[CatalogGenKey] = gen
	tagged, err := json.Marshal(obj)
	if err != nil {
		return false, fmt.Errorf("tagging %s item: %w", resourceType, err)
	}
	item = tagged
	id := ExtractResourceID(resourceType, obj)
	if id == "" {
		id = ResolveStorageID(resourceType, obj)
	}
	if id == "" {
		return false, nil
	}
	// Catalog items are full search.php records, so they replace the stored
	// row outright: a field the API cleared (an ingredient or measure set to
	// null) must not survive the refresh. The keep-richer merge stays on the
	// partial-lookup write paths (filter results, single lookups).
	storageID := resourceStorageID(resourceType, id, obj)
	if err := s.upsertGenericResourceTx(tx, resourceType, storageID, item); err != nil {
		return false, fmt.Errorf("upserting %s/%s: %w", resourceType, storageID, err)
	}
	if resourceType != "drinks" {
		return true, nil
	}
	savepoint := fmt.Sprintf("pp_catalog_%d", i)
	if _, err := tx.Exec("SAVEPOINT " + savepoint); err != nil {
		return false, fmt.Errorf("savepoint for %s/%s: %w", resourceType, storageID, err)
	}
	if err := s.upsertDrinksTx(tx, storageID, obj, item); err != nil {
		// The typed table is a query convenience; keep the generic row.
		if _, rbErr := tx.Exec("ROLLBACK TO SAVEPOINT " + savepoint); rbErr != nil {
			return false, fmt.Errorf("rollback to savepoint for %s/%s: %w", resourceType, storageID, rbErr)
		}
	}
	if _, err := tx.Exec("RELEASE SAVEPOINT " + savepoint); err != nil {
		return false, fmt.Errorf("release savepoint for %s/%s: %w", resourceType, storageID, err)
	}
	return true, nil
}

// pruneOlderGenerationsTx deletes rows written by a generation older than gen
// (untagged rows count as 0), with their search-index and typed-table rows.
func pruneOlderGenerationsTx(ctx context.Context, tx *sql.Tx, resourceType string, gen int64) (int, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT id FROM resources WHERE resource_type = ? AND COALESCE(CAST(json_extract(data, '$.`+CatalogGenKey+`') AS INTEGER), 0) < ?`,
		resourceType, gen)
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

// removeLetters returns pending without the letters in done.
func removeLetters(pending, done string) string {
	var b strings.Builder
	for _, l := range pending {
		if !strings.ContainsRune(done, l) {
			b.WriteRune(l)
		}
	}
	return b.String()
}

const catalogMetaDDL = `CREATE TABLE IF NOT EXISTS catalog_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`

func setCatalogMetaTx(ctx context.Context, tx *sql.Tx, key, value string) error {
	var err error
	if value == "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM catalog_meta WHERE key = ?`, key)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO catalog_meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	}
	if err != nil {
		return fmt.Errorf("saving catalog %s: %w", key, err)
	}
	return nil
}

// CatalogPending returns the first letters of the active generation whose
// fetch failed and still need a retry.
func (s *Store) CatalogPending(ctx context.Context) (string, error) {
	_, pending, err := s.CatalogSweepState(ctx)
	return pending, err
}
