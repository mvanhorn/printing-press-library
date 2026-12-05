// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/store"
)

// TestNovelBackfillHelpWires smoke-tests that the backfill command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelBackfillHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"backfill", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("backfill --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "backfill"} {
		if !strings.Contains(help, want) {
			t.Fatalf("backfill --help missing %q in output:\n%s", want, help)
		}
	}
}

// TestBackfillRefreshesOpenBucketOnResume verifies that a second backfill
// within the same candle bucket (when maxStoredCandleTime == truncated now)
// still issues a request for that bucket and updates its saved price/volume.
func TestBackfillRefreshesOpenBucketOnResume(t *testing.T) {
	testenv.Isolate(t)
	nowBucket := time.Now().UTC().Truncate(24 * time.Hour)
	prevBucket := nowBucket.Add(-24 * time.Hour)

	var mu sync.Mutex
	openClose := 100.0
	openVol := 10.0
	var seenQueries []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/products/BTC-USD/candles" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"NotFound"}`))
			return
		}
		mu.Lock()
		seenQueries = append(seenQueries, r.URL.RawQuery)
		cClose, cVol := openClose, openVol
		mu.Unlock()
		start := r.URL.Query().Get("start")
		end := r.URL.Query().Get("end")
		if start == nowBucket.Format(time.RFC3339) && end == nowBucket.Format(time.RFC3339) {
			_, _ = fmt.Fprintf(w, `[[%d,99,110,100,%g,%g]]`, nowBucket.Unix(), cClose, cVol)
			return
		}
		_, _ = fmt.Fprintf(w, `[[%d,99,105,100,%g,%g],[%d,90,101,92,100,8]]`,
			nowBucket.Unix(), cClose, cVol, prevBucket.Unix())
	}))
	defer srv.Close()
	t.Setenv("COINBASE_EXCHANGE_BASE_URL", srv.URL)

	dbPath := filepath.Join(t.TempDir(), "candles.db")
	runBackfill := func() []backfillResult {
		t.Helper()
		cmd := RootCmd()
		var out, errb bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errb)
		cmd.SetArgs([]string{"backfill", "BTC-USD", "--granularity", "86400", "--since", "2d", "--db", dbPath, "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("backfill failed: %v\nstderr: %s\nstdout: %s", err, errb.String(), out.String())
		}
		var rows []backfillResult
		if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
			t.Fatalf("unmarshal backfill output: %v\nraw: %s", err, out.String())
		}
		return rows
	}

	first := runBackfill()
	if len(first) != 1 || first[0].Requests != 1 || first[0].RowsAdded != 2 || first[0].StoredRows != 2 {
		t.Fatalf("first backfill unexpected: %+v", first)
	}

	// Simulate the open candle moving within the same UTC day bucket.
	mu.Lock()
	openClose = 108.5
	openVol = 42.25
	mu.Unlock()

	second := runBackfill()
	if len(second) != 1 || second[0].Requests != 1 || second[0].RowsFetched != 1 || second[0].RowsAdded != 0 || second[0].StoredRows != 2 {
		t.Fatalf("second backfill in same bucket must refetch open candle: %+v", second)
	}

	db, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stored, err := loadCandles(context.Background(), db.DB(), "BTC-USD", 86400, prevBucket.Unix(), nowBucket.Unix())
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 2 || stored[1].Time != nowBucket.Unix() || stored[1].Close != 108.5 || stored[1].Volume != 42.25 {
		t.Fatalf("open candle was not refreshed in SQLite: %+v", stored)
	}
}

// TestBackfillBlockedWhenNoLocalDataSet verifies COINBASE_EXCHANGE_NO_LOCAL_DATA=1
// refuses backfill before creating or writing the SQLite store.
func TestBackfillBlockedWhenNoLocalDataSet(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("COINBASE_EXCHANGE_NO_LOCAL_DATA", "1")
	dbPath := filepath.Join(t.TempDir(), "should-not-exist.db")
	cmd := RootCmd()
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs([]string{"backfill", "BTC-USD", "--db", dbPath, "--json"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when COINBASE_EXCHANGE_NO_LOCAL_DATA=1")
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("expected no database file to be created, stat err=%v", err)
	}
}
