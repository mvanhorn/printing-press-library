// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import "encoding/json"

// ResourceRow is one row to store: its ID and the API's full JSON for it.
type ResourceRow struct {
	ID   string
	Data json.RawMessage
}

// ReplaceResources stores each row as the whole new copy, with its search
// entry, in one transaction. Upsert merges and keeps old values where the new
// copy has null, but in TheSportsDB a null means cleared (a removed score or a
// kickoff now to be decided). If any row fails, no row changes.
func (s *Store) ReplaceResources(resourceType string, rows []ResourceRow) error {
	if len(rows) == 0 {
		return nil
	}
	s.lockForWrite()
	defer s.unlockAfterWrite()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range rows {
		if err := s.upsertGenericResourceTx(tx, resourceType, r.ID, r.Data); err != nil {
			return err
		}
	}
	return tx.Commit()
}
