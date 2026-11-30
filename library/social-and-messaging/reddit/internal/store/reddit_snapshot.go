// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: mod-sync replaces one subreddit's current-state snapshot
// (modqueue, ban roster) so resolved items and lifted bans leave the mirror.

package store

import (
	"encoding/json"
	"fmt"
	"os"
)

// SnapshotRow is one record of a subreddit snapshot.
type SnapshotRow struct {
	ID   string
	Data json.RawMessage
}

// ReplaceSubredditSnapshot atomically deletes every resourceType row whose
// data.subreddit matches sub (case-insensitive) and writes rows in its place.
// Rows for other subreddits are untouched. Callers must pass a complete fetch.
func (s *Store) ReplaceSubredditSnapshot(resourceType, sub string, rows []SnapshotRow) error {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stale, err := tx.Query(
		`SELECT id FROM resources WHERE resource_type = ? AND lower(json_extract(data, '$.subreddit')) = lower(?)`,
		resourceType, sub,
	)
	if err != nil {
		return fmt.Errorf("listing %s snapshot for %s: %w", resourceType, sub, err)
	}
	var ids []string
	for stale.Next() {
		var id string
		if err := stale.Scan(&id); err != nil {
			stale.Close()
			return err
		}
		ids = append(ids, id)
	}
	stale.Close()
	if err := stale.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.Exec(`DELETE FROM resources WHERE resource_type = ? AND id = ?`, resourceType, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM resources_fts WHERE rowid = ?`, ftsRowID(resourceType, id)); err != nil {
			fmt.Fprintf(os.Stderr, "warning: FTS index cleanup failed: %v\n", err)
		}
	}
	for _, r := range rows {
		if err := s.upsertGenericResourceTx(tx, resourceType, r.ID, r.Data); err != nil {
			return err
		}
	}
	return tx.Commit()
}
