// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0.

package granola

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// PATCH(encrypted-cache): Granola desktop stopped storing meeting documents
// in cache-v6.json around the same time the .enc encryption rolled out.
// The cache now holds transcripts/folders/recipes/panels/chats only;
// documents are fetched lazily from https://api.granola.ai/v2/get-documents.
//
// HydrateDocumentsFromAPI pages through that endpoint and stuffs the
// results into cache.Documents so the existing SyncFromCache path stays
// unchanged. SyncFromCache iterates cache.Documents to upsert meetings;
// after hydration that map carries everything sync used to read from
// cache.state.documents in the old shape.

// DefaultDocumentsPageSize matches Granola desktop's own page size for
// /v2/get-documents. Larger pages mean fewer round-trips but a higher
// chance of a 429 from the API limiter; 100 is the documented ceiling.
const DefaultDocumentsPageSize = 100

// DefaultDocumentsBatchSize caps each /v1/get-documents-batch request during
// incremental delta hydration.
const DefaultDocumentsBatchSize = 50

// AutoRefreshMaxDocumentBatches bounds how many delta batches a per-command
// auto-refresh will fetch in one invocation (2 * 50 = 100 newest changed docs).
// Explicit `granola-pp-cli sync` passes 0 (unbounded) to drain historical deltas.
const AutoRefreshMaxDocumentBatches = 2

// HydrateDocumentsFromAPI populates cache.Documents from the internal
// API. It pages until the API signals end-of-stream - either via
// has_more=false in the response envelope, or by returning fewer than
// DefaultDocumentsPageSize rows. Returns the count of documents merged.
//
// Returns nil error on a fresh-install / no-documents case (the API may
// return an empty array). Returns the underlying error wrapped on
// network / auth / parse failures - callers MUST surface that error
// rather than silently leaving cache.Documents empty, because the
// existing meeting commands depend on it.
//
// Errors map onto well-known WorkOS / safestorage sentinels when
// applicable: ErrRefreshRefused fires if the access token expired and
// the source is the encrypted store (D6); callers should surface a
// "wake Granola desktop" hint rather than silently continuing.
func HydrateDocumentsFromAPI(cache *Cache, client *InternalClient) (int, error) {
	return HydrateDocumentsFromAPIContext(context.Background(), cache, client)
}

// HydrateDocumentsFromAPIContext is HydrateDocumentsFromAPI with context
// cancellation support.
func HydrateDocumentsFromAPIContext(ctx context.Context, cache *Cache, client *InternalClient) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if cache == nil {
		return 0, fmt.Errorf("nil cache")
	}
	if client == nil {
		var err error
		client, err = NewInternalClient()
		if err != nil {
			return 0, fmt.Errorf("hydrate documents: %w", err)
		}
	}
	if cache.Documents == nil {
		cache.Documents = map[string]Document{}
	}

	const maxPages = 200 // hard cap to avoid runaway loops if API misbehaves
	added := 0
	page := 0
	for ; page < maxPages; page++ {
		if err := ctx.Err(); err != nil {
			return added, fmt.Errorf("hydrate documents page %d: %w", page, err)
		}
		offset := page * DefaultDocumentsPageSize
		env, err := client.GetDocumentsPageContext(ctx, DefaultDocumentsPageSize, offset, false)
		if err != nil {
			return added, wrapHydrateDocumentError(fmt.Sprintf("hydrate documents page %d", page), err)
		}
		if len(env.Docs) == 0 {
			break
		}
		for _, d := range env.Docs {
			if d.ID == "" {
				continue
			}
			cache.Documents[d.ID] = d
			added++
		}
		// Pagination termination: short-page detection only.
		// Granola's /v2/get-documents response envelope declares a
		// has_more field in its OpenAPI shape but does not actually emit
		// it in practice (verified empirically against the live API;
		// only `docs` and `deleted` are present). Trusting env.HasMore
		// here would terminate after page 1 because the zero value is
		// false. Until Granola starts emitting has_more, the only
		// reliable end-of-stream signal is a short page.
		if len(env.Docs) < DefaultDocumentsPageSize {
			break
		}
	}
	// If we exited via the for-condition rather than a break, the API
	// kept signaling more documents past maxPages. Surface this so the
	// caller sees the truncation rather than silently under-reporting.
	if page == maxPages {
		return added, fmt.Errorf("hydrate documents: hit page cap (%d pages * %d per page = %d documents); some documents may be missing - re-run sync or raise maxPages", maxPages, DefaultDocumentsPageSize, added)
	}
	return added, nil
}

// HydrateDocumentsIncrementalContext performs a fast delta hydration using
// POST /v1/get-document-set + POST /v1/get-documents-batch.
//
// maxBatches bounds how many batch calls run in this pass (0 = unbounded).
// Returned watermarks map each attempted document ID to its /v1/get-document-set
// updated_at value so SyncFromCacheWithOptions can commit them atomically in
// document_set_watermarks. Storing the set watermark verbatim is essential:
// /v1/get-document-set's updated_at includes panel/share activity and is often
// newer than doc.updated_at, so comparing against meetings.updated_at alone
// would re-fetch unchanged documents forever.
//
// If /v1/get-document-set is unavailable or returns an unrecognized shape, it
// falls back to HydrateDocumentsFromAPIContext. Auth and cancellation errors
// propagate directly without masking.
func HydrateDocumentsIncrementalContext(ctx context.Context, db *sql.DB, cache *Cache, client *InternalClient, maxBatches int) (int, map[string]string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if cache == nil {
		return 0, nil, fmt.Errorf("nil cache")
	}
	if client == nil {
		var err error
		client, err = NewInternalClient()
		if err != nil {
			return 0, nil, fmt.Errorf("hydrate documents: %w", err)
		}
	}
	if cache.Documents == nil {
		cache.Documents = map[string]Document{}
	}

	docSet, err := client.GetDocumentSetContext(ctx)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, ErrRefreshRefused) || isInternalAuthError(err) {
			return 0, nil, wrapHydrateDocumentError("hydrate documents", err)
		}
		// Fallback for older servers or test stubs that only implement /v2/get-documents.
		n, ferr := HydrateDocumentsFromAPIContext(ctx, cache, client)
		return n, nil, ferr
	}

	localUpdated := loadLocalMeetingUpdatedAt(ctx, db)
	watermarks := loadDocumentSetWatermarks(ctx, db)
	// Existing stores have attendee and transcript rows but no creator.
	// Rehydrate just the active window through the ordinary bounded delta.
	for _, id := range pendingRecordings(ctx, db) {
		delete(watermarks, id)
		delete(localUpdated, id)
	}

	type deltaDoc struct {
		id        string
		updatedAt string
	}
	var delta []deltaDoc
	for id, entry := range docSet {
		if id == "" {
			continue
		}
		if wm, hasWM := watermarks[id]; hasWM {
			if entry.UpdatedAt == "" || entry.UpdatedAt <= wm {
				continue
			}
			delta = append(delta, deltaDoc{id: id, updatedAt: entry.UpdatedAt})
			continue
		}
		existing, ok := localUpdated[id]
		if !ok || (entry.UpdatedAt != "" && entry.UpdatedAt > existing) {
			delta = append(delta, deltaDoc{id: id, updatedAt: entry.UpdatedAt})
		}
	}
	if len(delta) == 0 {
		return 0, nil, nil
	}

	// Fetch newest updates first so even a bounded auto-refresh captures
	// recent meetings before historical backfill.
	sort.Slice(delta, func(i, j int) bool {
		if delta[i].updatedAt != delta[j].updatedAt {
			return delta[i].updatedAt > delta[j].updatedAt
		}
		return delta[i].id < delta[j].id
	})

	stagedWatermarks := map[string]string{}
	added := 0
	batchesRun := 0
	for start := 0; start < len(delta); start += DefaultDocumentsBatchSize {
		if maxBatches > 0 && batchesRun >= maxBatches {
			break
		}
		if err := ctx.Err(); err != nil {
			return added, stagedWatermarks, fmt.Errorf("hydrate documents batch at %d/%d: %w", start, len(delta), err)
		}
		end := start + DefaultDocumentsBatchSize
		if end > len(delta) {
			end = len(delta)
		}
		ids := make([]string, 0, end-start)
		chunkUpdatedAt := make(map[string]string, end-start)
		for _, item := range delta[start:end] {
			ids = append(ids, item.id)
			chunkUpdatedAt[item.id] = item.updatedAt
		}
		docs, err := client.GetDocumentsBatchContext(ctx, ids)
		if err != nil {
			return added, stagedWatermarks, wrapHydrateDocumentError(fmt.Sprintf("hydrate documents batch %d", batchesRun), err)
		}
		batchesRun++
		// Advance watermarks ONLY for documents actually returned by the batch
		// response; if an ID was omitted (e.g. transient access drift), leave
		// its watermark unadvanced so later syncs can retry it.
		for _, d := range docs {
			if d.ID == "" {
				continue
			}
			cache.Documents[d.ID] = d
			if setUpdated, ok := chunkUpdatedAt[d.ID]; ok {
				stagedWatermarks[d.ID] = setUpdated
			} else if entry, ok := docSet[d.ID]; ok {
				stagedWatermarks[d.ID] = entry.UpdatedAt
			}
			added++
		}
	}
	return added, stagedWatermarks, nil
}

func pendingRecordings(ctx context.Context, db *sql.DB) []string {
	if db == nil {
		return nil
	}
	rows, err := db.QueryContext(ctx, `SELECT id FROM meetings WHERE recording_json IS NULL
        AND COALESCE(deleted_at,'')='' AND datetime(COALESCE(NULLIF(started_at,''),created_at)) >= datetime('now','-7 days')`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func loadDocumentSetWatermarks(ctx context.Context, db *sql.DB) map[string]string {
	out := map[string]string{}
	if db == nil {
		return out
	}
	rows, err := db.QueryContext(ctx, `SELECT document_id, COALESCE(set_updated_at, '') FROM document_set_watermarks`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, updated string
		if err := rows.Scan(&id, &updated); err == nil && id != "" {
			out[id] = updated
		}
	}
	return out
}

func loadLocalMeetingUpdatedAt(ctx context.Context, db *sql.DB) map[string]string {
	out := map[string]string{}
	if db == nil {
		return out
	}
	// A row only the public API wrote says nothing about what this path has.
	rows, err := db.QueryContext(ctx, `SELECT id, COALESCE(updated_at, '') FROM meetings WHERE row_source <> 'api' OR document_synced`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, updated string
		if err := rows.Scan(&id, &updated); err == nil && id != "" {
			out[id] = updated
		}
	}
	return out
}

func isInternalAuthError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "status 401") ||
		strings.Contains(msg, "status 403") ||
		strings.Contains(msg, "401 and no refresh token") ||
		strings.Contains(msg, "refresh failed") ||
		strings.Contains(msg, "no granola token") ||
		strings.Contains(msg, "interrupted token rotation")
}

func wrapHydrateDocumentError(prefix string, err error) error {
	if errors.Is(err, ErrRefreshRefused) {
		// PATCH(cli-owned-workos-session): the old remedy here told the
		// user to open Granola desktop so it would refresh the token
		// the CLI was reading. That stopped working when Granola went
		// encrypted-only: the desktop now refreshes a file the CLI
		// cannot read, so waking it changes nothing the CLI can see.
		return fmt.Errorf("hydrate documents: the token this CLI can reach is expired, and refreshing it would sign Granola desktop out. Run `granola-pp-cli auth login` to give the CLI its own session: %w", err)
	}
	return fmt.Errorf("%s: %w", prefix, err)
}
