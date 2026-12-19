// Copyright 2026 Milos Mladenovic and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

// TestListZeroLimitReturnsAllRows pins the List limit contract that callers
// passing 0 rely on (resolveLocal for `--data-source local` and the offline
// fallback, plus `analytics --group-by` where the CLI has it): a non-positive
// limit returns every synced row, and a positive limit still caps the page.
// Before
// PATCH(store-list-zero-unbounded) List replaced limit <= 0 with 200, so
// these callers silently stopped at the 200 most recently updated rows.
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
		data := json.RawMessage(fmt.Sprintf(`{"id":%q,"n":%d}`, id, i))
		if err := s.Upsert(resourceType, id, data); err != nil {
			t.Fatalf("Upsert(%s): %v", id, err)
		}
	}

	for _, tc := range []struct {
		limit int
		want  int
	}{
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
