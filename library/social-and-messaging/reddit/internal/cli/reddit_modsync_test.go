// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: mod-sync snapshot, pagination, ban-key, expiry, account-path
// and local-parent regressions.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/client"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/config"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/store"
)

func TestAccountConfigPathsAreSeparateDirs(t *testing.T) {
	a, err := accountConfigPath("alpha")
	if err != nil {
		t.Fatal(err)
	}
	b, err := accountConfigPath("beta")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(a) == filepath.Dir(b) {
		t.Fatalf("accounts share a directory (and so credentials): %s, %s", a, b)
	}
}

func TestListingRowRosterKeyAndExpiry(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	idA, rawA, okA := listingRow("roster", "SubA", map[string]any{"name": "test-user", "days_left": 5.0}, now)
	idB, _, okB := listingRow("roster", "SubB", map[string]any{"name": "test-user"}, now)
	if !okA || !okB || idA == idB {
		t.Fatalf("ban rows in two subs must have distinct ids: %q %q", idA, idB)
	}
	var m map[string]any
	_ = json.Unmarshal(rawA, &m)
	if got := banDaysLeft(m, now.Add(3*24*time.Hour)); got != 2 {
		t.Fatalf("days left after 3 days = %v, want 2", got)
	}
	if got := banDaysLeft(m, now.Add(5*24*time.Hour-time.Hour)); got <= 0 {
		t.Fatalf("ban with an hour left = %v, want > 0", got)
	}
	if got := banDaysLeft(map[string]any{"days_left": 4.0}, now); got != 4 {
		t.Fatalf("legacy row fallback = %v, want 4", got)
	}
}

func TestReplaceSubredditSnapshotKeepsOtherSubs(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	row := func(id, sub string) store.SnapshotRow {
		return store.SnapshotRow{ID: id, Data: json.RawMessage(fmt.Sprintf(`{"name":%q,"subreddit":%q}`, id, sub))}
	}
	if err := db.ReplaceSubredditSnapshot("modqueue", "SubA", []store.SnapshotRow{row("t3_a1", "SubA"), row("t3_a2", "SubA")}); err != nil {
		t.Fatal(err)
	}
	if err := db.ReplaceSubredditSnapshot("modqueue", "SubB", []store.SnapshotRow{row("t3_b1", "SubB")}); err != nil {
		t.Fatal(err)
	}
	// t3_a1 was approved on Reddit; the next complete fetch omits it.
	if err := db.ReplaceSubredditSnapshot("modqueue", "suba", []store.SnapshotRow{row("t3_a2", "SubA")}); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, m := range mirrorThings(db, "modqueue", 0) {
		got[sVal(m, "name")] = true
	}
	if got["t3_a1"] || !got["t3_a2"] || !got["t3_b1"] || len(got) != 2 {
		t.Fatalf("snapshot rows = %v, want t3_a2 and t3_b1", got)
	}
}

func TestFetchAllPagesFollowsCursor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("after") == "" {
			fmt.Fprint(w, `{"kind":"Listing","data":{"after":"t3_p1","children":[{"data":{"name":"t3_p1","display_name":"SubA"}}]}}`)
			return
		}
		fmt.Fprint(w, `{"kind":"Listing","data":{"after":null,"children":[{"data":{"name":"t3_p2","display_name":"SubB"}}]}}`)
	}))
	defer srv.Close()
	c := client.New(&config.Config{BaseURL: srv.URL, AccessToken: "test-token", Path: filepath.Join(t.TempDir(), "config.toml")}, 5*time.Second, 0)
	c.HTTPClient = srv.Client()
	c.NoCache = true
	rows, err := fetchAllPages(context.Background(), c, "/r/SubA/about/modqueue", 1, "modqueue", "SubA")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2 across both pages", len(rows))
	}
	subs, err := fetchModeratedSubs(context.Background(), c)
	if err != nil || !slices.Equal(subs, []string{"SubA", "SubB"}) {
		t.Fatalf("moderated subreddits = %v, %v; want both pages", subs, err)
	}
}

func TestModSyncReportsPartialFailureAndKeepsSuccessfulModlog(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/r/SubA/about/log":
			fmt.Fprint(w, `{"data":{"children":[{"data":{"id":"ban","mod":"test-mod","action":"banuser","subreddit":"SubA"}},{"data":{"id":"unban","mod":"test-mod","action":"unbanuser","subreddit":"SubA"}}]}}`)
		case "/r/SubA/about/banned":
			http.Error(w, `{"message":"Forbidden","error":403}`, http.StatusForbidden)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	t.Setenv("REDDIT_BASE_URL", srv.URL)

	var out bytes.Buffer
	cmd := RootCmd()
	cmd.SetArgs([]string{"mod-sync", "--sub", "SubA", "--resources", "modlog,roster", "--json"})
	cmd.SetOut(&out)
	if err := cmd.Execute(); err == nil {
		t.Fatal("partial sync returned success")
	}
	var syncResult modSyncResult
	if err := json.Unmarshal(out.Bytes(), &syncResult); err != nil || syncResult.Total != 2 || syncResult.Errors["SubA/roster"] == "" {
		t.Fatalf("expected successful modlog and roster error in report: %s (%v)", &out, err)
	}

	out.Reset()
	cmd = RootCmd()
	cmd.SetArgs([]string{"mod-audit", "--weeks", "0", "--json"})
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var audit modAuditView
	if err := json.Unmarshal(out.Bytes(), &audit); err != nil || len(audit.Moderators) != 1 || audit.Moderators[0].Bans != 1 || audit.Moderators[0].Other != 1 {
		t.Fatalf("expected one ban and one other action: %s (%v)", &out, err)
	}
}

func TestVoteSendsExplicitZeroDirection(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/vote" || r.FormValue("dir") != "0" {
			t.Errorf("expected a vote request with dir=0, got %s %s with dir=%q", r.Method, r.URL.Path, r.FormValue("dir"))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, "{}")
	}))
	defer srv.Close()
	t.Setenv("REDDIT_BASE_URL", srv.URL)

	for _, directionFlag := range []string{"--direction", "--dir"} {
		cmd := RootCmd()
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs([]string{"vote", "--id", "t3_sample", directionFlag, "0", "--yes", "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%s: %v", directionFlag, err)
		}
	}
}

func TestLocalParentMatchesSubredditField(t *testing.T) {
	obj := map[string]any{"name": "t3_x", "subreddit": "SubA"}
	if !localItemStoredParentMatches(obj, localPathParent{Type: "r", ID: "SubA"}) {
		t.Fatal("synced modqueue row must match its /r/{subreddit} parent")
	}
	if localItemStoredParentMatches(obj, localPathParent{Type: "r", ID: "SubB"}) {
		t.Fatal("row matched the wrong subreddit")
	}
}

func TestFetchAllPagesRejectsNonListing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"error":"unexpected"}`)
	}))
	defer srv.Close()
	c := client.New(&config.Config{BaseURL: srv.URL, AccessToken: "test-token", Path: filepath.Join(t.TempDir(), "config.toml")}, 5*time.Second, 0)
	c.HTTPClient = srv.Client()
	c.NoCache = true
	if _, err := fetchAllPages(context.Background(), c, "/r/SubA/about/modqueue", 100, "modqueue", "SubA"); err == nil {
		t.Fatal("a non-Listing 200 must fail instead of yielding an empty snapshot")
	}
}
