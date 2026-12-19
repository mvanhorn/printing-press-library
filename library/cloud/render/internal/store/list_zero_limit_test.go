// Copyright 2026 Giuliano Giacaglia and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

// PATCH(store-list-zero-unbounded): List(resourceType, 0) and negative limits
// return every synced row. resolveLocal (--data-source local and the auto-mode
// offline fallback) and analytics --group-by pass 0 meaning "no limit"; the old 200-row
// default silently truncated them. A positive limit still caps the result.
func TestListZeroLimitReturnsAllRows(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer db.Close()

	const resourceType = "list-zero-limit-probe"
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
			t.Fatalf("List(%q, %d): %v", resourceType, limit, err)
		}
		if len(rows) != total {
			t.Fatalf("List(%q, %d) returned %d rows, want all %d", resourceType, limit, len(rows), total)
		}
	}

	rows, err := db.List(resourceType, 50)
	if err != nil {
		t.Fatalf("List(%q, 50): %v", resourceType, err)
	}
	if len(rows) != 50 {
		t.Fatalf("List(%q, 50) returned %d rows, want 50", resourceType, len(rows))
	}
}
