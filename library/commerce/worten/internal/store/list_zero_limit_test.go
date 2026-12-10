// Copyright 2026 Alexandre Santos and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

// TestStoreListZeroLimitReturnsAllRows guards PATCH(store-list-zero-unbounded).
// resolveLocal (and analytics --group-by, where present) call
// List(resourceType, 0) meaning "every synced row", but the old store replaced
// a non-positive limit with 200 and silently truncated local reads. Store more
// rows than the old cap and check that 0 and -1 return all of them while a
// positive limit still pages.
func TestStoreListZeroLimitReturnsAllRows(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	const resourceType = "list-limit-probe"
	const total = 250
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("row-%03d", i)
		data := json.RawMessage(fmt.Sprintf(`{"id":%q,"name":"row %d"}`, id, i))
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
			t.Fatalf("List(limit=%d) returned %d rows, want %d (non-positive limit must return every row)", limit, len(rows), total)
		}
	}

	rows, err := s.List(resourceType, 50)
	if err != nil {
		t.Fatalf("List(limit=50): %v", err)
	}
	if len(rows) != 50 {
		t.Fatalf("List(limit=50) returned %d rows, want 50 (positive limit must still cap)", len(rows))
	}
}
