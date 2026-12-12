// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/cliutil/testenv"
)

// TestNovelListingsHelpWires smoke-tests that the listings command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelListingsHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"listings", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("listings --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "listings"} {
		if !strings.Contains(help, want) {
			t.Fatalf("listings --help missing %q in output:\n%s", want, help)
		}
	}
}

// TestListingsNoLocalDataEnforced verifies COINBASE_EXCHANGE_NO_LOCAL_DATA=1
// refuses saving snapshots, while --no-save works without creating a DB file.
func TestListingsNoLocalDataEnforced(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"BTC-USD","base_currency":"BTC","quote_currency":"USD","status":"online"}]`))
	}))
	defer srv.Close()
	t.Setenv("COINBASE_EXCHANGE_BASE_URL", srv.URL)
	t.Setenv("COINBASE_EXCHANGE_NO_LOCAL_DATA", "1")

	dbPath := filepath.Join(t.TempDir(), "should-not-exist.db")
	cmd := RootCmd()
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs([]string{"listings", "--db", dbPath, "--json"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when COINBASE_EXCHANGE_NO_LOCAL_DATA=1 without --no-save")
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("expected no database file to be created, stat err=%v", err)
	}

	cmd2 := RootCmd()
	out.Reset()
	errb.Reset()
	cmd2.SetOut(&out)
	cmd2.SetErr(&errb)
	cmd2.SetArgs([]string{"listings", "--no-save", "--db", dbPath, "--json"})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("listings --no-save failed under NO_LOCAL_DATA=1: %v\n%s", err, errb.String())
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("listings --no-save must not create database file, stat err=%v", err)
	}
}
