// Copyright 2026 Nikica Jokic and contributors. Licensed under Apache-2.0. See LICENSE.

// PATCH(notion-all-follows-next-cursor): regression guard for #886.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// maxTestRequests ends a runaway loop: past it the test server reports no more
// pages. The commands run with --no-cache so every page reaches the server.
const maxTestRequests = 10

func runAllPages(t *testing.T, args []string, page func(cursor string) string) (string, int, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("NOTION_CONFIG", filepath.Join(home, "config.toml"))
	t.Setenv("NOTION_TOKEN", "test-token")

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if requests.Add(1) > maxTestRequests {
			fmt.Fprint(w, `{"object":"list","results":[],"next_cursor":null,"has_more":false}`)
			return
		}
		fmt.Fprint(w, page(r.URL.Query().Get("start_cursor")))
	}))
	defer server.Close()
	t.Setenv("NOTION_BASE_URL", server.URL)

	root := RootCmd()
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"--json", "--no-cache", "--data-source", "live"}, append(args, "--all")...))
	err := root.Execute()
	return out.String(), int(requests.Load()), err
}

func TestAllFollowsNextCursor(t *testing.T) {
	const id = "21ef2ab1-3bb8-80d3-86e2-fa66a1a7938a"
	for _, tc := range []struct {
		args  []string
		field string // response key that holds the items
	}{
		{[]string{"blocks", "children", "list", id}, "results"},
		{[]string{"comments", "list", "--block-id", id}, "results"},
		{[]string{"custom-emojis"}, "results"},
		{[]string{"data-sources", "templates", "list-data-source", id}, "templates"},
		{[]string{"file-uploads", "list"}, "results"},
		{[]string{"pages", "properties", "retrieve-a-page-property", id, "title"}, "results"},
		{[]string{"users", "get"}, "results"},
		{[]string{"views", "list"}, "results"},
		{[]string{"views", "queries", "get-view-query-results", id, id}, "results"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			pages := map[string]string{
				"":   `{"object":"list","%s":[{"id":"item-1"},{"id":"item-2"}],"next_cursor":"c2","has_more":true}`,
				"c2": `{"object":"list","%s":[{"id":"item-3"}],"next_cursor":"c3","has_more":true}`,
				"c3": `{"object":"list","%s":[{"id":"item-4"}],"next_cursor":null,"has_more":false}`,
			}
			out, requests, err := runAllPages(t, tc.args, func(cursor string) string {
				return fmt.Sprintf(pages[cursor], tc.field)
			})
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if requests != 3 {
				t.Errorf("sent %d requests, want 3", requests)
			}
			var got struct {
				Results []struct {
					ID string `json:"id"`
				} `json:"results"`
			}
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("decoding output %q: %v", out, err)
			}
			var ids []string
			for _, item := range got.Results {
				ids = append(ids, item.ID)
			}
			if want := "item-1 item-2 item-3 item-4"; strings.Join(ids, " ") != want {
				t.Errorf("items = %v, want %s", ids, want)
			}
		})
	}
}

func TestAllStopsWhenCursorDoesNotAdvance(t *testing.T) {
	for _, tc := range []struct {
		name, nextCursor, wantErr string
		wantRequests              int
	}{
		{"no cursor", `null`, "returned no next cursor", 1},
		{"same cursor again", `"c2"`, `returned cursor "c2" again`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, requests, err := runAllPages(t, []string{"users", "get"}, func(string) string {
				return `{"object":"list","results":[{"id":"item-1"}],"next_cursor":` + tc.nextCursor + `,"has_more":true}`
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want it to contain %q", err, tc.wantErr)
			}
			if requests != tc.wantRequests {
				t.Errorf("sent %d requests, want %d", requests, tc.wantRequests)
			}
		})
	}
}
