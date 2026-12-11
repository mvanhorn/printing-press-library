// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0.

package granola

import (
	"context"
	"testing"
)

func seedDocs(cache *Cache, ids ...string) {
	if cache.Documents == nil {
		cache.Documents = map[string]Document{}
	}
	for i, id := range ids {
		// Descending timestamps so the first id is newest.
		cache.Documents[id] = Document{
			ID:        id,
			CreatedAt: []string{"2026-08-03", "2026-08-02", "2026-08-01", "2026-07-31"}[i%4],
		}
	}
}

func TestTranscriptCandidatesSkipAttemptedAndDeleted(t *testing.T) {
	deleted := "gone"
	cache := &Cache{Documents: map[string]Document{
		"new":     {ID: "new", CreatedAt: "2026-08-03"},
		"old":     {ID: "old", CreatedAt: "2026-07-01"},
		"done":    {ID: "done", CreatedAt: "2026-08-02"},
		"deleted": {ID: "deleted", CreatedAt: "2026-08-03", DeletedAt: &deleted},
	}}
	got := transcriptCandidates(cache, map[string]bool{"done": true})

	if len(got) != 2 {
		t.Fatalf("want 2 candidates (attempted and deleted excluded), got %v", got)
	}
	// Newest first: a bounded run should spend its budget on recent meetings.
	if got[0] != "new" || got[1] != "old" {
		t.Errorf("candidates not ordered newest-first: %v", got)
	}
}

func TestHydrateTranscriptsRecordsAttemptForEmptyResult(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	cache := &Cache{}
	seedDocs(cache, "m1")

	client := newFakeTranscriptClient(map[string][]TranscriptSegment{"m1": nil})
	res, err := HydrateTranscriptsFromAPI(ctx, db, cache, client, 0)
	if err != nil {
		t.Fatalf("HydrateTranscriptsFromAPI: %v", err)
	}
	if res.Fetched != 1 || res.WithSegments != 0 {
		t.Errorf("fetched=%d withSegments=%d, want 1/0", res.Fetched, res.WithSegments)
	}

	// The point of the state table: a meeting that genuinely has no transcript
	// must stop being asked about, or every sync re-pays for it forever.
	attempted, err := transcriptAttemptedIDs(ctx, db)
	if err != nil {
		t.Fatalf("transcriptAttemptedIDs: %v", err)
	}
	if !attempted["m1"] {
		t.Fatal("an empty result did not record an attempt")
	}
	res2, err := HydrateTranscriptsFromAPI(ctx, db, cache, client, 0)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if res2.Fetched != 0 {
		t.Errorf("second pass re-fetched %d already-attempted documents", res2.Fetched)
	}
}

func TestHydrateTranscriptsFillsCacheAndRespectsBudget(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	cache := &Cache{}
	seedDocs(cache, "a", "b", "c")

	segs := []TranscriptSegment{{Text: "hello", Source: "microphone"}}
	client := newFakeTranscriptClient(map[string][]TranscriptSegment{"a": segs, "b": segs, "c": segs})

	res, err := HydrateTranscriptsFromAPI(ctx, db, cache, client, 2)
	if err != nil {
		t.Fatalf("HydrateTranscriptsFromAPI: %v", err)
	}
	if res.Fetched != 2 {
		t.Errorf("budget not honored: fetched %d, want 2", res.Fetched)
	}
	if res.Remaining != 1 {
		t.Errorf("remaining=%d, want 1 so the caller can tell the user to re-run", res.Remaining)
	}
	if len(cache.Transcripts) != 2 {
		t.Errorf("cache.Transcripts has %d entries, want 2", len(cache.Transcripts))
	}
	if res.Segments != 2 {
		t.Errorf("segment total=%d, want 2", res.Segments)
	}

	// A second pass picks up exactly the one left behind.
	res2, err := HydrateTranscriptsFromAPI(ctx, db, cache, client, 2)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if res2.Fetched != 1 || res2.Remaining != 0 {
		t.Errorf("resume pass fetched=%d remaining=%d, want 1/0", res2.Fetched, res2.Remaining)
	}
}

func TestHydrateTranscriptsSkipsPerDocumentFailures(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	cache := &Cache{}
	seedDocs(cache, "ok1", "missing", "ok2")

	client := newFakeTranscriptClient(map[string][]TranscriptSegment{
		"ok1": {{Text: "one"}},
		"ok2": {{Text: "two"}},
	})
	client.errs = map[string]error{"missing": ErrNoteNotFound}

	res, err := HydrateTranscriptsFromAPI(ctx, db, cache, client, 0)
	if err != nil {
		t.Fatalf("one unreadable document must not fail the run: %v", err)
	}
	if res.WithSegments != 2 {
		t.Errorf("withSegments=%d, want 2", res.WithSegments)
	}
	if len(res.Skipped) != 1 || res.Skipped[0] != "missing" {
		t.Errorf("skipped=%v, want [missing]", res.Skipped)
	}
	// The skipped document is still recorded, so it is not retried forever.
	attempted, _ := transcriptAttemptedIDs(ctx, db)
	if !attempted["missing"] {
		t.Error("a skippable failure did not record an attempt")
	}
}

func TestHydrateTranscriptsStopsOnRunWideFailure(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	cache := &Cache{}
	seedDocs(cache, "a", "b", "c")

	client := newFakeTranscriptClient(nil)
	// An auth failure will hit every remaining document identically; grinding
	// through hundreds of them helps nobody.
	client.errs = map[string]error{"a": ErrAPIUnauthorized, "b": ErrAPIUnauthorized, "c": ErrAPIUnauthorized}

	if _, err := HydrateTranscriptsFromAPI(ctx, db, cache, client, 0); err == nil {
		t.Fatal("a non-skippable failure should stop the run")
	}
}

// fakeTranscriptClient stands in for the internal API.
type fakeTranscriptClient struct {
	segs map[string][]TranscriptSegment
	errs map[string]error
}

func newFakeTranscriptClient(segs map[string][]TranscriptSegment) *fakeTranscriptClient {
	if segs == nil {
		segs = map[string][]TranscriptSegment{}
	}
	return &fakeTranscriptClient{segs: segs}
}

func (f *fakeTranscriptClient) GetDocumentTranscript(id string) ([]TranscriptSegment, error) {
	if err, ok := f.errs[id]; ok {
		return nil, err
	}
	return f.segs[id], nil
}

func TestHydrateTranscriptsStagedCommitsAtomicallyAndRepairsOrphans(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	// Seed an existing meeting in SQLite (not present in the incremental delta)
	// plus an orphaned transcript_fetch_state row claiming 42 segments when
	// transcript_segments has 0 rows, and a legitimate empty-transcript row (0).
	if _, err := db.ExecContext(ctx, `INSERT INTO meetings(id, title, created_at, updated_at, started_at, ended_at, transcript_available, row_source) VALUES
		('orphan-1', 'Orphaned Meeting', '2026-12-10T19:00:00Z', '2026-12-10T19:30:00Z', '2026-12-10T19:00:00Z', '2026-12-10T19:30:00Z', 0, 'cache'),
		('empty-1', 'No Recording', '2026-12-10T18:00:00Z', '2026-12-10T18:30:00Z', '2026-12-10T18:00:00Z', '2026-12-10T18:30:00Z', 0, 'cache')`); err != nil {
		t.Fatalf("seed meetings: %v", err)
	}
	if err := EnsureTranscriptFetchState(ctx, db); err != nil {
		t.Fatalf("EnsureTranscriptFetchState: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO transcript_fetch_state(meeting_id, fetched_at, segment_count) VALUES
		('orphan-1', '2026-12-10T19:35:00Z', 42),
		('empty-1', '2026-12-10T18:35:00Z', 0)`); err != nil {
		t.Fatalf("seed transcript_fetch_state: %v", err)
	}

	repaired, err := RepairOrphanedTranscriptFetchState(ctx, db)
	if err != nil {
		t.Fatalf("RepairOrphanedTranscriptFetchState: %v", err)
	}
	if repaired != 1 {
		t.Fatalf("repaired = %d, want 1 (orphan-1 only)", repaired)
	}

	// Incremental delta contains only 'new-1'; 'orphan-1' lives only in SQLite.
	cache := &Cache{
		Documents: map[string]Document{
			"new-1": {ID: "new-1", Title: "Brand New", CreatedAt: "2026-12-11T18:00:00Z", UpdatedAt: "2026-12-11T18:30:00Z"},
		},
	}
	client := newFakeTranscriptClient(map[string][]TranscriptSegment{
		"new-1":    {{Text: "hello new", Source: "microphone"}},
		"orphan-1": {{Text: "recovered segment", Source: "system"}},
	})

	res, staged, err := HydrateTranscriptsFromAPIStaged(ctx, db, cache, client, 10, true)
	if err != nil {
		t.Fatalf("HydrateTranscriptsFromAPIStaged: %v", err)
	}
	if res.Fetched != 2 || res.WithSegments != 2 {
		t.Fatalf("got fetched=%d withSegments=%d, want 2/2", res.Fetched, res.WithSegments)
	}
	// Crucial invariant: staged mode MUST NOT commit transcript_fetch_state yet.
	attemptedBefore, err := transcriptAttemptedIDs(ctx, db)
	if err != nil {
		t.Fatalf("transcriptAttemptedIDs before commit: %v", err)
	}
	if attemptedBefore["new-1"] || attemptedBefore["orphan-1"] {
		t.Fatalf("staged hydrate prematurely wrote transcript_fetch_state: %v", attemptedBefore)
	}
	if !attemptedBefore["empty-1"] {
		t.Fatal("RepairOrphanedTranscriptFetchState must preserve legitimate segment_count=0 rows")
	}

	// Committing SyncFromCacheWithOptions writes both meetings, segments (including
	// orphan-1 not in cache.Documents), and transcript_fetch_state atomically.
	sres, err := SyncFromCacheWithOptions(ctx, db, cache, SyncOptions{
		Degraded:           true,
		TranscriptOwner:    RowSourceAPI,
		TranscriptAttempts: staged,
	})
	if err != nil {
		t.Fatalf("SyncFromCacheWithOptions: %v", err)
	}
	if sres.Segments != 2 {
		t.Fatalf("committed segments = %d, want 2 (new-1 + orphan-1)", sres.Segments)
	}
	attemptedAfter, _ := transcriptAttemptedIDs(ctx, db)
	if !attemptedAfter["new-1"] || !attemptedAfter["orphan-1"] {
		t.Fatalf("transcript_fetch_state missing committed attempts: %v", attemptedAfter)
	}
	var orphanSegs, orphanAvail int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transcript_segments WHERE meeting_id='orphan-1'`).Scan(&orphanSegs)
	_ = db.QueryRowContext(ctx, `SELECT transcript_available FROM meetings WHERE id='orphan-1'`).Scan(&orphanAvail)
	if orphanSegs != 1 || orphanAvail != 1 {
		t.Fatalf("orphan-1 segments=%d available=%d, want 1/1", orphanSegs, orphanAvail)
	}
}
