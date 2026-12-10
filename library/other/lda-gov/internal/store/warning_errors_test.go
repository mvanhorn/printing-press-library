// Copyright 2026 Mherzog4 and contributors. Licensed under Apache-2.0. See LICENSE.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUpsertBatchWarningFailurePreservesRows(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestResource(t, s)
	broken, err := os.CreateTemp(t.TempDir(), "closed-stderr")
	if err != nil {
		t.Fatal(err)
	}
	if err := broken.Close(); err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = broken
	defer func() { os.Stderr = previous }()
	stored, failed, err := s.UpsertBatch("fixture", []json.RawMessage{json.RawMessage("{\"id\":\"kept\"}"), json.RawMessage("{}"), json.RawMessage("{}")})
	if !errors.Is(err, os.ErrClosed) {
		t.Fatalf("lost warning output failure: %v", err)
	}
	if stored != 1 || failed != 2 {
		t.Errorf("lost batch counts: stored=%d failed=%d", stored, failed)
	}
	count, err := s.Count("fixture")
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("warning failure discarded usable rows: count=%d", count)
	}
}

func TestUpsertBatchTypedWarningFailurePreservesGenericRows(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestResource(t, s)
	if _, err := s.DB().Exec("DROP TABLE clients"); err != nil {
		t.Fatal(err)
	}
	broken, err := os.CreateTemp(t.TempDir(), "closed-stderr")
	if err != nil {
		t.Fatal(err)
	}
	if err := broken.Close(); err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = broken
	defer func() { os.Stderr = previous }()
	stored, failed, err := s.UpsertBatch("clients", []json.RawMessage{json.RawMessage("{\"id\":\"kept\"}")})
	if !errors.Is(err, os.ErrClosed) || stored != 1 || failed != 0 {
		t.Errorf("lost typed failure outcome: stored=%d failed=%d err=%v", stored, failed, err)
	}
	count, err := s.Count("clients")
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("typed warning failure discarded generic row: count=%d", count)
	}
}
