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

// TestNovelLicensesHelpWires smoke-tests that the licenses command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelLicensesHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"licenses", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("licenses --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "licenses"} {
		if !strings.Contains(help, want) {
			t.Fatalf("licenses --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestLicensesIncompleteGraphFailsDenyGate(t *testing.T) {
	cases := []struct {
		name      string
		graphBody string
		wantErr   string
	}{
		{
			name: "top-level graph error",
			graphBody: `{"nodes":[
				{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"relation":"SELF"}
			],"edges":[],"error":"partial graph: timeout"}`,
			wantErr: "partial graph: timeout",
		},
		{
			name: "node-level resolution error",
			graphBody: `{"nodes":[
				{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"relation":"SELF","errors":["unresolvable dep gpl-pkg"]}
			],"edges":[]}`,
			wantErr: "unresolvable dep gpl-pkg",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testenv.Isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, ":dependencies"):
					_, _ = w.Write([]byte(tc.graphBody))
				case strings.HasSuffix(r.URL.Path, "/versions/1.0.0"):
					_, _ = w.Write([]byte(`{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"licenses":["MIT"]}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			t.Setenv("DEPS_DEV_BASE_URL", srv.URL)

			cmd := RootCmd()
			cmd.SetArgs([]string{"licenses", "npm", "app", "1.0.0", "--deny", "GPL-3.0", "--json", "--no-cache"})
			var out, errBuf bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errBuf)
			err := cmd.Execute()
			if err == nil {
				t.Fatalf("licenses --deny passed on incomplete graph; stdout:\n%s", out.String())
			}
			if ExitCode(err) == 4 {
				t.Fatalf("expected incomplete gate error (non-4), got exit 4: %v", err)
			}
			var report licenseReport
			if jerr := json.Unmarshal(out.Bytes(), &report); jerr != nil {
				t.Fatalf("decoding licenses JSON: %v\nraw:\n%s", jerr, out.String())
			}
			if len(report.GraphErrors) == 0 || !strings.Contains(report.GraphErrors[0].Error, tc.wantErr) {
				t.Fatalf("graph_errors = %+v, want %q", report.GraphErrors, tc.wantErr)
			}
		})
	}
}
