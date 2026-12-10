// Copyright 2026 Mohammed Al Khamis and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"fmt"
	"path/filepath"
	"testing"
)

// TestListZeroLimitReturnsAllRows pins the List limit contract that
// resolveLocal (data_source.go) and analytics --group-by rely on: a limit of
// 0 or less returns every synced row, and a positive limit still caps the
// page. Before the store-list-zero-unbounded patch, List replaced a
// non-positive limit with 200, so local reads silently stopped at 200 rows.
func TestListZeroLimitReturnsAllRows(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer db.Close()

	const total = 250 // more than the old 200-row default
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("item-%03d", i)
		if err := db.Upsert("items", id, []byte(fmt.Sprintf(`{"id":%q}`, id))); err != nil {
			t.Fatalf("upsert %s: %v", id, err)
		}
	}

	for _, limit := range []int{0, -1} {
		rows, err := db.List("items", limit)
		if err != nil {
			t.Fatalf("List(items, %d): %v", limit, err)
		}
		if len(rows) != total {
			t.Fatalf("List(items, %d) returned %d rows, want all %d", limit, len(rows), total)
		}
	}

	rows, err := db.List("items", 50)
	if err != nil {
		t.Fatalf("List(items, 50): %v", err)
	}
	if len(rows) != 50 {
		t.Fatalf("List(items, 50) returned %d rows, want 50", len(rows))
	}
}
