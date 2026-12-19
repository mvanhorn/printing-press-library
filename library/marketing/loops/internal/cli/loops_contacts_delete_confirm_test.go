package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestLoopsWorkflowNodeDeleteLocalDryRun(t *testing.T) {
	for _, command := range []string{"delete-workflow", "delete-workflow-recursively"} {
		t.Run(command, func(t *testing.T) {
			for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "LOOPS_SEND_JOURNAL_DIR"} {
				t.Setenv(name, t.TempDir())
			}
			var mu sync.Mutex
			var requests []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				requests = append(requests, r.Method+" "+r.URL.Path)
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet && r.URL.Path == "/v1/api-key" {
					_, _ = w.Write([]byte(`{"success":true,"teamName":"Synthetic Team"}`))
				} else {
					_, _ = w.Write([]byte(`{"success":true}`))
				}
			}))
			defer server.Close()
			t.Setenv("LOOPS_BASE_URL", server.URL)
			t.Setenv("LOOPS_API_KEY", "synthetic")

			stdin, err := os.CreateTemp(t.TempDir(), "stdin-*.json")
			if err != nil {
				t.Fatal(err)
			}
			defer stdin.Close()
			if _, err := stdin.WriteString(`{"expectedRevisionId":"synthetic-revision"}`); err != nil {
				t.Fatal(err)
			}
			if _, err := stdin.Seek(0, 0); err != nil {
				t.Fatal(err)
			}
			originalStdin := os.Stdin
			os.Stdin = stdin
			defer func() { os.Stdin = originalStdin }()

			out, err := runLoopsCommand(t, "workflows", "nodes", command, "synthetic-workflow", "synthetic-node", "--stdin", "--dry-run", "--confirm-destructive", "--team", "Synthetic Team", "--json", "--no-cache", "--no-learn")
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(requests) != 0 {
				t.Errorf("requests = %v, want none", requests)
			}
			var result map[string]any
			if err := json.Unmarshal([]byte(out), &result); err != nil {
				t.Fatalf("invalid stdout JSON: %v; output = %s", err, out)
			}
			if result["dry_run"] != true || result["executed"] != false || result["preview"] == nil {
				t.Errorf("expected unexecuted dry-run preview: %s", out)
			}
		})
	}
}

func TestLoopsContactsDeleteConfirmation(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		wantErr string
		execute bool
	}{
		{name: "default_preview"},
		{name: "execute_requires_confirmation", args: []string{"--execute", "--team", "Synthetic Team"}, wantErr: "--confirm-destructive"},
		{name: "confirmation_requires_team", args: []string{"--confirm-destructive"}, wantErr: "--team"},
		{name: "explicit_dry_run", args: []string{"--confirm-destructive", "--dry-run"}},
		{name: "mismatched_confirmation", args: []string{"--confirm-send", "--team", "Synthetic Team"}},
		{name: "confirmation_executes", args: []string{"--confirm-destructive", "--team", "Synthetic Team"}, execute: true},
		{name: "explicit_execution", args: []string{"--execute", "--confirm-destructive", "--team", "Synthetic Team"}, execute: true},
	}
	variants := []struct {
		name string
		args []string
	}{
		{name: "default"},
		{name: "agent", args: []string{"--agent"}},
		{name: "json", args: []string{"--json"}},
	}
	for _, tc := range cases {
		for _, variant := range variants {
			t.Run(tc.name+"/"+variant.name, func(t *testing.T) {
				for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "LOOPS_SEND_JOURNAL_DIR"} {
					t.Setenv(name, t.TempDir())
				}
				type request struct {
					method string
					path   string
					body   map[string]any
				}
				var mu sync.Mutex
				var requests []request
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					call := request{method: r.Method, path: r.URL.Path}
					if r.Method == http.MethodPost && r.URL.Path == "/v1/contacts/delete" {
						if err := json.NewDecoder(r.Body).Decode(&call.body); err != nil {
							t.Errorf("decode delete body: %v", err)
						}
					}
					mu.Lock()
					requests = append(requests, call)
					mu.Unlock()
					w.Header().Set("Content-Type", "application/json")
					switch {
					case r.Method == http.MethodGet && r.URL.Path == "/v1/api-key":
						_, _ = w.Write([]byte(`{"success":true,"teamName":"Synthetic Team"}`))
					case r.Method == http.MethodPost && r.URL.Path == "/v1/contacts/delete":
						_, _ = w.Write([]byte(`{"success":true,"message":"Contact deleted."}`))
					default:
						w.WriteHeader(http.StatusNotFound)
					}
				}))
				defer server.Close()
				t.Setenv("LOOPS_BASE_URL", server.URL)
				t.Setenv("LOOPS_API_KEY", "synthetic")
				args := []string{"contacts", "delete", "--body-json", `{"email":"synthetic-person@example.test"}`, "--no-cache", "--no-learn"}
				args = append(args, tc.args...)
				args = append(args, variant.args...)
				out, err := runLoopsCommand(t, args...)
				if tc.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
						t.Errorf("error = %v, want %s", err, tc.wantErr)
					}
				} else if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				mu.Lock()
				defer mu.Unlock()
				if !tc.execute {
					if len(requests) != 0 {
						t.Errorf("requests = %+v, want none", requests)
					}
				} else {
					if len(requests) != 2 || requests[0].method != http.MethodGet || requests[0].path != "/v1/api-key" || requests[1].method != http.MethodPost || requests[1].path != "/v1/contacts/delete" {
						t.Fatalf("requests = %+v, want team verification then one contact delete", requests)
					}
					if body := requests[1].body; len(body) != 1 || body["email"] != "synthetic-person@example.test" {
						t.Errorf("delete body = %v, want only the synthetic email", body)
					}
				}
				if tc.wantErr == "" {
					var result map[string]any
					if err := json.Unmarshal([]byte(out), &result); err != nil {
						t.Fatalf("invalid stdout JSON: %v; output = %s", err, out)
					}
					if tc.execute {
						if result["dry_run"] == true {
							t.Errorf("execution returned a dry-run preview: %s", out)
						}
					} else if result["dry_run"] != true || result["executed"] != false {
						t.Errorf("expected unexecuted dry-run preview: %s", out)
					}
				}
			})
		}
	}
}
