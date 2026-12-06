// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// ReplaceMealsMirror stores a meals sync and its sync_state row in one
// transaction. When replace is true the existing meal rows are deleted first,
// inside the same transaction, so a failed refresh rolls back and leaves the
// previous mirror intact and readers never see a half-written catalog.
// complete records whether every letter of the walk succeeded; a partial walk
// is stamped last_attempt_complete = 0 so readers keep warning that the
// mirror may be missing meals. The returned count is the number of meal rows
// in the mirror after the write.
func (s *Store) ReplaceMealsMirror(ctx context.Context, meals []json.RawMessage, replace, complete bool) (int, error) {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if replace {
		if _, err := tx.ExecContext(ctx, `DELETE FROM meals`); err != nil {
			return 0, fmt.Errorf("clearing meals mirror: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM resources WHERE resource_type = 'meals'`); err != nil {
			return 0, fmt.Errorf("clearing meals mirror: %w", err)
		}
	}
	for _, data := range meals {
		obj, err := DecodeJSONObject(data)
		if err != nil {
			return 0, fmt.Errorf("unmarshaling meals: %w", err)
		}
		id := ResolveStorageID("meals", obj)
		if id == "" {
			return 0, fmt.Errorf("missing id for meals")
		}
		storageID := resourceStorageID("meals", id, obj)
		data = s.mergeIncomingResourceData(tx, "meals", storageID, data)
		if merged, err := DecodeJSONObject(data); err == nil {
			obj = merged
		}
		if err := s.upsertGenericResourceTx(tx, "meals", storageID, data); err != nil {
			return 0, fmt.Errorf("storing meal: %w", err)
		}
		if err := s.upsertMealsTx(tx, storageID, obj, data); err != nil {
			return 0, fmt.Errorf("storing meal: %w", err)
		}
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM meals`).Scan(&count); err != nil {
		return 0, fmt.Errorf("counting meals mirror: %w", err)
	}
	completeFlag := 0
	if complete {
		completeFlag = 1
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO sync_state (resource_type, last_cursor, last_synced_at, total_count, last_attempt_complete)
		 VALUES ('meals', '', ?, ?, ?)
		 ON CONFLICT(resource_type) DO UPDATE SET last_cursor = excluded.last_cursor,
		 last_synced_at = excluded.last_synced_at, total_count = excluded.total_count,
		 last_attempt_complete = excluded.last_attempt_complete`,
		time.Now().UTC().Format(time.RFC3339), count, completeFlag,
	); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}
