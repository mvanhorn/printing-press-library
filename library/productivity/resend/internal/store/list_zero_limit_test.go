// Copyright 2026 Giuliano Giacaglia and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

// TestStoreListZeroLimitReturnsAllRows pins Store.List's limit contract
// (patch store-list-zero-unbounded; generator v4.23.0 #2757). resolveLocal
// and the other local readers pass 0 meaning "all synced rows", so a
// non-positive limit must not fall back to the old 200-row default, while a
// positive limit still caps the page.
func TestStoreListZeroLimitReturnsAllRows(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	const resourceType = "list-limit-probe"
	const total = 250 // more than the old 200-row default
	items := make([]json.RawMessage, 0, total)
	for i := 0; i < total; i++ {
		items = append(items, json.RawMessage(fmt.Sprintf(`{"id":"row-%03d"}`, i)))
	}
	stored, _, err := s.UpsertBatch(resourceType, items)
	if err != nil {
		t.Fatalf("UpsertBatch: %v", err)
	}
	if stored != total {
		t.Fatalf("UpsertBatch stored %d rows, want %d", stored, total)
	}

	for _, tc := range []struct{ limit, want int }{
		{limit: 0, want: total},
		{limit: -1, want: total},
		{limit: 50, want: 50},
	} {
		rows, err := s.List(resourceType, tc.limit)
		if err != nil {
			t.Fatalf("List(limit=%d): %v", tc.limit, err)
		}
		if len(rows) != tc.want {
			t.Errorf("List(limit=%d) returned %d rows, want %d", tc.limit, len(rows), tc.want)
		}
	}
}
