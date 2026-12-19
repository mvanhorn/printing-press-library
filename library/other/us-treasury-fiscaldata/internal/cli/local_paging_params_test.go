// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/internal/cliutil/testenv"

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
	got, _, unknown, _, saw, truncated, err := loadLocalList(db, "debt-to-the-penny", "debt-to-the-penny", "/services/api/fiscal_service/v2/accounting/od/debt_to_penny", map[string]string{"page[size]": "100"})
	if err != nil {
		t.Fatalf("loadLocalList: %v", err)
	}
	if len(unknown) != 0 || !saw || len(got) != 5 || truncated {
		t.Fatalf("got %d rows, unknown=%v saw=%v; want 5 rows and no unknown params", len(got), unknown, saw)
	}
	got, _, unknown, _, _, _, err = loadLocalList(db, "debt-to-the-penny", "debt-to-the-penny", "/services/api/fiscal_service/v2/accounting/od/debt_to_penny", map[string]string{"page[size]": "2", "page[number]": "3"})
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

// seedDebtRows saves n debt-to-the-penny rows in the isolated default store.
func seedDebtRows(t *testing.T, n int) {
	t.Helper()
	testenv.Isolate(t, cliutil.DataDir)
	db, err := store.Open(defaultDBPath("us-treasury-fiscaldata-pp-cli"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	items := make([]json.RawMessage, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, json.RawMessage(fmt.Sprintf(`{"record_date":"2026-%02d-%02d","tot_pub_debt_out_amt":"%d"}`, 1+i/28, 1+i%28, i)))
	}
	if stored, _, err := db.UpsertBatch("debt-to-the-penny", items); err != nil || stored != n {
		t.Fatalf("UpsertBatch stored=%d err=%v", stored, err)
	}
}

func runDebtToThePenny(t *testing.T, args ...string) (int, map[string]any, string) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(append([]string{"debt-to-the-penny", "--json"}, args...))
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("debt-to-the-penny %v: %v\nstderr: %s", args, err, errOut.String())
	}
	var env struct {
		Results []json.RawMessage `json:"results"`
		Meta    map[string]any    `json:"meta"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("decode output: %v\n%s", err, out.String())
	}
	return len(env.Results), env.Meta, errOut.String()
}

// unreachableBaseURL returns a loopback URL with nothing listening.
func unreachableBaseURL(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return "http://" + addr
}

func TestLocalReadAllReturnsEverySavedRow(t *testing.T) {
	seedDebtRows(t, 150)
	n, meta, _ := runDebtToThePenny(t, "--all", "--data-source", "local")
	if n != 150 || meta["truncated"] == true {
		t.Fatalf("--all local: got %d rows truncated=%v; want 150 untruncated", n, meta["truncated"])
	}
	n, meta, stderr := runDebtToThePenny(t, "--data-source", "local")
	if n != 100 || meta["truncated"] != true {
		t.Fatalf("default local: got %d rows truncated=%v; want 100 and truncated", n, meta["truncated"])
	}
	if !strings.Contains(stderr, "truncated") {
		t.Fatalf("default local read did not warn about truncation; stderr: %s", stderr)
	}
}

func TestNetworkFallbackReadAllReturnsEverySavedRow(t *testing.T) {
	seedDebtRows(t, 150)
	t.Setenv("US_TREASURY_FISCALDATA_BASE_URL", unreachableBaseURL(t))
	n, meta, _ := runDebtToThePenny(t, "--all")
	if n != 150 || meta["source"] != "local" || meta["truncated"] == true {
		t.Fatalf("--all fallback: got %d rows meta=%v; want 150 local untruncated", n, meta)
	}
	n, meta, _ = runDebtToThePenny(t)
	if n != 100 || meta["truncated"] != true {
		t.Fatalf("default fallback: got %d rows meta=%v; want 100 and truncated", n, meta)
	}
}

func TestStripLocalPagingParams(t *testing.T) {
	got := stripLocalPagingParams(map[string]string{"page[size]": "100", "page[number]": "2", "filter": "x:eq:1", "sort": "-record_date"}, "page[number]", "page[size]")
	if len(got) != 2 || got["filter"] == "" || got["sort"] == "" {
		t.Fatalf("stripLocalPagingParams = %v", got)
	}
	if strings.Contains(fmt.Sprint(got), "page") {
		t.Fatalf("paging params survived: %v", got)
	}
}
