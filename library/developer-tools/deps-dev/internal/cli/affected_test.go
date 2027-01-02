// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/internal/store"
)

// TestNovelAffectedHelpWires smoke-tests that the affected command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelAffectedHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"affected", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("affected --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "affected"} {
		if !strings.Contains(help, want) {
			t.Fatalf("affected --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestAffectedReportsIncompleteCachedGraphs(t *testing.T) {
	testenv.Isolate(t)
	dbPath := filepath.Join(t.TempDir(), "store.db")
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	cg := cachedGraph{
		System:      "maven",
		Name:        "org.example:core",
		Version:     "1.0.0",
		FetchedAt:   "2026-12-05T00:00:00Z",
		Nodes:       []cachedGraphNode{{Name: "org.example:core", Version: "1.0.0", Relation: "SELF", Path: []string{"org.example:core"}, Advisories: []string{}}},
		GraphErrors: []fetchFailure{{Key: "org.example:core@1.0.0", Error: "could not resolve optional dep"}},
	}
	raw, err := json.Marshal(cg)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Upsert(graphResourceType, "maven/org.example:core@1.0.0", raw); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	cmd := RootCmd()
	cmd.SetArgs([]string{"affected", "GHSA-xxxx-xxxx-xxxx", "--db", dbPath, "--json"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("affected error = %v", err)
	}
	var report affectedReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("decode affected JSON: %v", err)
	}
	if report.IncompleteGraphs != 1 {
		t.Fatalf("incomplete_graphs = %d, want 1", report.IncompleteGraphs)
	}
	if !strings.Contains(errBuf.String(), "dependency resolution errors") {
		t.Fatalf("stderr missing incomplete graph warning:\n%s", errBuf.String())
	}
}
