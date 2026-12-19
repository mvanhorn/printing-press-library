// Copyright 2026 Joseph Alvin Castillo and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

// TestListZeroLimitReturnsAllRows pins the List limit contract that
// resolveLocal (data_source.go) and analytics --group-by rely on: a limit of
// 0 or less returns every synced row, and a positive limit still caps. The
// old `limit = 200` default silently cut those reads to the 200 most recently
// updated rows. Mirrors the generator's TestGeneratedStoreListLimitSemantics.
func TestListZeroLimitReturnsAllRows(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer db.Close()

	const resourceType = "list_zero_limit_items"
	const total = 250
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("item-%03d", i)
		if err := db.Upsert(resourceType, id, json.RawMessage(fmt.Sprintf(`{"id":%q}`, id))); err != nil {
			t.Fatalf("upsert %s: %v", id, err)
		}
	}

	for _, limit := range []int{0, -1} {
		rows, err := db.List(resourceType, limit)
		if err != nil {
			t.Fatalf("List(%s, %d): %v", resourceType, limit, err)
		}
		if len(rows) != total {
			t.Fatalf("List(%s, %d) returned %d rows, want all %d", resourceType, limit, len(rows), total)
		}
	}

	rows, err := db.List(resourceType, 50)
	if err != nil {
		t.Fatalf("List(%s, 50): %v", resourceType, err)
	}
	if len(rows) != 50 {
		t.Fatalf("List(%s, 50) returned %d rows, want 50", resourceType, len(rows))
	}
}
