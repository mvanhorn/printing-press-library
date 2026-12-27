// Copyright 2026 mvanhorn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runAuthStatus(t *testing.T, config string, env map[string]string, asJSON bool) string {
	t.Helper()
	for _, k := range []string{"JIRA_API_TOKEN", "JIRA_EMAIL", "JIRA_OAUTH2", "JIRA_BASE_URL", "JIRA_CONFIG"} {
		t.Setenv(k, env[k])
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := newAuthStatusCmd(&rootFlags{configPath: path, asJSON: asJSON})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs(nil)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestAuthStatusCountsEveryCredential(t *testing.T) {
	basic := map[string]string{"JIRA_API_TOKEN": "tok", "JIRA_EMAIL": "me@example.com"}
	for name, tc := range map[string]struct {
		config string
		env    map[string]string
		want   string
	}{
		"api token and email":               {"", basic, "Credentials present"},
		"api token beside an expired oauth": {"access_token = \"old\"\ntoken_expiry = 2020-01-01T00:00:00Z\n", basic, "Credentials present"},
		"oauth env token":                   {"", map[string]string{"JIRA_OAUTH2": "tok"}, "Credentials present"},
		"expired stored token":              {"access_token = \"old\"\ntoken_expiry = 2020-01-01T00:00:00Z\n", nil, "Token expired"},
		"api token without email":           {"", map[string]string{"JIRA_API_TOKEN": "tok"}, "Not authenticated"},
		"nothing":                           {"", nil, "Not authenticated"},
	} {
		t.Run(name, func(t *testing.T) {
			if out := runAuthStatus(t, tc.config, tc.env, false); !strings.Contains(out, tc.want) {
				t.Fatalf("auth status = %q, want it to contain %q", out, tc.want)
			}
		})
	}
}

func TestAuthStatusJSONReportsAPIToken(t *testing.T) {
	out := runAuthStatus(t, "", map[string]string{"JIRA_API_TOKEN": "tok", "JIRA_EMAIL": "me@example.com"}, true)
	var got struct {
		Authenticated bool   `json:"authenticated"`
		Source        string `json:"source"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v in %q", err, out)
	}
	if !got.Authenticated || got.Source != "env:JIRA_API_TOKEN+JIRA_EMAIL" {
		t.Fatalf("got %+v", got)
	}
}

func TestDefaultSyncSkipsEndpointsThatNeedParameters(t *testing.T) {
	defaults := map[string]bool{}
	for _, r := range defaultSyncResources() {
		defaults[r] = true
	}
	for _, r := range []string{"config", "group-member", "jira-search", "jira-search-jql", "user", "user-bulk-migration"} {
		if defaults[r] {
			t.Errorf("%s is synced by default", r)
		}
		if _, err := syncResourcePath(r); err != nil {
			t.Errorf("%s can no longer be synced by name: %v", r, err)
		}
	}
	for _, r := range []string{"issue", "users", "project"} {
		if !defaults[r] {
			t.Errorf("%s is missing from the default sync", r)
		}
	}
}
