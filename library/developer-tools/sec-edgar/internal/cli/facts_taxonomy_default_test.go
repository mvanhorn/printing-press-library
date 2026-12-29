// Copyright 2026 Chris Drit and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// facts get and facts frame default --taxonomy to us-gaap, matching
// cross-section, so omitting the flag fetches us-gaap data instead of
// failing with a usage error that looks like an empty result once stderr
// is redirected. An explicitly empty value is still rejected.
func TestFactsTaxonomyDefaultsToUSGAAP(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("SEC_EDGAR_CONFIG", filepath.Join(home, "config.toml"))
	t.Setenv("SEC_EDGAR_USER_AGENT", "taxonomy regression test fixture@example.invalid")

	commands := []struct {
		name string
		args []string
		path string // request path with %s for the taxonomy
	}{
		{
			"facts get",
			[]string{"facts", "get", "--cik", "0000320193", "--tag", "NetIncomeLoss"},
			"/api/xbrl/companyconcept/CIK0000320193/%s/NetIncomeLoss.json",
		},
		{
			"facts frame",
			[]string{"facts", "frame", "--tag", "Revenues", "--unit", "USD", "--period", "CY2024Q1"},
			"/api/xbrl/frames/%s/Revenues/USD/CY2024Q1.json",
		},
	}
	cases := []struct {
		name         string
		args         []string
		wantTaxonomy string
		wantError    bool
	}{
		{"omitted", nil, "us-gaap", false},
		{"explicit dei", []string{"--taxonomy", "dei"}, "dei", false},
		{"explicitly empty", []string{"--taxonomy="}, "", true},
	}
	for _, command := range commands {
		for _, tc := range cases {
			t.Run(command.name+"/"+tc.name, func(t *testing.T) {
				requests := make(chan string, 4)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					requests <- r.URL.Path
					w.Header().Set("Content-Type", "application/json")
					if _, err := io.WriteString(w, `{"taxonomy":"us-gaap","tag":"NetIncomeLoss"}`); err != nil {
						t.Errorf("fixture response: %v", err)
					}
				}))
				defer server.Close()
				t.Setenv("SEC_EDGAR_BASE_URL", server.URL)

				root := RootCmd()
				var out, stderr bytes.Buffer
				root.SetOut(&out)
				root.SetErr(&stderr)
				args := append([]string{"--json", "--no-cache", "--data-source", "live"}, command.args...)
				root.SetArgs(append(args, tc.args...))
				err := root.Execute()

				if tc.wantError {
					if err == nil {
						t.Fatalf("expected an error for an empty --taxonomy; output %s", out.String())
					}
					if len(requests) != 0 {
						t.Fatalf("expected no request for an empty --taxonomy, got %q", <-requests)
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v; stderr %s", err, stderr.String())
				}
				if len(requests) != 1 {
					t.Fatalf("expected one request, got %d", len(requests))
				}
				want := fmt.Sprintf(command.path, tc.wantTaxonomy)
				if got := <-requests; got != want {
					t.Fatalf("request path = %q, want %q", got, want)
				}
			})
		}
	}
}
