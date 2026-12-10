// Copyright 2026 joltsconsulting and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

// TestListZeroLimitReturnsAllRows pins Store.List's limit contract:
// a non-positive limit returns every row of the type, a positive limit caps.
// Callers such as resolveLocal in data_source.go pass 0 meaning "all synced
// data", and the old `limit = 200` default silently cut those reads to the
// 200 most recently updated rows. 250 rows is more than that old cap.
func TestListZeroLimitReturnsAllRows(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	const total = 250
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("item-%03d", i)
		if err := s.Upsert("items", id, json.RawMessage(fmt.Sprintf(`{"id":%q}`, id))); err != nil {
			t.Fatalf("Upsert(%s): %v", id, err)
		}
	}

	for _, limit := range []int{0, -1} {
		rows, err := s.List("items", limit)
		if err != nil {
			t.Fatalf("List(items, %d): %v", limit, err)
		}
		if len(rows) != total {
			t.Fatalf("List(items, %d) returned %d rows, want all %d", limit, len(rows), total)
		}
	}

	rows, err := s.List("items", 50)
	if err != nil {
		t.Fatalf("List(items, 50): %v", err)
	}
	if len(rows) != 50 {
		t.Fatalf("List(items, 50) returned %d rows, want 50", len(rows))
	}
}
