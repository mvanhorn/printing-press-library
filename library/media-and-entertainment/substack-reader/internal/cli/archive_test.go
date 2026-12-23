// Copyright 2026 Maxime Delavergne and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/substack-reader/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/substack-reader/internal/store"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/substack-reader/internal/substack"
)

// archiveServer mimics the archive endpoint as checked live on 2026-12-23: it
// answers 400 for an offset or a limit above 25, and pages by nextCursor. Page
// sizes follow pages, so short and empty pages can sit in the middle.
func archiveServer(t *testing.T, pages []int, requests *[]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		*requests = append(*requests, q.Get("limit")+"@"+q.Get("cursor"))
		limit, err := strconv.Atoi(q.Get("limit"))
		if err != nil || limit < 1 || limit > 25 || q.Has("offset") {
			http.Error(w, `{"errors":[{"location":"query","msg":"Invalid value"}]}`, http.StatusBadRequest)
			return
		}
		page, start := 0, 0
		if c := q.Get("cursor"); c != "" {
			if _, err := fmt.Sscanf(c, "p%d-%d", &page, &start); err != nil {
				http.Error(w, "bad cursor", http.StatusBadRequest)
				return
			}
		}
		first := 0
		for _, size := range pages[:page] {
			first += size
		}
		end := min(start+limit, pages[page])
		posts := []map[string]int{}
		for i := start; i < end; i++ {
			posts = append(posts, map[string]int{"id": first + i + 1})
		}
		body := map[string]any{"posts": posts, "nextCursor": nil}
		if end < pages[page] {
			body["nextCursor"] = fmt.Sprintf("p%d-%d", page, end)
		} else if page+1 < len(pages) {
			body["nextCursor"] = fmt.Sprintf("p%d-0", page+1)
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func fetchFrom(srv *httptest.Server) func(int, string) ([]json.RawMessage, string, error) {
	c := substack.NewClient()
	return func(n int, cursor string) ([]json.RawMessage, string, error) {
		return c.FetchArchivePage(context.Background(), srv.URL, "new", n, cursor)
	}
}

const noLimit = int(^uint(0) >> 1)

func TestArchiveWalkFollowsTheCursor(t *testing.T) {
	for _, tc := range []struct {
		name      string
		pages     []int
		limit     int
		archived  int
		exhausted bool
		requests  string
	}{
		{"no limit", []int{25, 25, 4}, noLimit, 54, true, "[25@ 25@p1-0 25@p2-0]"},
		{"short page in the middle", []int{23, 25, 2}, noLimit, 50, true, "[25@ 25@p1-0 25@p2-0]"},
		{"empty page with a cursor", []int{3, 0, 2}, noLimit, 5, true, "[25@ 25@p1-0 25@p2-0]"},
		{"empty archive", []int{0}, 50, 0, true, "[25@]"},
		{"limit with posts left", []int{25, 25, 25}, 30, 30, false, "[25@ 5@p1-0]"},
		{"limit equal to the archive", []int{25, 5}, 30, 30, true, "[25@ 5@p1-0]"},
		{"limit above the archive", []int{25, 5}, 50, 30, true, "[25@ 25@p1-0]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var requests []string
			seen := map[string]bool{}
			store := func(raw json.RawMessage) (bool, error) {
				if seen[string(raw)] {
					t.Errorf("post %s was served twice", raw)
				}
				seen[string(raw)] = true
				return true, nil
			}
			archived, skipped, exhausted, err := archiveWalk(tc.limit, substack.MaxArchivePageSize, fetchFrom(archiveServer(t, tc.pages, &requests)), store)
			if err != nil {
				t.Fatalf("archiveWalk error = %v", err)
			}
			if archived != tc.archived || skipped != 0 || exhausted != tc.exhausted {
				t.Errorf("archived = %d, skipped = %d, exhausted = %v; want %d, 0, %v", archived, skipped, exhausted, tc.archived, tc.exhausted)
			}
			if got := fmt.Sprint(requests); got != tc.requests {
				t.Errorf("requests (limit@cursor) = %s, want %s", got, tc.requests)
			}
		})
	}
}

func TestArchiveWalkStopsOnARepeatedCursor(t *testing.T) {
	for _, cursors := range [][]string{{"a", "a"}, {"a", "b", "a"}} {
		calls := 0
		fetch := func(int, string) ([]json.RawMessage, string, error) {
			if calls == len(cursors) {
				t.Fatalf("%v: fetched again after the cursor came back", cursors)
			}
			calls++
			return []json.RawMessage{json.RawMessage(`{}`)}, cursors[calls-1], nil
		}
		archived, _, exhausted, err := archiveWalk(noLimit, 25, fetch, storeAll)
		if err == nil || !strings.Contains(err.Error(), "repeated") {
			t.Fatalf("%v: err = %v, want a repeated-cursor error", cursors, err)
		}
		if archived != len(cursors) || exhausted {
			t.Fatalf("%v: archived = %d, exhausted = %v; want %d, false", cursors, archived, exhausted, len(cursors))
		}
	}
}

func storeAll(json.RawMessage) (bool, error) { return true, nil }

// TestArchiveWalkSkippedItemsDoNotCountTowardLimit: items the store callback
// rejects (missing id) are skipped without consuming the limit budget.
func TestArchiveWalkSkippedItemsDoNotCountTowardLimit(t *testing.T) {
	var requests []string
	storeEven := func(raw json.RawMessage) (bool, error) {
		var m struct {
			ID int `json:"id"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			return false, err
		}
		return m.ID%2 == 0, nil
	}
	archived, skipped, exhausted, err := archiveWalk(3, 25, fetchFrom(archiveServer(t, []int{8}, &requests)), storeEven)
	if err != nil {
		t.Fatalf("archiveWalk error = %v", err)
	}
	if archived != 3 || skipped != 3 || exhausted {
		t.Fatalf("archived = %d, skipped = %d, exhausted = %v; want 3, 3, false", archived, skipped, exhausted)
	}
}

// TestArchiveWalkPropagatesFetchError: a fetch failure surfaces with the
// partial progress made so far.
func TestArchiveWalkPropagatesFetchError(t *testing.T) {
	calls := 0
	fetch := func(int, string) ([]json.RawMessage, string, error) {
		calls++
		if calls == 1 {
			items := make([]json.RawMessage, 10)
			for i := range items {
				items[i] = json.RawMessage(`{}`)
			}
			return items, "next", nil
		}
		return nil, "", fmt.Errorf("boom")
	}
	archived, _, exhausted, err := archiveWalk(50, 25, fetch, storeAll)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want the fetch error propagated", err)
	}
	if archived != 10 {
		t.Fatalf("archived = %d, want the 10 posts stored before the failure", archived)
	}
	if exhausted {
		t.Fatalf("exhausted = true; an aborted walk must never claim the archive is complete")
	}
}

// TestBodyTextToStore pins the body-preservation contract: a body already in
// the corpus always wins (no refetch), and --metadata-only means "do not
// fetch", never "drop what is stored".
func TestBodyTextToStore(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open temp store: %v", err)
	}
	defer db.Close()
	if err := db.Upsert("posts", "1", attachBodyText(json.RawMessage(`{"id":1}`), "stored body")); err != nil {
		t.Fatalf("seed post: %v", err)
	}

	noFetch := func() (string, error) { t.Fatal("fetch must not run"); return "", nil }
	for _, metadataOnly := range []bool{false, true} {
		got, err := bodyTextToStore(db, "1", metadataOnly, noFetch)
		if err != nil || got != "stored body" {
			t.Fatalf("metadataOnly=%v: got (%q, %v), want the stored body without a fetch", metadataOnly, got, err)
		}
	}

	got, err := bodyTextToStore(db, "2", true, noFetch)
	if err != nil || got != "" {
		t.Fatalf("metadata-only new post: got (%q, %v), want empty without a fetch", got, err)
	}
	got, err = bodyTextToStore(db, "2", false, func() (string, error) { return "fetched body", nil })
	if err != nil || got != "fetched body" {
		t.Fatalf("full-mode new post: got (%q, %v), want the fetched body", got, err)
	}
}

// TestMetadataOnlyRerunPreservesBodyText is the regression test for the
// review finding that a --metadata-only re-run erased indexed bodies: Upsert
// replaces the whole stored JSON, so the re-archive path must re-attach the
// stored body before writing.
func TestMetadataOnlyRerunPreservesBodyText(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open temp store: %v", err)
	}
	defer db.Close()

	// Full archive run stored the post with its body.
	if err := db.Upsert("posts", "42", attachBodyText(json.RawMessage(`{"id":42,"title":"t"}`), "the indexed body")); err != nil {
		t.Fatalf("seed full-run post: %v", err)
	}

	// Metadata-only re-run: fresh archive item for the same id, no fetch.
	fresh := json.RawMessage(`{"id":42,"title":"t (edited)"}`)
	body, err := bodyTextToStore(db, "42", true, func() (string, error) { t.Fatal("fetch must not run"); return "", nil })
	if err != nil {
		t.Fatalf("bodyTextToStore: %v", err)
	}
	if err := db.Upsert("posts", "42", attachBodyText(fresh, body)); err != nil {
		t.Fatalf("re-upsert: %v", err)
	}

	if got := storedBodyText(db, "42"); got != "the indexed body" {
		t.Fatalf("stored body after metadata-only re-run = %q, want it preserved", got)
	}
	var m struct {
		Title string `json:"title"`
	}
	raw, err := db.Get("posts", "42")
	if err != nil || json.Unmarshal(raw, &m) != nil || m.Title != "t (edited)" {
		t.Fatalf("metadata refresh lost: raw=%s err=%v", raw, err)
	}
}

// TestNovelArchiveHelpWires smoke-tests that the archive command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelArchiveHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"archive", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("archive --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "archive"} {
		if !strings.Contains(help, want) {
			t.Fatalf("archive --help missing %q in output:\n%s", want, help)
		}
	}
}
