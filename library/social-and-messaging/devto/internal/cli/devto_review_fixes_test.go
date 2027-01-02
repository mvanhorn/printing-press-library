// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/devto/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/devto/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/devto/internal/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.OpenWithContext(context.Background(), defaultDBPath("devto-pp-cli"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return db
}

// Two top-level comments by the same author must be stored as two rows keyed
// by id_code, and an offline get-by-id must find each one.
func TestCommentsKeyedByIDCode(t *testing.T) {
	testenv.Isolate(t, cliutil.DataDir)
	db := openTestStore(t)
	items := []json.RawMessage{
		json.RawMessage(`{"type_of":"comment","id_code":"aaa11","body_html":"<p>first</p>","user":{"user_id":7,"username":"same","name":"Same Person"},"children":[]}`),
		json.RawMessage(`{"type_of":"comment","id_code":"bbb22","body_html":"<p>second</p>","user":{"user_id":7,"username":"same","name":"Same Person"},"children":[]}`),
	}
	if _, _, err := db.UpsertBatch("comments", items); err != nil {
		t.Fatalf("UpsertBatch: %v", err)
	}
	if n, err := db.Count("comments"); err != nil || n != 2 {
		t.Fatalf("comments count = %d (err %v), want 2", n, err)
	}
	db.Close()

	for _, id := range []string{"aaa11", "bbb22"} {
		stdout, stderr, err := runRootArgs(t, "comments", "get-by-id", id, "--data-source", "local", "--json")
		if err != nil {
			t.Fatalf("comments get-by-id %s: %v (stderr=%q)", id, err, stderr)
		}
		if !strings.Contains(stdout, id) {
			t.Errorf("comments get-by-id %s output missing id: %q", id, stdout)
		}
	}
}

// articles get-latest reads the articles-latest partition that
// `sync --resources articles-latest` writes, never the separate articles feed.
func TestArticlesGetLatestReadsLatestPartition(t *testing.T) {
	testenv.Isolate(t, cliutil.DataDir)
	db := openTestStore(t)
	if _, _, err := db.UpsertBatch("articles-latest", []json.RawMessage{json.RawMessage(`{"id":101,"title":"fresh latest post"}`)}); err != nil {
		t.Fatalf("seed articles-latest: %v", err)
	}
	if _, _, err := db.UpsertBatch("articles", []json.RawMessage{json.RawMessage(`{"id":202,"title":"top feed post"}`)}); err != nil {
		t.Fatalf("seed articles: %v", err)
	}
	if _, _, err := db.UpsertBatch("tags-supported", []json.RawMessage{json.RawMessage(`{"id":9,"name":"supportedtag"}`)}); err != nil {
		t.Fatalf("seed tags-supported: %v", err)
	}
	db.Close()

	stdout, stderr, err := runRootArgs(t, "articles", "get-latest", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("get-latest local: %v (stderr=%q)", err, stderr)
	}
	if !strings.Contains(stdout, "fresh latest post") || strings.Contains(stdout, "top feed post") {
		t.Errorf("get-latest local read the wrong partition: %q", stdout)
	}

	stdout, stderr, err = runRootArgs(t, "tags", "get-supported", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("tags get-supported local: %v (stderr=%q)", err, stderr)
	}
	if !strings.Contains(stdout, "supportedtag") {
		t.Errorf("tags get-supported local missing synced row: %q", stdout)
	}
}

// A response-cache hit must not be written back over a fresher synced row.
func TestCacheHitIsNotWrittenBackToStore(t *testing.T) {
	testenv.Isolate(t, cliutil.DataDir, cliutil.CacheDir)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":55,"title":"cached post","comments_count":1}]`))
	}))
	defer srv.Close()
	t.Setenv("DEVTO_BASE_URL", srv.URL)

	if _, stderr, err := runRootArgs(t, "articles", "get", "--json"); err != nil {
		t.Fatalf("first articles get: %v (stderr=%q)", err, stderr)
	}

	// A later sync saw the fresh count.
	db := openTestStore(t)
	if _, _, err := db.UpsertBatch("articles", []json.RawMessage{json.RawMessage(`{"id":55,"title":"cached post","comments_count":5}`)}); err != nil {
		t.Fatalf("fresh sync upsert: %v", err)
	}
	db.Close()

	if _, stderr, err := runRootArgs(t, "articles", "get", "--json"); err != nil {
		t.Fatalf("second articles get: %v (stderr=%q)", err, stderr)
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("server hits = %d, want 1 (second read should be a cache hit)", got)
	}

	db = openTestStore(t)
	defer db.Close()
	row, err := db.Get("articles", "55")
	if err != nil {
		t.Fatalf("get stored article: %v", err)
	}
	var got struct {
		CommentsCount int `json:"comments_count"`
	}
	if err := json.Unmarshal(row, &got); err != nil {
		t.Fatalf("decode row: %v", err)
	}
	if got.CommentsCount != 5 {
		t.Errorf("stored comments_count = %d, want 5 (cache hit overwrote fresh sync)", got.CommentsCount)
	}
}
