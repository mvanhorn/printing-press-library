// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/mastodon/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/mastodon/internal/store"
)

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), err
}

// An --instance host must keep --dry-run: the preview never reaches the network.
func TestInstanceClientKeepsDryRun(t *testing.T) {
	testenv.Isolate(t)
	flags := &rootFlags{dryRun: true}
	c, host, err := instanceClient(flags, "fosstodon.org")
	if err != nil {
		t.Fatalf("instanceClient: %v", err)
	}
	if host != "fosstodon.org" || !c.IsDryRun() {
		t.Fatalf("host=%q dryRun=%v, want fosstodon.org and true", host, c.IsDryRun())
	}
}

func TestTimelinesPublicInstanceDryRunIsPreview(t *testing.T) {
	testenv.Isolate(t)
	out, err := runRoot(t, "timelines", "public", "--instance", "fosstodon.org", "--dry-run", "--json")
	if err != nil {
		t.Fatalf("dry-run error: %v\n%s", err, out)
	}
	if !strings.Contains(out, "dry-run") && !strings.Contains(out, "dry_run") {
		t.Fatalf("expected a dry-run preview, got:\n%s", out)
	}
}

// timelines public --instance must use the queried instance's store, and the
// override must not leak into the next command.
func TestTimelinesPublicInstanceSelectsInstanceStore(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("MASTODON_BASE_URL", "https://mastodon.social")
	if _, err := runRoot(t, "timelines", "public", "--instance", "Fosstodon.org", "--dry-run", "--json"); err != nil {
		t.Fatalf("timelines public: %v", err)
	}
	if got := filepath.Base(defaultDBPath("mastodon-pp-cli")); got != "data-fosstodon.org.db" {
		t.Fatalf("store after --instance = %q, want data-fosstodon.org.db", got)
	}
	if _, err := runRoot(t, "trends", "tags", "--dry-run", "--json"); err != nil {
		t.Fatalf("trends tags: %v", err)
	}
	if got := filepath.Base(defaultDBPath("mastodon-pp-cli")); got != "data.db" {
		t.Fatalf("store override leaked into next command: %q", got)
	}
}

// Offline trends tags/links must read the rows sync wrote for those endpoints,
// not trending statuses.
func TestTrendsTagsAndLinksReadTheirOwnStore(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("MASTODON_BASE_URL", "https://mastodon.social")
	db, err := store.Open(defaultDBPath("mastodon-pp-cli"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := db.UpsertTrends(json.RawMessage(`{"id":"111","content":"<p>a trending status</p>","url":"https://mastodon.social/@a/111"}`)); err != nil {
		t.Fatalf("seed status: %v", err)
	}
	if err := db.Upsert("trends-tags", "rustlang", json.RawMessage(`{"name":"rustlang","url":"https://mastodon.social/tags/rustlang"}`)); err != nil {
		t.Fatalf("seed tag: %v", err)
	}
	if err := db.Upsert("trends-links", "https://example.org/story", json.RawMessage(`{"url":"https://example.org/story","title":"A story"}`)); err != nil {
		t.Fatalf("seed link: %v", err)
	}
	db.Close()

	out, err := runRoot(t, "trends", "tags", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("trends tags local: %v\n%s", err, out)
	}
	if !strings.Contains(out, "rustlang") || strings.Contains(out, "a trending status") {
		t.Fatalf("trends tags local returned the wrong rows:\n%s", out)
	}
	out, err = runRoot(t, "trends", "links", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("trends links local: %v\n%s", err, out)
	}
	if !strings.Contains(out, "A story") || strings.Contains(out, "a trending status") {
		t.Fatalf("trends links local returned the wrong rows:\n%s", out)
	}
}

func TestSyncPageSizesMatchEndpointCaps(t *testing.T) {
	want := map[string]int{"directory": 80, "trends": 40, "trends-links": 20, "trends-tags": 20, "timelines": 40}
	for res, n := range want {
		if got := determinePaginationDefaults(res).limit; got != n {
			t.Errorf("%s page size = %d, want %d", res, got, n)
		}
	}
}

// A server that caps trends/tags at 20 per page must still be walked past
// page one.
func TestSyncTrendsTagsWalksCappedPages(t *testing.T) {
	testenv.Isolate(t)
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/trends/tags" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[]`))
			return
		}
		atomic.AddInt32(&calls, 1)
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit > 20 {
			limit = 20
		}
		total := 30
		items := []map[string]any{}
		for i := offset; i < total && i < offset+limit; i++ {
			items = append(items, map[string]any{"name": "tag" + strconv.Itoa(i), "url": "https://x.test/tags/tag" + strconv.Itoa(i)})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(items)
	}))
	defer srv.Close()
	t.Setenv("MASTODON_BASE_URL", srv.URL)
	dbPath := filepath.Join(t.TempDir(), "sync.db")
	if out, err := runRoot(t, "sync", "--resources", "trends-tags", "--full", "--db", dbPath, "--json"); err != nil {
		t.Fatalf("sync: %v\n%s", err, out)
	}
	if atomic.LoadInt32(&calls) < 2 {
		t.Fatalf("sync made %d trends/tags requests, want at least 2 (paging stopped after one capped page)", calls)
	}
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	var n int
	if err := db.DB().QueryRow(`SELECT COUNT(*) FROM resources WHERE resource_type = 'trends-tags'`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 30 {
		t.Fatalf("synced %d tags, want 30", n)
	}
}

// Each local read answers from the rows sync writes for that endpoint; reads
// sync never covers refuse local mode instead of returning another endpoint's
// rows.
func TestInstanceAndTimelineLocalReadsUseMatchingStore(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("MASTODON_BASE_URL", "https://mastodon.social")
	db, err := store.Open(defaultDBPath("mastodon-pp-cli"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	_ = db.UpsertTimelines(json.RawMessage(`{"id":"5","content":"<p>public post</p>"}`))
	_ = db.UpsertInstance(json.RawMessage(`{"id":"1","text":"Be nice rule"}`))
	_ = db.Upsert("instance-activity", "w1", json.RawMessage(`{"week":"w1","statuses":"10"}`))
	_ = db.Upsert("instance-domain-blocks", "bad.example", json.RawMessage(`{"domain":"bad.example","severity":"suspend"}`))
	db.Close()

	ok := map[string][]string{
		"public post":  {"timelines", "public", "--data-source", "local", "--json"},
		"Be nice rule": {"instance", "rules", "--data-source", "local", "--json"},
		"w1":           {"instance", "activity", "--data-source", "local", "--json"},
		"bad.example":  {"instance", "domain-blocks", "--data-source", "local", "--json"},
	}
	for want, args := range ok {
		out, err := runRoot(t, args...)
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%v: err=%v, want %q in:\n%s", args, err, want, out)
		}
	}
	for _, args := range [][]string{
		{"instance", "get", "--data-source", "local", "--json"},
		{"instance", "peers", "--data-source", "local", "--json"},
		{"timelines", "tag", "rust", "--data-source", "local", "--json"},
	} {
		out, err := runRoot(t, args...)
		if err == nil || strings.Contains(out, "Be nice rule") || strings.Contains(out, "public post") {
			t.Errorf("%v must refuse local mode, got err=%v out=\n%s", args, err, out)
		}
	}
}
