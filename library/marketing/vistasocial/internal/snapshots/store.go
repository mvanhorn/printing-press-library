// Package snapshots retains scoped observations without conflating partial
// pages, changed filters, or departures from a collection with deleted data.
package snapshots

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/store"
)

type Snapshot struct {
	ID         int64            `json:"id"`
	Operation  string           `json:"operation"`
	Scope      map[string]any   `json:"scope"`
	Projection []string         `json:"projection"`
	FetchedAt  time.Time        `json:"fetched_at"`
	Complete   bool             `json:"complete"`
	Rows       []map[string]any `json:"rows"`
	Meta       map[string]any   `json:"meta"`
}

type Store struct{ mirror *store.Store }

// Open shares the generated mirror's schema and filesystem protection. The
// snapshot transaction is committed before generic mirror writes are attempted.
func Open(path string) (*Store, error) {
	m, err := store.Open(path)
	if err != nil {
		return nil, err
	}
	_, err = m.DB().Exec(`CREATE TABLE IF NOT EXISTS vista_snapshots (
		id INTEGER PRIMARY KEY AUTOINCREMENT, operation TEXT NOT NULL,
		scope_json TEXT NOT NULL, projection_json TEXT NOT NULL,
		fetched_at TEXT NOT NULL, complete INTEGER NOT NULL CHECK(complete IN(0,1)),
		rows_json TEXT NOT NULL, meta_json TEXT NOT NULL);
		CREATE INDEX IF NOT EXISTS vista_snapshots_operation ON vista_snapshots(operation,id DESC);`)
	if err != nil {
		return nil, fmt.Errorf("initialize snapshots: %w", errors.Join(err, m.Close()))
	}
	return &Store{mirror: m}, nil
}

// OpenReadOnly never initializes or creates a database.
func OpenReadOnly(path string) (*Store, error) {
	m, err := store.OpenReadOnly(path)
	if err != nil {
		return nil, err
	}
	return &Store{mirror: m}, nil
}

func (s *Store) Close() error { return s.mirror.Close() }

func (s *Store) Save(ctx context.Context, snap Snapshot) (int64, error) {
	if strings.TrimSpace(snap.Operation) == "" {
		return 0, errors.New("snapshot operation is required")
	}
	if snap.FetchedAt.IsZero() {
		return 0, errors.New("snapshot fetched_at is required")
	}
	if err := rejectSecrets(snap.Scope); err != nil {
		return 0, err
	}
	if err := rejectSecrets(snap.Rows); err != nil {
		return 0, err
	}
	if err := rejectSecrets(snap.Meta); err != nil {
		return 0, err
	}
	if snap.Scope == nil {
		snap.Scope = map[string]any{}
	}
	if snap.Meta == nil {
		snap.Meta = map[string]any{}
	}
	if snap.Rows == nil {
		snap.Rows = make([]map[string]any, 0)
	}
	if snap.Projection == nil {
		snap.Projection = make([]string, 0)
	}
	values := make([]string, 0, 4)
	for _, value := range []any{snap.Scope, snap.Projection, snap.Rows, snap.Meta} {
		b, err := json.Marshal(value)
		if err != nil {
			return 0, fmt.Errorf("encode snapshot: %w", err)
		}
		values = append(values, string(b))
	}
	res, err := s.mirror.DB().ExecContext(ctx, `INSERT INTO vista_snapshots(operation,scope_json,projection_json,fetched_at,complete,rows_json,meta_json) VALUES(?,?,?,?,?,?,?)`, snap.Operation, values[0], values[1], snap.FetchedAt.UTC().Format(time.RFC3339Nano), snap.Complete, values[2], values[3])
	if err != nil {
		return 0, fmt.Errorf("save snapshot: %w", err)
	}
	return res.LastInsertId()
}

func (s *Store) List(ctx context.Context, operation string) ([]Snapshot, error) {
	out := make([]Snapshot, 0)
	query := `SELECT id,operation,scope_json,projection_json,fetched_at,complete,rows_json,meta_json FROM vista_snapshots`
	var args []any
	if operation != "" {
		query += ` WHERE operation=?`
		args = append(args, operation)
	}
	query += ` ORDER BY id DESC`
	rows, err := s.mirror.DB().QueryContext(ctx, query, args...)
	if err != nil {
		if strings.Contains(err.Error(), "no such table: vista_snapshots") {
			return out, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		snap, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) Get(ctx context.Context, id int64) (Snapshot, error) {
	if id <= 0 {
		return Snapshot{}, errors.New("snapshot id must be positive")
	}
	snap, err := scanSnapshot(s.mirror.DB().QueryRowContext(ctx, `SELECT id,operation,scope_json,projection_json,fetched_at,complete,rows_json,meta_json FROM vista_snapshots WHERE id=?`, id))
	if err != nil && strings.Contains(err.Error(), "no such table: vista_snapshots") {
		return Snapshot{}, sql.ErrNoRows
	}
	return snap, err
}

type scanner interface{ Scan(...any) error }

func scanSnapshot(row scanner) (Snapshot, error) {
	var s Snapshot
	var scope, projection, at, rows, meta string
	if err := row.Scan(&s.ID, &s.Operation, &scope, &projection, &at, &s.Complete, &rows, &meta); err != nil {
		return s, err
	}
	var err error
	s.FetchedAt, err = time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return s, err
	}
	for _, pair := range []struct {
		text   string
		target any
	}{{scope, &s.Scope}, {projection, &s.Projection}, {rows, &s.Rows}, {meta, &s.Meta}} {
		if err := decode([]byte(pair.text), pair.target); err != nil {
			return s, fmt.Errorf("decode snapshot %d: %w", s.ID, err)
		}
	}
	return s, nil
}

// Mirror stores only rows with a real upstream identity. It never invents IDs
// for report totals or scalar records; those remain available in the snapshot.
func (s *Store) Mirror(ctx context.Context, resource string, snap Snapshot) (int, int, error) {
	stored, skipped := 0, 0
	for _, row := range snap.Rows {
		if err := ctx.Err(); err != nil {
			return stored, skipped, err
		}
		id := StableID(row)
		if id == "" {
			skipped++
			continue
		}
		b, err := json.Marshal(row)
		if err != nil {
			return stored, skipped, err
		}
		if err = s.mirror.Upsert(resource, id, b); err != nil {
			return stored, skipped, fmt.Errorf("mirror %s: %w", resource, err)
		}
		stored++
	}
	// This mirror merges observed rows and never reconciles departures. Even a
	// complete filtered snapshot cannot certify the global resource cache.
	// Exact scope, observation time and completeness remain in vista_snapshots.
	if err := s.mirror.SaveSyncProgress(resource, "snapshot:"+fmt.Sprint(snap.ID), stored); err != nil {
		return stored, skipped, err
	}
	return stored, skipped, nil
}

// StableID uses upstream identity fields only. profile_id is deliberately not a
// fallback: many different publications share the same profile.
func StableID(row map[string]any) string {
	for _, key := range []string{"id", "_id", "device_gid", "queue_id", "inbox_id", "task_id", "project_id", "media_gid", "gid", "publication_id", "user_id", "tag_id", "listener_id", "workflow_id"} {
		if value, ok := row[key]; ok && value != nil {
			switch v := value.(type) {
			case string:
				if v != "" {
					return v
				}
			case json.Number:
				return v.String()
			case float64:
				return fmt.Sprintf("%.0f", v)
			case int:
				return fmt.Sprint(v)
			case int64:
				return fmt.Sprint(v)
			}
		}
	}
	return ""
}

func rejectSecrets(value any) error {
	switch v := value.(type) {
	case map[string]any:
		for k, item := range v {
			switch strings.ToLower(k) {
			case "access_token", "refresh_token", "api_key", "authorization", "client_secret", "password", "cookie":
				return fmt.Errorf("refusing to persist credential field %q in snapshot", k)
			}
			if err := rejectSecrets(item); err != nil {
				return err
			}
		}
	case []map[string]any:
		for _, item := range v {
			if err := rejectSecrets(item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range v {
			if err := rejectSecrets(item); err != nil {
				return err
			}
		}
	}
	return nil
}
