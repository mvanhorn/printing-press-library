// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/cheapshark/internal/cliutil/testenv"
)

func runWatchCmd(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), err
}

func TestWatchWritersBlockedWhenLocalDataDisabled(t *testing.T) {
	testenv.Isolate(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"info":{"title":"Game"},"deals":[]}`))
	}))
	defer srv.Close()
	t.Setenv("CHEAPSHARK_BASE_URL", srv.URL)
	t.Setenv(noLocalDataEnvVar, "1")
	dbPath := filepath.Join(t.TempDir(), "watch.db")

	for _, args := range [][]string{
		{"watch", "add", "36", "--target", "5", "--db", dbPath},
		{"watch", "check", "--db", dbPath},
	} {
		_, err := runWatchCmd(t, args...)
		if err == nil {
			t.Fatalf("%v: expected an error while %s=1", args, noLocalDataEnvVar)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("expected no API calls, got %d", hits.Load())
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("expected no store file at %s, stat err = %v", dbPath, err)
	}

	// --dry-run still previews without writing.
	if _, err := runWatchCmd(t, "watch", "check", "--db", dbPath, "--dry-run"); err != nil {
		t.Fatalf("watch check --dry-run: %v", err)
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("dry-run created a store file: %v", err)
	}
}

func TestWatchCheckFailsWhenNoGameCouldBeChecked(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stores":
			_, _ = w.Write([]byte(`[{"storeID":"1","storeName":"Steam","isActive":1}]`))
		default:
			http.Error(w, `{"error":"boom"}`, http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	t.Setenv("CHEAPSHARK_BASE_URL", srv.URL)
	dbPath := filepath.Join(t.TempDir(), "watch.db")

	db, err := openWatchStore(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB().Exec(`INSERT INTO cheapshark_watchlist (game_id, title, target, added_at) VALUES ('36', 'Game', 5, '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	out, err := runWatchCmd(t, "watch", "check", "--db", dbPath, "--json")
	if err == nil {
		t.Fatalf("expected a nonzero exit when every game failed; output:\n%s", out)
	}
	if code := ExitCode(err); code != 5 {
		t.Fatalf("exit code = %d, want 5 (err %v)", code, err)
	}
	var view watchCheckView
	if jerr := json.Unmarshal([]byte(out), &view); jerr != nil {
		t.Fatalf("output is not JSON: %v\n%s", jerr, out)
	}
	if view.Checked != 0 || len(view.Failures) != 1 || view.Failures[0].Input != "36" {
		t.Fatalf("unexpected view: %+v", view)
	}
}

func TestWatchCheckOutcome(t *testing.T) {
	if err := watchCheckOutcome(watchCheckView{Checked: 1, Failures: []compareFailure{{Input: "2"}}}, 2); err != nil {
		t.Fatalf("partial success should exit 0, got %v", err)
	}
	if err := watchCheckOutcome(watchCheckView{}, 0); err != nil {
		t.Fatalf("empty watchlist should exit 0, got %v", err)
	}
	if err := watchCheckOutcome(watchCheckView{Failures: []compareFailure{{Input: "1"}}}, 1); ExitCode(err) != 5 {
		t.Fatalf("all-failed should be exit 5, got %v", err)
	}
}
