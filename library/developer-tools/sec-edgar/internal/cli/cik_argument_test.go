// Copyright 2026 Chris Drit and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestCIKCommandInputContract(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("SEC_EDGAR_CONFIG", filepath.Join(home, "config.toml"))
	t.Setenv("SEC_EDGAR_USER_AGENT", "CIK regression test fixture@example.invalid")

	commands := []struct {
		name string
		args []string
		path string
	}{
		{"facts company", []string{"facts", "company"}, "/api/xbrl/companyfacts/CIK0000320193.json"},
		{"submissions", []string{"submissions"}, "/submissions/CIK0000320193.json"},
	}
	cases := []struct {
		name      string
		args      []string
		wantError bool
	}{
		{"padded positional", []string{"0000320193"}, false},
		{"short positional", []string{"320193"}, false},
		{"flag", []string{"--cik", "320193"}, false},
		{"prefixed flag", []string{"--cik", "cik320193"}, false},
		{"equivalent inputs", []string{"0000320193", "--cik", "320193"}, false},
		{"missing", nil, true},
		{"empty flag", []string{"--cik="}, true},
		{"blank positional", []string{" "}, true},
		{"prefix without digits", []string{"CIK"}, true},
		{"non numeric", []string{"--cik", "abc"}, true},
		{"signed value", []string{"--cik", "-1"}, true},
		{"too many digits", []string{"--cik", "12345678901"}, true},
		{"conflicting inputs", []string{"320193", "--cik", "1181412"}, true},
		{"extra positional", []string{"320193", "1181412"}, true},
		{"empty flag with positional", []string{"320193", "--cik="}, true},
	}
	for _, command := range commands {
		for _, tc := range cases {
			t.Run(command.name+"/"+tc.name, func(t *testing.T) {
				requests := make(chan string, 4)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					requests <- r.URL.Path
					w.Header().Set("Content-Type", "application/json")
					if _, err := io.WriteString(w, `{"cik":320193,"entityName":"Fixture"}`); err != nil {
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
					if err == nil || ExitCode(err) != 2 {
						t.Fatalf("expected usage error (exit 2), got %v; output %s", err, out.String())
					}
					var envelope struct {
						Error string `json:"error"`
						Usage string `json:"usage"`
					}
					if decodeErr := json.Unmarshal(out.Bytes(), &envelope); decodeErr != nil || envelope.Error == "" || envelope.Usage == "" {
						t.Fatalf("expected structured usage error, got %q (%v)", out.String(), decodeErr)
					}
					select {
					case path := <-requests:
						t.Fatalf("invalid input made HTTP request to %s", path)
					default:
					}
					return
				}
				if err != nil {
					t.Fatalf("command failed: %v; stderr %s", err, stderr.String())
				}
				if !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "Fixture") {
					t.Fatalf("expected fixture JSON, got %q", out.String())
				}
				select {
				case path := <-requests:
					if path != command.path {
						t.Fatalf("request path = %q, want %q", path, command.path)
					}
				default:
					t.Fatal("expected a request to the fixture server")
				}
			})
		}
	}
}
