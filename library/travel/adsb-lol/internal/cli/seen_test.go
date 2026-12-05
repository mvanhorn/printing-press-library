// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/store"
)

// TestNovelSeenHelpWires smoke-tests that the seen command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelSeenHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"seen", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("seen --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "seen"} {
		if !strings.Contains(help, want) {
			t.Fatalf("seen --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelSeenFixtureStoreAndValidationBeforeDryRun(t *testing.T) {
	testenv.Isolate(t)

	for _, args := range [][]string{
		{"seen", "--flag", "bogus", "--dry-run", "--no-learn"},
		{"seen", "--limit", "-1", "--dry-run", "--no-learn"},
		{"seen", "--since", "0s", "--dry-run", "--no-learn"},
	} {
		bad := RootCmd()
		var buf bytes.Buffer
		bad.SetOut(&buf)
		bad.SetErr(&buf)
		bad.SetArgs(args)
		if err := bad.Execute(); err == nil || ExitCode(err) != 2 {
			t.Fatalf("args %v: expected exit 2, got err=%v code=%d", args, err, ExitCode(err))
		}
	}

	db, err := store.Open(defaultDBPath("adsb-lol-pp-cli"))
	if err != nil {
		t.Fatalf("open fixture store: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	older := now.Add(-2 * time.Hour)
	_, err = db.DB().Exec(`INSERT INTO resources (id, resource_type, data, synced_at) VALUES
		('ae1234', 'military', '{"hex":"AE1234","flight":"RCH01 ","r":"08-8190","t":"C17","dbFlags":1}', ?),
		('ae1234', 'ladd', '{"hex":"ae1234","dbFlags":8}', ?),
		('a00099', 'pia', '{"hex":"a00099","t":"GLF6","dbFlags":4}', ?)`,
		older.Format(time.RFC3339), now.Format(time.RFC3339), older.Format(time.RFC3339))
	if err != nil {
		t.Fatalf("seed fixture store: %v", err)
	}
	_ = db.Close()

	cmd := RootCmd()
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"seen", "--json", "--no-learn"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("seen failed: %v (stderr=%s)", err, errBuf.String())
	}
	var rows []seenRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2: %+v", len(rows), rows)
	}
	// Newest synced timestamp (ae1234) sorts first and merges military+ladd case-insensitively.
	if rows[0].Hex != "ae1234" || len(rows[0].Lists) != 2 || rows[0].LastSynced != now.Format(time.RFC3339) {
		t.Fatalf("unexpected merged first row: %+v", rows[0])
	}
	if rows[1].Hex != "a00099" {
		t.Fatalf("unexpected second row: %+v", rows[1])
	}
}
