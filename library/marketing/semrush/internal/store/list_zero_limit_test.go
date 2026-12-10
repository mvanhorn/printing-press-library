// Copyright 2026 Charles Garrison and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

// TestListZeroLimitReturnsAllRows pins the List limit contract that resolveLocal
// (--data-source local and the auto-mode offline fallback) and analytics
// --group-by rely on: List(rt, 0) means "all synced rows". The old store body
// replaced a non-positive limit with 200 and silently truncated those reads.
func TestListZeroLimitReturnsAllRows(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	const resourceType = "list-zero-limit-probe"
	const total = 250 // more than the old 200-row default
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("row-%03d", i)
		if err := s.Upsert(resourceType, id, json.RawMessage(fmt.Sprintf(`{"id":%q}`, id))); err != nil {
			t.Fatalf("Upsert(%s): %v", id, err)
		}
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
