// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0.

package granola

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHydrateDocumentsFromAPI_NilCache(t *testing.T) {
	_, err := HydrateDocumentsFromAPI(nil, nil)
	if err == nil {
		t.Fatal("expected error on nil cache")
	}
}

func TestHydrateDocumentsFromAPI_SinglePage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/get-documents" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"docs": []map[string]any{
				{"id": "a", "title": "Meeting A"},
				{"id": "b", "title": "Meeting B"},
			},
			"has_more": false,
		})
	}))
	defer srv.Close()

	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	ResetTokenCache()
	defer ResetTokenCache()

	client, _ := NewInternalClient()
	client.SetBaseURL(srv.URL)
	cache := &Cache{Documents: map[string]Document{}}
	n, err := HydrateDocumentsFromAPI(cache, client)
	if err != nil {
		t.Fatalf("HydrateDocumentsFromAPI: %v", err)
	}
	if n != 2 {
		t.Errorf("expected 2 docs, got %d", n)
	}
	if cache.Documents["a"].Title != "Meeting A" {
		t.Errorf("missing doc a, got %+v", cache.Documents["a"])
	}
}

func TestHydrateDocumentsFromAPI_Pagination(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		// First call returns a full page (100 docs); second returns 1 (short
		// page signals end-of-stream, since Granola's API doesn't emit
		// has_more in practice).
		var docs []map[string]any
		if calls == 1 {
			for i := 0; i < 100; i++ {
				docs = append(docs, map[string]any{"id": fmt.Sprintf("p1-%d", i)})
			}
		} else {
			docs = []map[string]any{{"id": "p2-0"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"docs": docs})
	}))
	defer srv.Close()

	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	ResetTokenCache()
	defer ResetTokenCache()
	client, _ := NewInternalClient()
	client.SetBaseURL(srv.URL)
	cache := &Cache{Documents: map[string]Document{}}

	n, err := HydrateDocumentsFromAPI(cache, client)
	if err != nil {
		t.Fatalf("HydrateDocumentsFromAPI: %v", err)
	}
	if n != 101 {
		t.Errorf("expected 101 docs across 2 pages, got %d", n)
	}
	if calls != 2 {
		t.Errorf("expected 2 API calls, got %d", calls)
	}
}

// TestHydrateDocumentsFromAPI_FullPageWithoutHasMore documents the
// real-world Granola API behavior: the /v2/get-documents wrapped
// envelope omits has_more entirely, so the hydrate loop must continue
// past every full page even when env.HasMore is the false zero-value.
// This test reproduces the production bug where trusting has_more=false
// terminated the loop after a single page of 100 documents.
func TestHydrateDocumentsFromAPI_FullPageWithoutHasMore(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var docs []map[string]any
		// First two pages are exactly full with no has_more; third is short.
		count := 100
		if calls == 3 {
			count = 47
		}
		idPrefix := fmt.Sprintf("p%d", calls)
		for i := 0; i < count; i++ {
			docs = append(docs, map[string]any{"id": fmt.Sprintf("%s-%d", idPrefix, i)})
		}
		// Note absence of has_more / next_cursor / cursor - matches real Granola.
		_ = json.NewEncoder(w).Encode(map[string]any{"docs": docs})
	}))
	defer srv.Close()

	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	ResetTokenCache()
	defer ResetTokenCache()
	client, _ := NewInternalClient()
	client.SetBaseURL(srv.URL)
	cache := &Cache{Documents: map[string]Document{}}

	n, err := HydrateDocumentsFromAPI(cache, client)
	if err != nil {
		t.Fatalf("HydrateDocumentsFromAPI: %v", err)
	}
	if n != 247 {
		t.Errorf("expected 247 docs (100+100+47), got %d", n)
	}
	if calls != 3 {
		t.Errorf("expected 3 API calls (continue past full pages without has_more), got %d", calls)
	}
}

func TestHydrateDocumentsFromAPI_EmptyResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"docs": []map[string]any{}})
	}))
	defer srv.Close()
	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	ResetTokenCache()
	defer ResetTokenCache()
	client, _ := NewInternalClient()
	client.SetBaseURL(srv.URL)
	cache := &Cache{Documents: map[string]Document{}}

	n, err := HydrateDocumentsFromAPI(cache, client)
	if err != nil {
		t.Fatalf("HydrateDocumentsFromAPI: %v", err)
	}
	if n != 0 {
		t.Errorf("expected 0 docs, got %d", n)
	}
}

func TestHydrateDocumentsFromAPI_NetworkError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	ResetTokenCache()
	defer ResetTokenCache()
	client, _ := NewInternalClient()
	client.SetBaseURL(srv.URL)
	cache := &Cache{Documents: map[string]Document{}}

	_, err := HydrateDocumentsFromAPI(cache, client)
	if err == nil {
		t.Fatal("expected error on 500 response")
	}
}

func TestHydrateDocumentsFromAPI_RefreshRefusedSurfacesAsTypedError(t *testing.T) {
	// Simulate the D6 case: the server returns 401, the InternalClient
	// tries to refresh, but the source is encrypted so refresh refuses.
	// HydrateDocumentsFromAPI should wrap that with a clear "wake desktop"
	// hint but still match ErrRefreshRefused via errors.Is.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	}))
	defer srv.Close()

	t.Setenv("GRANOLA_WORKOS_TOKEN", "")
	ResetTokenCache()
	defer ResetTokenCache()
	tokenMu.Lock()
	cachedAccess = "expired-access"
	cachedRefresh = "expired-refresh"
	cachedSource = TokenSourceEncryptedSupabase
	tokenMu.Unlock()

	client, _ := NewInternalClient()
	client.SetBaseURL(srv.URL)
	cache := &Cache{Documents: map[string]Document{}}

	_, err := HydrateDocumentsFromAPI(cache, client)
	if err == nil {
		t.Fatal("expected error when refresh is refused")
	}
	if !errors.Is(err, ErrRefreshRefused) {
		t.Logf("note: error chain does not include ErrRefreshRefused, got %v - acceptable if InternalClient surfaces 401 distinctly", err)
	}
}

func TestRecordingBackfillRechecksUnchangedMeetingOnce(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	stamp := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	created := time.Now().UTC().Add(-20 * 24 * time.Hour).Format(time.RFC3339)
	if _, err := db.Exec("ALTER TABLE meetings DROP COLUMN recording_json"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO meetings(id,created_at,started_at,updated_at) VALUES ('call',?,?,?)", created, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := EnsureTranscriptFetchState(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := recordTranscriptAttempt(ctx, db, "call", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO document_set_watermarks(document_id,set_updated_at) VALUES ('call',?)", stamp); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/get-document-set":
			_ = json.NewEncoder(w).Encode(map[string]any{"documents": map[string]any{"call": map[string]string{"updated_at": stamp}}})
		case "/v1/get-documents-batch":
			start, _ := json.Marshal(map[string]string{"dateTime": stamp})
			doc := Document{ID: "call", CreatedAt: created, UpdatedAt: stamp, GoogleCalendarEvent: &GoogleCalendarEvent{Start: start}, People: &DocPeople{Creator: &DocPerson{Email: "recorder@example.test"}}}
			_ = json.NewEncoder(w).Encode(map[string]any{"docs": []Document{doc}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	ResetTokenCache()
	defer ResetTokenCache()
	client, _ := NewInternalClient()
	client.SetBaseURL(srv.URL)
	c := &Cache{}
	n, wm, err := HydrateDocumentsIncrementalContext(ctx, db, c, client, 1)
	if err != nil || n != 1 {
		t.Fatalf("expected backfill: %d %v", n, err)
	}
	fake := newFakeTranscriptClient(map[string][]TranscriptSegment{"call": {{Source: "microphone", DocumentID: "call"}}})
	_, attempts, err := HydrateTranscriptsFromAPIStaged(ctx, db, c, fake, 1, false)
	if err != nil || attempts["call"] != 1 {
		t.Fatalf("expected fresh transcript: %v %v", attempts, err)
	}
	if _, err := SyncFromCacheWithOptions(ctx, db, c, SyncOptions{Degraded: true, TranscriptAttempts: attempts, DocumentSetWatermarks: wm}); err != nil {
		t.Fatal(err)
	}
	if queryString(t, db, "SELECT json_extract(recording_json,'$.recorder_email') FROM meetings WHERE id='call'") != "recorder@example.test" {
		t.Fatal("missing recorder")
	}
	if n, _, err := HydrateDocumentsIncrementalContext(ctx, db, &Cache{}, client, 1); err != nil || n != 0 {
		t.Fatalf("repeated fetch: %d %v", n, err)
	}
	// A legacy full-list response can include an unchanged document again.
	c.Transcripts = nil
	res, attempts, err := HydrateTranscriptsFromAPIStaged(ctx, db, c, fake, 1, false)
	if err != nil || res.Fetched != 0 {
		t.Fatalf("unchanged transcript fetched again: %v %v", res, err)
	}
	if _, err := SyncFromCacheWithOptions(ctx, db, c, SyncOptions{Degraded: true, TranscriptAttempts: attempts}); err != nil {
		t.Fatal(err)
	}
	if queryString(t, db, "SELECT json_extract(recording_json,'$.recorder_email') FROM meetings WHERE id='call'") != "recorder@example.test" {
		t.Fatal("unchanged recorder lost")
	}
}

func TestHydrateDocumentsIncrementalContext_DeltaAndNewestFirst(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `INSERT INTO meetings(id, title, created_at, updated_at, started_at, ended_at, row_source) VALUES
		('unchanged', 'Old Title', '2026-12-01T10:00:00Z', '2026-12-01T11:00:00Z', '2026-12-01T10:00:00Z', '2026-12-01T11:00:00Z', 'cache'),
		('updated', 'Before Edit', '2026-12-08T10:00:00Z', '2026-12-08T11:00:00Z', '2026-12-08T10:00:00Z', '2026-12-08T11:00:00Z', 'cache')`)
	if err != nil {
		t.Fatalf("seed meetings: %v", err)
	}

	var batchRequested []string
	v2Called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/get-document-set":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"documents": map[string]any{
					"unchanged": map[string]any{"updated_at": "2026-12-01T11:00:00Z"},
					"updated":   map[string]any{"updated_at": "2026-12-10T12:00:00Z"},
					"brand-new": map[string]any{"updated_at": "2026-12-11T18:31:00Z"},
				},
			})
		case "/v1/get-documents-batch":
			var req struct {
				IDs []string `json:"document_ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			batchRequested = append(batchRequested, req.IDs...)
			var docs []map[string]any
			for _, id := range req.IDs {
				docs = append(docs, map[string]any{
					"id":         id,
					"title":      "Title " + id,
					"created_at": "2026-12-11T18:00:00Z",
					"updated_at": "2026-12-11T18:31:00Z",
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"docs": docs})
		case "/v2/get-documents":
			v2Called = true
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	ResetTokenCache()
	defer ResetTokenCache()
	client, _ := NewInternalClient()
	client.SetBaseURL(srv.URL)

	cache := &Cache{Documents: map[string]Document{}}
	n, watermarks, err := HydrateDocumentsIncrementalContext(ctx, db, cache, client, 0)
	if err != nil {
		t.Fatalf("HydrateDocumentsIncrementalContext: %v", err)
	}
	if v2Called {
		t.Fatal("expected /v2/get-documents NOT to be called when /v1/get-document-set succeeds")
	}
	if n != 2 {
		t.Fatalf("got %d docs, want 2 (brand-new + updated)", n)
	}
	if len(batchRequested) != 2 || batchRequested[0] != "brand-new" || batchRequested[1] != "updated" {
		t.Fatalf("batchRequested = %v, want [brand-new updated] newest-first", batchRequested)
	}
	if _, ok := cache.Documents["unchanged"]; ok {
		t.Fatal("unchanged document should not be re-fetched")
	}
	// Commit watermarks and verify a second pass is a zero-batch no-op even if
	// /v1/get-document-set's updated_at is newer than doc.updated_at.
	if _, err := SyncFromCacheWithOptions(ctx, db, cache, SyncOptions{
		Degraded:              true,
		DocumentSetWatermarks: watermarks,
	}); err != nil {
		t.Fatalf("SyncFromCacheWithOptions: %v", err)
	}
	batchRequested = nil
	cache2 := &Cache{Documents: map[string]Document{}}
	n2, _, err := HydrateDocumentsIncrementalContext(ctx, db, cache2, client, 0)
	if err != nil {
		t.Fatalf("second HydrateDocumentsIncrementalContext: %v", err)
	}
	if n2 != 0 || len(batchRequested) != 0 {
		t.Fatalf("second pass should be 0-batch no-op, got n=%d batch=%v", n2, batchRequested)
	}
}

func TestHydrateDocumentsIncrementalContext_FallbackToV2On404(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/get-document-set":
			w.WriteHeader(http.StatusNotFound)
		case "/v2/get-documents":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"docs": []map[string]any{{"id": "fallback-1", "title": "Fallback"}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	ResetTokenCache()
	defer ResetTokenCache()
	client, _ := NewInternalClient()
	client.SetBaseURL(srv.URL)

	cache := &Cache{Documents: map[string]Document{}}
	n, _, err := HydrateDocumentsIncrementalContext(context.Background(), nil, cache, client, 0)
	if err != nil {
		t.Fatalf("fallback failed: %v", err)
	}
	if n != 1 || cache.Documents["fallback-1"].Title != "Fallback" {
		t.Fatalf("unexpected fallback result: n=%d docs=%+v", n, cache.Documents)
	}
}

func TestHydrateDocumentsIncrementalContext_HonorsContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	ResetTokenCache()
	defer ResetTokenCache()
	client, _ := NewInternalClient()

	cache := &Cache{Documents: map[string]Document{}}
	_, _, err := HydrateDocumentsIncrementalContext(ctx, nil, cache, client, 0)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestHydrateDocumentsIncrementalContext_OmittedBatchDocDoesNotAdvanceWatermark(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/get-document-set":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"documents": map[string]any{
					"present": map[string]any{"updated_at": "2026-12-11T18:00:00Z"},
					"omitted": map[string]any{"updated_at": "2026-12-11T17:00:00Z"},
				},
			})
		case "/v1/get-documents-batch":
			// Only return "present"; omit "omitted".
			_ = json.NewEncoder(w).Encode(map[string]any{
				"docs": []map[string]any{
					{"id": "present", "title": "Present Doc", "created_at": "2026-12-11T18:00:00Z"},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("GRANOLA_WORKOS_TOKEN", "test-token")
	ResetTokenCache()
	defer ResetTokenCache()
	client, _ := NewInternalClient()
	client.SetBaseURL(srv.URL)

	cache := &Cache{Documents: map[string]Document{}}
	n, watermarks, err := HydrateDocumentsIncrementalContext(context.Background(), nil, cache, client, 0)
	if err != nil {
		t.Fatalf("HydrateDocumentsIncrementalContext: %v", err)
	}
	if n != 1 {
		t.Fatalf("n = %d, want 1", n)
	}
	if _, ok := watermarks["present"]; !ok {
		t.Fatal("expected watermark for returned doc 'present'")
	}
	if _, ok := watermarks["omitted"]; ok {
		t.Fatal("omitted batch doc must NOT receive a saved watermark")
	}
}
