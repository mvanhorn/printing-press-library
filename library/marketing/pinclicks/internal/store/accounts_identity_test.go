// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestAccountsKeyedByUsernameNotMetrics(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	s, err := OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("OpenWithContext: %v", err)
	}
	defer s.Close()

	first := json.RawMessage(`{"username":"allrecipes","followers":1000,"monthly_views":50000}`)
	second := json.RawMessage(`{"username":"allrecipes","followers":2500,"monthly_views":75000}`)

	if err := s.UpsertAccounts(first); err != nil {
		t.Fatalf("UpsertAccounts(first): %v", err)
	}
	if err := s.UpsertAccounts(second); err != nil {
		t.Fatalf("UpsertAccounts(second): %v", err)
	}

	items, err := s.List("accounts", 10)
	if err != nil {
		t.Fatalf("List(accounts): %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 account row updated in place by username, got %d: %v", len(items), items)
	}

	got, err := s.Get("accounts", "allrecipes")
	if err != nil {
		t.Fatalf("Get(accounts, allrecipes): %v", err)
	}
	var row map[string]any
	if err := json.Unmarshal(got, &row); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if row["followers"] != float64(2500) {
		t.Fatalf("expected updated followers 2500, got %v", row["followers"])
	}
}
