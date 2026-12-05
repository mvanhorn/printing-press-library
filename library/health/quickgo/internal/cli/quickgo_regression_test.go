// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/health/quickgo/internal/client"
	"github.com/mvanhorn/printing-press-library/library/health/quickgo/internal/config"
	"github.com/mvanhorn/printing-press-library/library/health/quickgo/internal/store"
)

// gene shared P04637 UniProtKB:P04637 must count one gene, not two.
func TestQgDedupeGenesNormalizesPrefixAndCase(t *testing.T) {
	got := qgDedupeGenes([]string{"P04637", "UniProtKB:P04637", "p04637", "P38398", "UniProtKB:P38398"})
	want := []string{"P04637", "P38398"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("qgDedupeGenes = %v, want %v", got, want)
	}
	if n := len(qgDedupeGenes([]string{"P04637", "UniProtKB:P04637"})); n >= 2 {
		t.Fatalf("one gene spelled two ways counted as %d genes; gene shared --min 2 would match it", n)
	}
}

// A secondary-ID input (GO:0006917) resolves to GO:0006915, which QuickGO
// lists among its own ancestors; lineage must drop it.
func TestQgLineageIsSelfUsesResolvedPrimary(t *testing.T) {
	if !qgLineageIsSelf("GO:0006915", "GO:0006917", "GO:0006915") {
		t.Fatal("resolved primary ID of a secondary input was not treated as self")
	}
	if !qgLineageIsSelf("GO:0006915", "GO:0006915", "GO:0006915") {
		t.Fatal("primary input not treated as self")
	}
	if qgLineageIsSelf("GO:0008150", "GO:0006917", "GO:0006915") {
		t.Fatal("a real ancestor was treated as self")
	}
}

// QuickGO envelopes report numberOfHits plus pageInfo{total=pages}; the
// pagination loop must see a total above page 1's row count.
func TestReportedCollectionTotalReadsQuickGOEnvelope(t *testing.T) {
	parse := func(s string) map[string]json.RawMessage {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	withHits := parse(`{"numberOfHits":352,"results":[{},{}],"pageInfo":{"resultsPerPage":2,"current":1,"total":176}}`)
	if got := reportedCollectionTotal(withHits); got != 352 {
		t.Fatalf("numberOfHits total = %d, want 352", got)
	}
	pageInfoOnly := parse(`{"results":[{},{}],"pageInfo":{"resultsPerPage":2,"current":1,"total":176}}`)
	if got := reportedCollectionTotal(pageInfoOnly); got <= 2 {
		t.Fatalf("pageInfo-only total = %d, want > first page size so paging continues", got)
	}
	if !envelopeMetadataKeys["numberOfHits"] || !envelopeMetadataKeys["pageInfo"] {
		t.Fatal("numberOfHits/pageInfo not registered as envelope metadata")
	}
}

// qgPage builds a QuickGO-shaped page: n result rows plus numberOfHits/pageInfo.
func qgPage(t *testing.T, n, hits, rpp, current int, withHits bool) json.RawMessage {
	t.Helper()
	rows := make([]map[string]string, n)
	for i := range rows {
		rows[i] = map[string]string{"id": "GO:" + strconv.Itoa(current*1000+i)}
	}
	pages := (hits + rpp - 1) / rpp
	body := map[string]any{"results": rows, "pageInfo": map[string]int{"resultsPerPage": rpp, "current": current, "total": pages}}
	if withHits {
		body["numberOfHits"] = hits
	}
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func qgPageFields(t *testing.T, data json.RawMessage, page, limit int) listPageFields {
	t.Helper()
	params := map[string]string{"page": strconv.Itoa(page), "limit": strconv.Itoa(limit)}
	f, _, ok := pageFieldsFrom(data, "", "", "page", "page", "limit", params, "/ontology/go/search")
	if !ok {
		t.Fatal("pageFieldsFrom did not parse a QuickGO page")
	}
	return f
}

// Single-page metadata against QuickGO's real shapes (352 hits for
// "apoptosis"): mid page continues, last page and exact multiples stop.
func TestQuickGOSinglePageHasMore(t *testing.T) {
	cases := []struct {
		name                 string
		n, hits, limit, page int
		wantMore             bool
		wantNext             string
	}{
		{"mid page", 100, 352, 100, 2, true, "3"},
		{"short last page", 52, 352, 100, 4, false, ""},
		{"exact multiple last page", 88, 352, 88, 4, false, ""},
		{"exact multiple mid page", 88, 352, 88, 3, true, "4"},
		{"single exact page", 352, 352, 352, 1, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := qgPageFields(t, qgPage(t, tc.n, tc.hits, tc.limit, tc.page, true), tc.page, tc.limit)
			if f.HasMore != tc.wantMore || f.NextCursor != tc.wantNext {
				t.Fatalf("has_more=%v next=%q, want has_more=%v next=%q", f.HasMore, f.NextCursor, tc.wantMore, tc.wantNext)
			}
			if !f.CountSet || f.Count != tc.hits {
				t.Fatalf("count=%d (set=%v), want numberOfHits %d", f.Count, f.CountSet, tc.hits)
			}
		})
	}
}

// The --all walker must stop on QuickGO's last page; on an exact multiple a
// phantom next page returns HTTP 400 and would fail the whole walk.
func TestQuickGOWalkStopsAtLastPage(t *testing.T) {
	parse := func(b json.RawMessage) map[string]json.RawMessage {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	cases := []struct {
		name                  string
		n, hits, rpp, current int
		fetched               int
		withHits, wantDone    bool
	}{
		{"exact multiple last page", 88, 352, 88, 4, 352, true, true},
		{"exact multiple mid page", 88, 352, 88, 3, 264, true, false},
		{"short last page", 52, 352, 100, 4, 352, true, true},
		{"mid page", 100, 352, 100, 2, 200, true, false},
		{"pageInfo only last page", 88, 352, 88, 4, 352, false, true},
		{"pageInfo only mid page", 88, 352, 88, 2, 176, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obj := parse(qgPage(t, tc.n, tc.hits, tc.rpp, tc.current, tc.withHits))
			total := reportedCollectionTotal(obj)
			if got := collectionWalkComplete(obj, total, tc.fetched); got != tc.wantDone {
				t.Fatalf("collectionWalkComplete=%v (total=%d fetched=%d), want %v", got, total, tc.fetched, tc.wantDone)
			}
			if tc.wantDone && total != tc.hits {
				t.Fatalf("last-page total=%d, want %d", total, tc.hits)
			}
		})
	}
}

// go list --page N and eco list --page N send no limit param; SinglePageNextCursor
// and pageFieldsFrom must use pageInfo to detect the last page and report the
// server's resultsPerPage instead of comparing itemCount against numberOfHits.
func TestQuickGOLastPageWithoutLimitParam(t *testing.T) {
	cases := []struct {
		name              string
		n, hits, rpp, cur int
		wantMore          bool
		wantNext          string
		wantReplay        int
	}{
		{"page 1 of 3", 25, 68, 25, 1, true, "2", 25},
		{"page 2 of 3", 25, 68, 25, 2, true, "3", 25},
		{"short final page 3 of 3", 18, 68, 25, 3, false, "", 0},
		{"full final page 2 of 2", 25, 50, 25, 2, false, "", 0},
		{"single page 1 of 1", 12, 12, 25, 1, false, "", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := qgPage(t, tc.n, tc.hits, tc.rpp, tc.cur, true)
			params := map[string]string{"page": strconv.Itoa(tc.cur)}
			f, replay, ok := pageFieldsFrom(data, "", "", "page", "page", "", params, "/ontology/go/terms")
			if !ok {
				t.Fatal("pageFieldsFrom failed on QuickGO page")
			}
			if f.HasMore != tc.wantMore || f.NextCursor != tc.wantNext || replay != tc.wantReplay {
				t.Fatalf("got has_more=%v next=%q replay=%d, want has_more=%v next=%q replay=%d",
					f.HasMore, f.NextCursor, replay, tc.wantMore, tc.wantNext, tc.wantReplay)
			}
			next, sawTotal, mcpReplay, ok := SinglePageNextCursor(data, "", "", "page", "page", "", params, "/ontology/go/terms")
			if !ok || !sawTotal {
				t.Fatalf("SinglePageNextCursor ok=%v sawTotal=%v, want true/true", ok, sawTotal)
			}
			if next != tc.wantNext || mcpReplay != tc.wantReplay {
				t.Fatalf("SinglePageNextCursor next=%q replay=%d, want %q/%d", next, mcpReplay, tc.wantNext, tc.wantReplay)
			}
		})
	}
}

// End-to-end CLI check: go list --page 2 and eco list --page 2 on QuickGO's
// last page report has_more: false and omit next_cursor.
func TestQuickGOListLastPageCLIMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 || page > 2 {
			http.Error(w, `{"messages":["Invalid page"]}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/ontology/go/terms":
			n := 25
			if page == 2 {
				n = 18
			}
			_, _ = w.Write(qgPage(t, n, 43, 25, page, true))
		case "/ontology/eco/terms":
			_, _ = w.Write(qgPage(t, 25, 50, 25, page, true))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("QUICKGO_BASE_URL", srv.URL)
	t.Setenv("QUICKGO_NO_CACHE", "1")
	t.Setenv("QUICKGO_CONFIG", filepath.Join(t.TempDir(), "config.toml"))

	for _, args := range [][]string{
		{"go", "list", "--page", "2", "--agent", "--no-cache"},
		{"eco", "list", "--page", "2", "--agent", "--no-cache"},
	} {
		t.Run(strings.Join(args[:2], "_"), func(t *testing.T) {
			var flags rootFlags
			cmd := newRootCmd(&flags)
			var out, errBuf bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errBuf)
			cmd.SetArgs(args)
			if err := cmd.Execute(); err != nil {
				t.Fatalf("execute %v: %v (stderr=%s)", args, err, errBuf.String())
			}
			var env struct {
				Meta struct {
					HasMore    bool   `json:"has_more"`
					NextCursor string `json:"next_cursor"`
				} `json:"meta"`
			}
			if err := json.Unmarshal(out.Bytes(), &env); err != nil {
				t.Fatalf("parse output %q: %v", out.String(), err)
			}
			if env.Meta.HasMore || env.Meta.NextCursor != "" {
				t.Fatalf("last page advertised more: has_more=%v next_cursor=%q", env.Meta.HasMore, env.Meta.NextCursor)
			}
		})
	}
}

// export go, export eco, and export annotation must stop when pageInfo.current
// reaches pageInfo.total instead of requesting a phantom page that returns HTTP 400.
func TestExportStopsAtQuickGOLastPage(t *testing.T) {
	requestedPages := map[string][]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		requestedPages[r.URL.Path] = append(requestedPages[r.URL.Path], page)
		if page < 1 || page > 2 {
			http.Error(w, `{"messages":["Invalid page"]}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/ontology/go/terms":
			n := 25
			if page == 2 {
				n = 18 // short final page, no limitParam
			}
			_, _ = w.Write(qgPage(t, n, 43, 25, page, true))
		case "/ontology/eco/terms":
			// exact-multiple full final page, no limitParam
			_, _ = w.Write(qgPage(t, 25, 50, 25, page, true))
		case "/annotation/search":
			// exact-multiple full final page, with limitParam
			_, _ = w.Write(qgPage(t, 25, 50, 25, page, true))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("QUICKGO_BASE_URL", srv.URL)
	t.Setenv("QUICKGO_NO_CACHE", "1")
	t.Setenv("QUICKGO_CONFIG", filepath.Join(t.TempDir(), "config.toml"))

	cases := []struct {
		resource string
		format   string
		path     string
		wantRows int
	}{
		{"go", "json", "/ontology/go/terms", 43},
		{"eco", "jsonl", "/ontology/eco/terms", 50},
		{"annotation", "json", "/annotation/search", 50},
	}
	for _, tc := range cases {
		t.Run(tc.resource+"_"+tc.format, func(t *testing.T) {
			requestedPages[tc.path] = nil
			var flags rootFlags
			cmd := newRootCmd(&flags)
			var out, errBuf bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errBuf)
			cmd.SetArgs([]string{"export", tc.resource, "--format", tc.format, "--no-cache"})
			if err := cmd.Execute(); err != nil {
				t.Fatalf("export %s failed: %v (stderr=%s)", tc.resource, err, errBuf.String())
			}
			if !reflect.DeepEqual(requestedPages[tc.path], []int{1, 2}) {
				t.Fatalf("requested pages for %s = %v, want [1 2]", tc.resource, requestedPages[tc.path])
			}
			if tc.format == "json" {
				var rows []json.RawMessage
				if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
					t.Fatalf("invalid JSON export output: %v", err)
				}
				if len(rows) != tc.wantRows {
					t.Fatalf("exported %d rows, want %d", len(rows), tc.wantRows)
				}
			} else {
				lines := strings.Split(strings.TrimSpace(out.String()), "\n")
				if len(lines) != tc.wantRows {
					t.Fatalf("exported %d jsonl lines, want %d", len(lines), tc.wantRows)
				}
			}
		})
	}
}

// sync must advance across QuickGO's real resultsPerPage (25) even when the
// default limit is 100, and must stop at pageInfo.current == pageInfo.total
// even when the final page is full so QuickGO never receives a phantom page+1.
func TestSyncStopsAtQuickGOLastPage(t *testing.T) {
	requestedPages := map[string][]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		requestedPages[r.URL.Path] = append(requestedPages[r.URL.Path], page)
		if page < 1 || page > 2 {
			http.Error(w, `{"messages":["Invalid page"]}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/ontology/go/terms":
			// Full final page matching pageSize.limit (100).
			_, _ = w.Write(qgPage(t, 100, 200, 100, page, true))
		case "/ontology/eco/terms":
			// Real QuickGO page size (25) < default limit (100), full final page.
			_, _ = w.Write(qgPage(t, 25, 50, 25, page, true))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{BaseURL: srv.URL}
	c := client.New(cfg, 10*time.Second, 0)

	t.Run("go_full_final_page_100", func(t *testing.T) {
		requestedPages["/ontology/go/terms"] = nil
		db, err := store.Open(filepath.Join(t.TempDir(), "go.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		var events bytes.Buffer
		res := syncResource(context.Background(), c, db, "go", "", true, 0, false, false, nil, &events)
		if res.Err != nil || res.Warn != nil {
			t.Fatalf("sync go err=%v warn=%v events=%s", res.Err, res.Warn, events.String())
		}
		if res.Count != 200 {
			t.Fatalf("sync go count=%d, want 200", res.Count)
		}
		if !reflect.DeepEqual(requestedPages["/ontology/go/terms"], []int{1, 2}) {
			t.Fatalf("sync go pages=%v, want [1 2]", requestedPages["/ontology/go/terms"])
		}
	})

	t.Run("eco_real_25_per_page_full_final_page", func(t *testing.T) {
		requestedPages["/ontology/eco/terms"] = nil
		db, err := store.Open(filepath.Join(t.TempDir(), "eco.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		var events bytes.Buffer
		res := syncResource(context.Background(), c, db, "eco", "", true, 0, false, false, nil, &events)
		if res.Err != nil || res.Warn != nil {
			t.Fatalf("sync eco err=%v warn=%v events=%s", res.Err, res.Warn, events.String())
		}
		if res.Count != 50 {
			t.Fatalf("sync eco count=%d, want 50", res.Count)
		}
		if !reflect.DeepEqual(requestedPages["/ontology/eco/terms"], []int{1, 2}) {
			t.Fatalf("sync eco pages=%v, want [1 2]", requestedPages["/ontology/eco/terms"])
		}
	})

	t.Run("eco_max_pages_1_reports_cap_truncation", func(t *testing.T) {
		requestedPages["/ontology/eco/terms"] = nil
		db, err := store.Open(filepath.Join(t.TempDir(), "eco_cap.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		var events bytes.Buffer
		res := syncResource(context.Background(), c, db, "eco", "", true, 1, false, false, nil, &events)
		if res.Err != nil {
			t.Fatalf("sync eco capped err=%v", res.Err)
		}
		if res.Count != 25 {
			t.Fatalf("sync eco capped count=%d, want 25", res.Count)
		}
		if !strings.Contains(events.String(), `"max_pages_cap_hit"`) {
			t.Fatalf("expected max_pages_cap_hit warning for 1-page capped sync, got events: %s", events.String())
		}
	})

	t.Run("declaredTotalCount_reads_numberOfHits_not_page_count", func(t *testing.T) {
		withHits := qgPage(t, 25, 48443, 25, 1, true)
		if got := declaredTotalCount(withHits); got != 48443 {
			t.Fatalf("declaredTotalCount(withHits)=%d, want 48443", got)
		}
		pageInfoOnly := qgPage(t, 25, 48443, 25, 1, false)
		if got := declaredTotalCount(pageInfoOnly); got != 0 {
			t.Fatalf("declaredTotalCount(pageInfoOnly)=%d, want 0 (pageInfo.total is page count, not row count)", got)
		}
	})
}

// Novel commands paging /annotation/search must also stop when pageInfo.current
// reaches pageInfo.total even if numberOfHits exceeds the capped page window.
func TestQgAnnotationsStopsAtPageInfoTotal(t *testing.T) {
	var pages []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		pages = append(pages, page)
		if page < 1 || page > 2 {
			http.Error(w, `{"messages":["Invalid page"]}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		body := map[string]any{
			"numberOfHits": 500,
			"results": []map[string]any{
				{"geneProductId": "UniProtKB:P04637", "goId": "GO:0006915"},
				{"geneProductId": "UniProtKB:P04637", "goId": "GO:0008150"},
			},
			"pageInfo": map[string]int{"resultsPerPage": 2, "current": page, "total": 2},
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer srv.Close()

	cfg := &config.Config{BaseURL: srv.URL}
	c := client.New(cfg, 10*time.Second, 0)

	rows, total, err := qgAnnotations(context.Background(), c, map[string]string{"geneProductId": "P04637"}, 0)
	if err != nil {
		t.Fatalf("qgAnnotations err=%v", err)
	}
	if total != 500 || len(rows) != 4 {
		t.Fatalf("got len(rows)=%d total=%d, want 4/500", len(rows), total)
	}
	if !reflect.DeepEqual(pages, []int{1, 2}) {
		t.Fatalf("qgAnnotations pages=%v, want [1 2]", pages)
	}
}
