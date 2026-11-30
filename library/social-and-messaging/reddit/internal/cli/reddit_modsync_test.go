// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: mod-sync snapshot, pagination, ban-key, expiry, account-path
// and local-parent regressions.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/client"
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
			fmt.Fprint(w, `{"kind":"Listing","data":{"after":"t3_p1","children":[{"kind":"t3","data":{"name":"t3_p1","author":"test-a"}}]}}`)
			return
		}
		fmt.Fprint(w, `{"kind":"Listing","data":{"after":null,"children":[{"kind":"t3","data":{"name":"t3_p2","author":"test-b"}}]}}`)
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
