// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/monarch-initiative/internal/cliutil/testenv"
)

// TestNovelCrosswalkHelpWires smoke-tests that the crosswalk command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelCrosswalkHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"crosswalk", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("crosswalk --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "crosswalk"} {
		if !strings.Contains(help, want) {
			t.Fatalf("crosswalk --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelCrosswalkWarnsOnTruncation(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v3/api/mappings" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total": 600,
				"items": []sssomMapping{
					{SubjectID: "MONDO:0007947", ObjectID: "OMIM:154700", ObjectLabel: "Marfan", PredicateID: "skos:exactMatch"},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	t.Setenv("MONARCH_INITIATIVE_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"crosswalk", "MONDO:0007947", "--to", "OMIM", "--human-friendly", "--no-cache"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("crosswalk failed: %v", err)
	}
	if !strings.Contains(errBuf.String(), "warning: mappings truncated at 500 rows for MONDO:0007947") {
		t.Fatalf("stderr = %q, want truncation warning", errBuf.String())
	}
}

func TestNovelCrosswalkDryRunValidatesInputs(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"crosswalk", "--dry-run", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err == nil {
		t.Fatalf("expected validation error for empty crosswalk with --dry-run")
	}
}
