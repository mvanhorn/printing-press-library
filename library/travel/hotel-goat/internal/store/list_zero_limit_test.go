// Copyright 2026 kothari-nikunj and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

// TestListZeroLimitReturnsAllRows pins the List limit contract that
// resolveLocal and the other `List(resourceType, 0)` callers rely on: a
// non-positive limit returns every synced row, and a positive limit still caps.
// Before the store-list-zero-unbounded patch, List turned 0 into LIMIT 200, so
// local reads silently stopped at the 200 most recently updated rows.
func TestListZeroLimitReturnsAllRows(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	const resourceType = "list-limit-items"
	const total = 250 // more than the old 200-row default
	items := make([]json.RawMessage, 0, total)
	for i := 0; i < total; i++ {
		items = append(items, json.RawMessage(fmt.Sprintf(`{"id":"item-%03d","name":"item %d"}`, i, i)))
	}
	if _, _, err := s.UpsertBatch(resourceType, items); err != nil {
		t.Fatalf("UpsertBatch: %v", err)
	}

	for _, limit := range []int{0, -1} {
		rows, err := s.List(resourceType, limit)
		if err != nil {
			t.Fatalf("List(limit=%d): %v", limit, err)
		}
		if len(rows) != total {
			t.Fatalf("List(limit=%d) returned %d rows, want all %d", limit, len(rows), total)
		}
	}

	rows, err := s.List(resourceType, 50)
	if err != nil {
		t.Fatalf("List(limit=50): %v", err)
	}
	if len(rows) != 50 {
		t.Fatalf("List(limit=50) returned %d rows, want 50", len(rows))
	}
}
