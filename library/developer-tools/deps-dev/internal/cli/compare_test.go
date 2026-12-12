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

	"github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/internal/cliutil/testenv"
)

// TestNovelCompareHelpWires smoke-tests that the compare command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelCompareHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"compare", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("compare --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "compare"} {
		if !strings.Contains(help, want) {
			t.Fatalf("compare --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestCompareIncompleteGraphReportsAndFails(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/systems/npm/packages/app/versions/1.0.0:dependencies":
			_, _ = w.Write([]byte(`{"nodes":[{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"relation":"SELF"}],"edges":[]}`))
		case "/v3/systems/npm/packages/app/versions/2.0.0:dependencies":
			_, _ = w.Write([]byte(`{"nodes":[{"versionKey":{"system":"NPM","name":"app","version":"2.0.0"},"relation":"SELF","errors":["could not resolve dep-z"]}],"edges":[],"error":"partial resolution"}`))
		case "/v3/systems/npm/packages/app/versions/1.0.0":
			_, _ = w.Write([]byte(`{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"advisoryKeys":[]}`))
		case "/v3/systems/npm/packages/app/versions/2.0.0":
			_, _ = w.Write([]byte(`{"versionKey":{"system":"NPM","name":"app","version":"2.0.0"},"advisoryKeys":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("DEPS_DEV_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"compare", "npm", "app", "1.0.0", "2.0.0", "--json", "--no-cache"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	err := cmd.Execute()
	if err == nil {
		t.Fatalf("compare succeeded on incomplete graph; stdout:\n%s", out.String())
	}
	var report compareReport
	if jerr := json.Unmarshal(out.Bytes(), &report); jerr != nil {
		t.Fatalf("decoding compare JSON: %v\nraw:\n%s", jerr, out.String())
	}
	if len(report.GraphErrors) != 2 {
		t.Fatalf("expected 2 graph_errors (top-level + node), got %+v", report.GraphErrors)
	}
	if !strings.Contains(errBuf.String(), "partial resolution") {
		t.Fatalf("stderr missing graph resolution warning:\n%s", errBuf.String())
	}
}
