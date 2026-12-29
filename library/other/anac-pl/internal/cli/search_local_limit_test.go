// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/anac-pl/internal/store"
)

// TestSearchLocalListKeepsLimitDefault pins the search-local listing size
// after PATCH(store-list-zero-unbounded): Store.List no longer turns a
// non-positive limit into 200, so search-local keeps that 200 default itself
// for `--limit 0` (and negative values) instead of dumping every synced avviso.
func TestSearchLocalListKeepsLimitDefault(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data.db")
	s, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	for i := 0; i < 250; i++ {
		id := fmt.Sprintf("avviso-%03d", i)
		if err := s.Upsert("avvisi", id, json.RawMessage(fmt.Sprintf(`{"id":%q,"n":%d}`, id, i))); err != nil {
			t.Fatalf("Upsert(%s): %v", id, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	for _, tc := range []struct {
		args []string
		want int
	}{
		{args: nil, want: 50},
		{args: []string{"--limit", "30"}, want: 30},
		{args: []string{"--limit", "0"}, want: 200},
		{args: []string{"--limit", "-3"}, want: 200},
	} {
		cmd := newAnacSearchLocalCmd(&rootFlags{asJSON: true})
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs(append([]string{"--db", dbPath}, tc.args...))
		if err := cmd.Execute(); err != nil {
			t.Fatalf("search-local %v: %v", tc.args, err)
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
			t.Fatalf("search-local %v: decoding output: %v\n%s", tc.args, err, out.String())
		}
		if len(rows) != tc.want {
			t.Errorf("search-local %v returned %d rows, want %d", tc.args, len(rows), tc.want)
		}
	}
}
