// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"
)

// The CLI's own bookkeeping (credit snapshots, the cached model catalog,
// media listing times, status history, handoff events, store markers) lives
// in its own table, flow_internal, not in the generic resources table: rows
// there are indexed for `search` and shown by generic listings, and this
// data is not Flow content. Older versions wrote it to resources; readers
// still see those rows, and the first writable open moves them (and drops
// their search-index rows).

const flowInternalTableSQL = `CREATE TABLE IF NOT EXISTS flow_internal (
	kind TEXT NOT NULL,
	id TEXT NOT NULL,
	data TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY (kind, id)
)`

// flowInternalTypes are the bookkeeping kinds; none of them is Flow data.
var flowInternalTypes = []string{
	creditSnapshotType, mediaHistoryType, mediaListingType,
	catalogSnapshotType, handoffEventType, flowStoreMetaType,
}

// isFlowInternalType reports a bookkeeping kind.
func isFlowInternalType(t string) bool {
	for _, k := range flowInternalTypes {
		if k == t {
			return true
		}
	}
	return false
}

type sqlExecer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// kvPutTx writes one bookkeeping row through ex (a DB or a transaction).
func kvPutTx(ex sqlExecer, kind, id string, data []byte) error {
	if _, err := ex.Exec(flowInternalTableSQL); err != nil {
		return err
	}
	_, err := ex.Exec(`INSERT INTO flow_internal (kind, id, data, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(kind, id) DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at`,
		kind, id, string(data), time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

// kvPut writes one bookkeeping row.
func kvPut(s *store.Store, kind, id string, data []byte) error {
	return kvPutTx(s.DB(), kind, id, data)
}

// errKVNotFound is kvGet's answer for a missing row.
var errKVNotFound = errors.New("not found")

// kvGet reads one bookkeeping row (flow_internal first, then a row an older
// version left in resources).
func kvGet(s *store.Store, kind, id string) (json.RawMessage, error) {
	var data string
	err := s.DB().QueryRow(`SELECT data FROM flow_internal WHERE kind = ? AND id = ?`, kind, id).Scan(&data)
	if err == nil {
		return json.RawMessage(data), nil
	}
	if !errors.Is(err, sql.ErrNoRows) && !missingTable(err) {
		return nil, err
	}
	if legacy, lerr := s.Get(kind, id); lerr == nil {
		return legacy, nil
	}
	return nil, errKVNotFound
}

// kvScan calls fn for every bookkeeping row of kind; fn returns false to
// stop. Rows in flow_internal win over legacy resources rows with the same
// id.
func kvScan(s *store.Store, kind string, fn func(id string, data json.RawMessage) bool) error {
	seen := map[string]bool{}
	rows, err := s.DB().Query(`SELECT id, data FROM flow_internal WHERE kind = ? ORDER BY id`, kind)
	switch {
	case missingTable(err):
	case err != nil:
		return err
	default:
		stopped := false
		for rows.Next() {
			var id, data string
			if err := rows.Scan(&id, &data); err != nil {
				rows.Close()
				return err
			}
			seen[id] = true
			if !fn(id, json.RawMessage(data)) {
				stopped = true
				break
			}
		}
		rows.Close()
		if stopped {
			return nil
		}
	}
	err = s.ListScan(kind, func(id string, data json.RawMessage) bool {
		if seen[id] {
			return true
		}
		return fn(id, data)
	})
	if missingTable(err) {
		return nil
	}
	return err
}

// moveLegacyInternalRows moves bookkeeping rows an older version wrote to
// resources into flow_internal and removes them, and their search-index
// rows, from resources. One transaction; a no-op once nothing is left.
func moveLegacyInternalRows(s *store.Store) error {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(flowInternalTypes)), ",")
	args := make([]any, len(flowInternalTypes))
	for i, k := range flowInternalTypes {
		args[i] = k
	}
	var one int
	err := s.DB().QueryRow(`SELECT 1 FROM resources WHERE resource_type IN (`+ph+`) LIMIT 1`, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) || missingTable(err) {
		return nil
	}
	if err != nil {
		return err
	}
	tx, err := s.DB().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(flowInternalTableSQL); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO flow_internal (kind, id, data, updated_at)
		SELECT resource_type, id, data, COALESCE(updated_at, synced_at, '') FROM resources WHERE resource_type IN (`+ph+`)
		ON CONFLICT(kind, id) DO NOTHING`, args...); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM resources_fts WHERE rowid IN (SELECT rowid FROM resources_fts WHERE resource_type IN (`+ph+`))`, args...); err != nil && !missingTable(err) {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM resources WHERE resource_type IN (`+ph+`)`, args...); err != nil {
		return err
	}
	return tx.Commit()
}
