// Copyright 2026 Giuliano Giacaglia and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

// PATCH(store-list-zero-unbounded): List(rt, 0) is what resolveLocal
// (--data-source local and the offline fallback) and analytics --group-by
// call for "every synced row". The old store body turned a non-positive limit
// into LIMIT 200, so those paths silently stopped at the 200 most recently
// updated rows. Store more than 200 rows and check that a non-positive limit
// returns all of them while a positive limit still caps.
func TestListZeroLimitReturnsAllRows(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	const resourceType = "list-zero-limit-probe"
	const total = 250
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("row-%03d", i)
		data := json.RawMessage(fmt.Sprintf(`{"id":%q,"n":%d}`, id, i))
		if err := s.Upsert(resourceType, id, data); err != nil {
			t.Fatalf("Upsert(%s): %v", id, err)
		}
	}

	for _, limit := range []int{0, -1} {
		rows, err := s.List(resourceType, limit)
		if err != nil {
			t.Fatalf("List(limit=%d): %v", limit, err)
		}
		if len(rows) != total {
			t.Fatalf("List(limit=%d) returned %d rows, want %d (a non-positive limit must return every row, not a 200-row page)", limit, len(rows), total)
		}
	}

	rows, err := s.List(resourceType, 50)
	if err != nil {
		t.Fatalf("List(limit=50): %v", err)
	}
	if len(rows) != 50 {
		t.Fatalf("List(limit=50) returned %d rows, want 50 (a positive limit must still cap)", len(rows))
	}
}
