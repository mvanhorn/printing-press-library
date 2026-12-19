// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/internal/cliutil/testenv"
)

// TestNovelAuditHelpWires smoke-tests that the audit command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelAuditHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"audit", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("audit --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "audit"} {
		if !strings.Contains(help, want) {
			t.Fatalf("audit --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestAuditIncompleteGraphFailsGate(t *testing.T) {
	cases := []struct {
		name      string
		graphBody string
		wantErr   string
	}{
		{
			name: "top-level graph error on nonempty graph",
			graphBody: `{"nodes":[
				{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"relation":"SELF"}
			],"edges":[],"error":"dependency resolution limit exceeded"}`,
			wantErr: "dependency resolution limit exceeded",
		},
		{
			name: "node-level resolution error on nonempty graph",
			graphBody: `{"nodes":[
				{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"relation":"SELF","errors":["could not resolve requirement missing@^1.0.0"]}
			],"edges":[]}`,
			wantErr: "could not resolve requirement missing@^1.0.0",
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
					_, _ = w.Write([]byte(`{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"licenses":["MIT"],"advisoryKeys":[]}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			t.Setenv("DEPS_DEV_BASE_URL", srv.URL)

			cmd := RootCmd()
			cmd.SetArgs([]string{"audit", "npm", "app", "1.0.0", "--fail-on", "7", "--json", "--no-cache"})
			var out, errBuf bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errBuf)
			err := cmd.Execute()
			if err == nil {
				t.Fatalf("audit --fail-on passed on incomplete graph; stdout:\n%s", out.String())
			}
			if ExitCode(err) == 4 {
				t.Fatalf("expected non-threshold incomplete error, got exit 4: %v", err)
			}
			if !strings.Contains(errBuf.String(), tc.wantErr) {
				t.Fatalf("stderr missing graph resolution warning %q:\n%s", tc.wantErr, errBuf.String())
			}
			var report auditReport
			if jerr := json.Unmarshal(out.Bytes(), &report); jerr != nil {
				t.Fatalf("decoding audit JSON: %v\nraw:\n%s", jerr, out.String())
			}
			if len(report.GraphErrors) == 0 || !strings.Contains(report.GraphErrors[0].Error, tc.wantErr) {
				t.Fatalf("graph_errors = %+v, want %q", report.GraphErrors, tc.wantErr)
			}
		})
	}
}

func TestAuditThresholdBreachedStillExits4WithGraphErrors(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, ":dependencies"):
			_, _ = w.Write([]byte(`{"nodes":[
				{"versionKey":{"system":"MAVEN","name":"org.example:core","version":"2.14.1"},"relation":"SELF","errors":["could not resolve optional dep"]}
			],"edges":[]}`))
		case strings.HasSuffix(r.URL.Path, "/versions/2.14.1"):
			_, _ = w.Write([]byte(`{"versionKey":{"system":"MAVEN","name":"org.example:core","version":"2.14.1"},"advisoryKeys":[{"id":"GHSA-test-0001-0001"}]}`))
		case strings.HasSuffix(r.URL.Path, "/advisories/GHSA-test-0001-0001"):
			_, _ = w.Write([]byte(`{"advisoryKey":{"id":"GHSA-test-0001-0001"},"title":"Critical bug","cvss3Score":9.8,"aliases":["CVE-2021-44228"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("DEPS_DEV_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"audit", "maven", "org.example:core", "2.14.1", "--fail-on", "9", "--json", "--no-cache"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	err := cmd.Execute()
	if err == nil || ExitCode(err) != 4 {
		t.Fatalf("expected exit code 4 on threshold breach, got err=%v code=%d", err, ExitCode(err))
	}
	var report auditReport
	if jerr := json.Unmarshal(out.Bytes(), &report); jerr != nil {
		t.Fatalf("decoding audit JSON: %v", jerr)
	}
	if !report.ThresholdBreached || len(report.GraphErrors) != 1 {
		t.Fatalf("expected threshold_breached=true and 1 graph_error, got %+v", report)
	}
}

func TestAuditRespectsNoLocalData(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, ":dependencies"):
			_, _ = w.Write([]byte(`{"nodes":[{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"relation":"SELF"}],"edges":[]}`))
		case strings.HasSuffix(r.URL.Path, "/versions/1.0.0"):
			_, _ = w.Write([]byte(`{"versionKey":{"system":"NPM","name":"app","version":"1.0.0"},"advisoryKeys":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("DEPS_DEV_BASE_URL", srv.URL)
	t.Setenv("DEPS_DEV_NO_LOCAL_DATA", "1")

	cmd := RootCmd()
	cmd.SetArgs([]string{"audit", "npm", "app", "1.0.0", "--json"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("audit with DEPS_DEV_NO_LOCAL_DATA=1 failed: %v", err)
	}
	if _, err := os.Stat(defaultDBPath("deps-dev-pp-cli")); !os.IsNotExist(err) {
		t.Fatalf("expected no local store file when DEPS_DEV_NO_LOCAL_DATA=1, stat err=%v", err)
	}
}
