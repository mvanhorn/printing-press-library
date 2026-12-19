// Copyright 2026 Nikica Jokic and contributors. Licensed under Apache-2.0. See LICENSE.

// PATCH(notion-page-size-flags-are-int): regression guard for #860.
// Notion's page_size is an integer on every endpoint, so --page-size is an
// int flag everywhere, and databases query accepts --page-size like the rest
// of the CLI while keeping --limit as a hidden alias (saved profiles that use
// either name keep working; a flag typed on the command line wins).

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageSizeFlagsAreInts(t *testing.T) {
	root := RootCmd()
	for _, path := range [][]string{
		{"blocks", "children", "list"},
		{"data-sources", "query", "post-database"},
		{"notion-search"},
		{"users", "get"},
		{"comments", "list"},
		{"databases", "query"},
	} {
		cmd, _, err := root.Find(path)
		if err != nil || cmd == nil {
			t.Fatalf("command %v not found: %v", path, err)
		}
		f := cmd.Flags().Lookup("page-size")
		if f == nil {
			t.Errorf("%s has no --page-size flag", strings.Join(path, " "))
			continue
		}
		if got := f.Value.Type(); got != "int" {
			t.Errorf("%s --page-size is %s, want int", strings.Join(path, " "), got)
		}
	}

	cmd, _, _ := root.Find([]string{"databases", "query"})
	if f := cmd.Flags().Lookup("limit"); f == nil || !f.Hidden {
		t.Errorf("databases query --limit should remain as a hidden alias, got %+v", f)
	}
}

func TestFractionalPageSizeIsRejected(t *testing.T) {
	// Keep the command away from the real API even if flag parsing let the
	// value through.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("NOTION_CONFIG", filepath.Join(home, "config.toml"))
	t.Setenv("NOTION_BASE_URL", "http://127.0.0.1:1")

	root := RootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"blocks", "children", "list", "abc12345-0000-0000-0000-000000000000", "--page-size", "2.5"})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), `invalid argument "2.5" for "--page-size"`) {
		t.Fatalf("expected --page-size 2.5 to be rejected while parsing flags, got %v", err)
	}
}

func TestDatabasesQueryPageSizeAndLimitAlias(t *testing.T) {
	const dbID = "21ef2ab1-3bb8-80d3-86e2-fa66a1a7938a"
	cases := []struct {
		name      string
		profile   map[string]string // saved profile applied with --profile saved
		args      []string
		want      any // page_size in the body; nil means absent
		wantError bool
	}{
		{"page-size", nil, []string{"--page-size", "10"}, float64(10), false},
		{"legacy limit", nil, []string{"--limit", "7"}, float64(7), false},
		{"both, same value", nil, []string{"--page-size", "5", "--limit", "5"}, float64(5), false},
		{"neither", nil, nil, nil, false},
		{"both, different values", nil, []string{"--page-size", "5", "--limit", "9"}, nil, true},
		{"profile limit", map[string]string{"limit": "7"}, nil, float64(7), false},
		{"profile page-size", map[string]string{"page-size": "8"}, nil, float64(8), false},
		{"explicit page-size beats profile limit", map[string]string{"limit": "7"}, []string{"--page-size", "3"}, float64(3), false},
		{"explicit limit beats profile page-size", map[string]string{"page-size": "8"}, []string{"--limit", "4"}, float64(4), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("NOTION_CONFIG", filepath.Join(home, "config.toml"))
			t.Setenv("NOTION_TOKEN", "test-token")
			args := []string{"--json", "databases", "query", dbID}
			if tc.profile != nil {
				store, err := json.Marshal(map[string]any{"profiles": map[string]any{
					"saved": map[string]any{"name": "saved", "values": tc.profile},
				}})
				if err != nil {
					t.Fatal(err)
				}
				dir := filepath.Join(home, ".notion-pp-cli")
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "profiles.json"), store, 0o600); err != nil {
					t.Fatal(err)
				}
				args = append(args, "--profile", "saved")
			}

			bodies := make(chan map[string]any, 4)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1/databases/"+dbID+"/query" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decoding request body: %v", err)
				}
				bodies <- body
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"object":"list","results":[],"has_more":false}`)
			}))
			defer server.Close()
			t.Setenv("NOTION_BASE_URL", server.URL)

			root := RootCmd()
			var out, errOut bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&errOut)
			root.SetArgs(append(args, tc.args...))
			err := root.Execute()

			if tc.wantError {
				if err == nil || ExitCode(err) != 2 {
					t.Fatalf("expected usage error (exit 2), got %v", err)
				}
				if len(bodies) != 0 {
					t.Fatalf("expected no request, got body %v", <-bodies)
				}
				return
			}
			if err != nil {
				t.Fatalf("Execute() error = %v; stderr=%q", err, errOut.String())
			}
			if len(bodies) != 1 {
				t.Fatalf("expected one request, got %d", len(bodies))
			}
			got, has := (<-bodies)["page_size"]
			if tc.want == nil {
				if has {
					t.Fatalf("body has unexpected page_size %v", got)
				}
				return
			}
			if got != tc.want {
				t.Fatalf("page_size = %v, want %v", got, tc.want)
			}
		})
	}
}
