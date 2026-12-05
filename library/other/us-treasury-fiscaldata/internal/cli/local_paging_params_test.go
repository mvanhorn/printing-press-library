// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/internal/store"
)

func TestParseLocalListQueryBracketedPaging(t *testing.T) {
	q := parseLocalListQuery(map[string]string{"page[size]": "2", "page[number]": "3"})
	if len(q.equality) != 0 || len(q.rowSelecting) != 0 {
		t.Fatalf("bracketed paging treated as filters: equality=%v rowSelecting=%v", q.equality, q.rowSelecting)
	}
	if q.limit != 2 || q.offset != 4 {
		t.Fatalf("limit/offset = %d/%d, want 2/4", q.limit, q.offset)
	}
}

func TestLoadLocalListHonorsDefaultPageSize(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	var items []json.RawMessage
	for i := 1; i <= 5; i++ {
		items = append(items, json.RawMessage(fmt.Sprintf(`{"record_date":"2026-11-0%d","tot_pub_debt_out_amt":"%d"}`, i, i)))
	}
	if stored, _, err := db.UpsertBatch("debt-to-the-penny", items); err != nil || stored != 5 {
		t.Fatalf("UpsertBatch stored=%d err=%v", stored, err)
	}
	// Table commands always send page[size]; a local read must page, not fail.
	got, _, unknown, _, saw, err := loadLocalList(db, "debt-to-the-penny", "debt-to-the-penny", "/services/api/fiscal_service/v2/accounting/od/debt_to_penny", map[string]string{"page[size]": "100"})
	if err != nil {
		t.Fatalf("loadLocalList: %v", err)
	}
	if len(unknown) != 0 || !saw || len(got) != 5 {
		t.Fatalf("got %d rows, unknown=%v saw=%v; want 5 rows and no unknown params", len(got), unknown, saw)
	}
	got, _, unknown, _, _, err = loadLocalList(db, "debt-to-the-penny", "debt-to-the-penny", "/services/api/fiscal_service/v2/accounting/od/debt_to_penny", map[string]string{"page[size]": "2", "page[number]": "3"})
	if err != nil || len(unknown) != 0 || len(got) != 1 {
		t.Fatalf("page 3 of size 2: got %d rows unknown=%v err=%v; want 1 row", len(got), unknown, err)
	}
	filtered, noted := applyLocalListFilters(items, map[string]string{"page[size]": "3"})
	if len(noted) != 0 || len(filtered) != 3 {
		t.Fatalf("applyLocalListFilters: got %d rows noted=%v; want 3 rows", len(filtered), noted)
	}
}

func TestEverySyncResourceHasStorageIdentity(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	row := []json.RawMessage{json.RawMessage(`{"record_date":"2026-11-03","debt_catg":"Total","close_today_bal":"1"}`)}
	for _, name := range knownSyncResourceNames() {
		stored, failures, err := db.UpsertBatch(name, row)
		if err != nil || stored != 1 || failures != 0 {
			t.Errorf("%s: stored=%d failures=%d err=%v; want an id-less Treasury row stored", name, stored, failures, err)
		}
	}
}

func TestChildTablePathsUseTheirOwnPartition(t *testing.T) {
	got := syncPartitionForPath("daily-treasury-statement", "/services/api/fiscal_service/v1/accounting/dts/debt_subject_to_limit")
	if got != "daily-treasury-statement-debt-subject-to-limit" {
		t.Fatalf("child table partition = %q", got)
	}
	got = syncPartitionForPath("daily-treasury-statement", "/services/api/fiscal_service/v1/accounting/dts/adjustment_public_debt_transactions_cash_basis")
	if got != "daily-treasury-statement" {
		t.Fatalf("parent table partition = %q", got)
	}
	if got := syncPartitionForPath("x", "/unknown"); got != "x" {
		t.Fatalf("unknown path partition = %q", got)
	}
}
