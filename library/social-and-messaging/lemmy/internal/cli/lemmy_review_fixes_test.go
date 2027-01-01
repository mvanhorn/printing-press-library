// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/internal/cliutil/testenv"
)

func modlogEntries(key, action string, from, n int) string {
	rows := make([]string, 0, n)
	for i := from; i < from+n; i++ {
		rows = append(rows, fmt.Sprintf(`{"%s":{"id":%d,"when_":"2026-12-01T00:00:00Z"}}`, action, i))
	}
	return `"` + key + `":[` + strings.Join(rows, ",") + `]`
}

// export modlog must flatten every action list and page until all of them are
// empty, not write the first response as one record.
func TestExportModlogPagesAndFlattens(t *testing.T) {
	testenv.Isolate(t)
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/modlog") {
			http.NotFound(w, r)
			return
		}
		page := r.URL.Query().Get("page")
		pages = append(pages, page+"/"+r.URL.Query().Get("limit"))
		w.Header().Set("Content-Type", "application/json")
		switch page {
		case "1":
			fmt.Fprint(w, "{"+modlogEntries("removed_posts", "mod_remove_post", 1, 50)+","+modlogEntries("banned", "mod_ban", 1, 2)+`,"locked_posts":[]}`)
		case "2":
			fmt.Fprint(w, "{"+modlogEntries("removed_posts", "mod_remove_post", 51, 50)+`,"banned":[],"locked_posts":[]}`)
		case "3":
			fmt.Fprint(w, "{"+modlogEntries("removed_posts", "mod_remove_post", 101, 7)+`,"banned":[],"locked_posts":[]}`)
		default:
			fmt.Fprint(w, `{"removed_posts":[],"banned":[],"locked_posts":[]}`)
		}
	}))
	defer srv.Close()
	t.Setenv("LEMMY_BASE_URL", srv.URL+"/api/v3")

	cmd := RootCmd()
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"export", "modlog", "--format", "jsonl", "--no-cache"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("export modlog: %v\n%s", err, errOut.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 109 {
		t.Fatalf("exported %d rows, want 109 (50+2, 50, 7); pages=%v", len(lines), pages)
	}
	ids := map[string]bool{}
	for _, line := range lines {
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("bad row %q: %v", line, err)
		}
		id, _ := row["id"].(string)
		if id == "" || row["action"] == nil || row["action_type"] == nil {
			t.Fatalf("row missing flattened fields: %s", line)
		}
		ids[id] = true
	}
	if len(ids) != 109 || !ids["banned:2"] || !ids["removed_posts:107"] {
		t.Fatalf("unexpected ids (%d unique)", len(ids))
	}
	if len(pages) != 3 || pages[0] != "1/50" {
		t.Fatalf("expected pages 1..3 with limit 50 (stop on short page), got %v", pages)
	}
}

// --agent must keep a lone failed row's error and the comments counts.
func TestInstanceCompareAgentKeepsErrorAndComments(t *testing.T) {
	testenv.Isolate(t)
	site := `{"version":"0.19.5","admins":[{}],"site_view":{"site":{"name":"X"},"local_site":{"registration_mode":"Open","federation_enabled":true},"counts":{"users":10,"communities":2,"posts":30,"comments":40,"users_active_day":1,"users_active_week":2,"users_active_month":3}}}`
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, site)
	}))
	defer ok.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer bad.Close()

	cmd := RootCmd()
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"instance", "compare", ok.URL, ok.URL, bad.URL, "--agent", "--no-cache"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("instance compare: %v\n%s", err, errOut.String())
	}
	var env struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil || len(env.Results) != 3 {
		t.Fatalf("unexpected output (%v):\n%s", err, out.String())
	}
	for i, row := range env.Results[:2] {
		if row["comments"] != float64(40) {
			t.Fatalf("row %d lost comments: %v", i, row)
		}
	}
	if e, _ := env.Results[2]["error"].(string); e == "" {
		t.Fatalf("failed row lost its error under --agent: %v", env.Results[2])
	}
}

// communities compare: same compaction guard for a single not-found row.
func TestCommunitiesCompareAgentKeepsErrorAndComments(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("name") == "missing" {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"couldnt_find_community"}`)
			return
		}
		fmt.Fprint(w, `{"moderators":[{}],"community_view":{"community":{"name":"`+r.URL.Query().Get("name")+`","actor_id":"https://example.org/c/x","title":"T"},"counts":{"subscribers":5,"posts":6,"comments":7}}}`)
	}))
	defer srv.Close()
	t.Setenv("LEMMY_BASE_URL", srv.URL+"/api/v3")

	cmd := RootCmd()
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"communities", "compare", "a", "b", "missing", "--agent", "--no-cache"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("communities compare: %v\n%s", err, errOut.String())
	}
	var env struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil || len(env.Results) != 3 {
		t.Fatalf("unexpected output (%v):\n%s", err, out.String())
	}
	if env.Results[0]["comments"] != float64(7) {
		t.Fatalf("row lost comments: %v", env.Results[0])
	}
	if e, _ := env.Results[2]["error"].(string); e == "" {
		t.Fatalf("missing row lost its error under --agent: %v", env.Results[2])
	}
}
