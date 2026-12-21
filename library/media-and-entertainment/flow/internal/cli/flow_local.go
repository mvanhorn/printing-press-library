// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"
)

// Local history the novel commands read.
//
//   - credit_snapshots (generic resources table): one row per live nzlxg read,
//     id = RFC3339Nano capture time, data = {"balance","refresh_at","captured_at"}.
//     The charge audit diffs consecutive snapshots around a generation.
//   - media (typed table): every live Zzl0ze listing and as29s status read is
//     upserted, so status moves (submitted, running, done) land in the store
//     without an explicit sync.
//   - media_status_history (generic): id = <workflow or item id>|<status>,
//     data = {"id","status","status_code","seen_at"}; first time each status
//     was seen, for watch/reconcile timing.
//   - projects (typed table): every live UpteDb page.
const (
	creditSnapshotType = "credit_snapshots"
	mediaHistoryType   = "media_status_history"
)

// CreditSnapshot is one recorded balance read.
type CreditSnapshot struct {
	Balance    int    `json:"balance"`
	RefreshAt  string `json:"refresh_at,omitempty"`
	CapturedAt string `json:"captured_at"`
}

// mediaListingType records when each project's media listing (Zzl0ze)
// last succeeded: id = project id, data = {"project_id","listed_at"}.
// reconcile only trusts a "yes, charged" verdict when every stored project
// was listed after the balance snapshot that follows the generation.
const mediaListingType = "media_listing_at"

// The recorder's store: one writable handle per process, opened lazily on
// the first recorded reply and reused. setFlowRecorderDBPath points it at
// the database a command was told to use (--db); otherwise it is the
// default store.
var flowRecorder struct {
	mu       sync.Mutex
	override string
	path     string
	store    *store.Store
	warned   bool
	warnOut  io.Writer
}

// setFlowRecorderDBPath makes the recorder (and the other hand-written
// local writes) use path; "" means the default store.
func setFlowRecorderDBPath(path string) {
	flowRecorder.mu.Lock()
	flowRecorder.override = path
	flowRecorder.mu.Unlock()
}

// flowRecorderPath is the database the recorder writes to.
func flowRecorderPath() string {
	flowRecorder.mu.Lock()
	p := flowRecorder.override
	flowRecorder.mu.Unlock()
	if p != "" {
		return p
	}
	return defaultDBPath("flow-pp-cli")
}

// withFlowStore runs fn with the process's writable store, opening (or
// re-opening, when the path changed) it first. Errors are returned to the
// caller; recorder callers report them through flowStoreWarn.
//
// With FLOW_NO_LOCAL_DATA=1 it opens nothing and returns
// errLocalDataDisabled: like the generated commands under that switch, the
// hand-written history writes (recorder, catalog cache, handoff events)
// save no API data locally.
func withFlowStore(fn func(*store.Store) error) error {
	if localDataDisabled() {
		return errLocalDataDisabled
	}
	path := flowRecorderPath()
	flowRecorder.mu.Lock()
	defer flowRecorder.mu.Unlock()
	if flowRecorder.store != nil && flowRecorder.path != path {
		_ = flowRecorder.store.Close()
		flowRecorder.store = nil
	}
	if flowRecorder.store == nil {
		s, err := store.Open(path)
		if err != nil {
			return fmt.Errorf("opening local store %s: %w", path, err)
		}
		// A failed cleanup is a warning: the store still opens, and the
		// cleanup runs again on the next open (its marker is not written).
		if err := cleanStoredMediaURLsFn(s); err != nil {
			flowStoreWarnLocked(&mediaURLCleanupError{err: err})
		}
		// Bookkeeping rows an older version wrote to resources move to
		// flow_internal (out of search); readers still see them if this
		// fails, so it is only a warning.
		if err := moveLegacyInternalRows(s); err != nil {
			flowStoreWarnLocked(fmt.Errorf("moving bookkeeping rows out of the search index: %w", err))
		}
		flowRecorder.store, flowRecorder.path = s, path
	}
	return fn(flowRecorder.store)
}

// errLocalDataDisabled is withFlowStore's answer under FLOW_NO_LOCAL_DATA=1.
var errLocalDataDisabled = errors.New(noLocalDataEnvVar + "=1: local data is off, nothing was saved")

// flowStoreWarn prints one stderr warning per process for a failed local
// write; the command itself still succeeds. A write skipped because local
// data is off is the operator's choice, not a failure: no warning.
func flowStoreWarn(err error) {
	if err == nil || errors.Is(err, errLocalDataDisabled) {
		return
	}
	flowRecorder.mu.Lock()
	defer flowRecorder.mu.Unlock()
	flowStoreWarnLocked(err)
}

// flowStoreWarnLocked is flowStoreWarn for a caller that holds
// flowRecorder.mu.
func flowStoreWarnLocked(err error) {
	if flowRecorder.warned {
		return
	}
	flowRecorder.warned = true
	w := flowRecorder.warnOut
	if w == nil {
		w = os.Stderr
	}
	var cleanupErr *mediaURLCleanupError
	if errors.As(err, &cleanupErr) {
		fmt.Fprintf(w, "warning: could not remove signed media URLs an older version stored in the local store (%v); this is retried on the next run\n", cleanupErr.err)
		return
	}
	fmt.Fprintf(w, "warning: could not record Flow history in the local store (%v); reconcile, pace and spend will not see this read\n", err)
}

// mediaURLCleanupError marks a failed one-time URL cleanup.
type mediaURLCleanupError struct{ err error }

func (e *mediaURLCleanupError) Error() string { return "removing stored media URLs: " + e.err.Error() }
func (e *mediaURLCleanupError) Unwrap() error { return e.err }

// resetFlowRecorderForTest closes the cached store and clears the warning
// latch and override.
func resetFlowRecorderForTest() {
	flowRecorder.mu.Lock()
	defer flowRecorder.mu.Unlock()
	if flowRecorder.store != nil {
		_ = flowRecorder.store.Close()
	}
	flowRecorder.store, flowRecorder.path, flowRecorder.override = nil, "", ""
	flowRecorder.warned, flowRecorder.warnOut = false, nil
}

// recordFlowResult is flowrpc.Transport.OnResult for the CLI and MCP clients.
// It never fails the command: a store it cannot open or write is reported
// once on stderr and skipped.
func recordFlowResult(rpcid, op string, in map[string]any, out []byte) {
	if cliutil.IsVerifyEnv() || localDataDisabled() {
		return
	}
	switch rpcid {
	case "nzlxg", "Zzl0ze", "as29s", "UpteDb":
	default:
		return
	}
	flowStoreWarn(withFlowStore(func(s *store.Store) error {
		return recordFlowResultTo(s, rpcid, in, out, time.Now().UTC())
	}))
}

func recordFlowResultTo(s *store.Store, rpcid string, in map[string]any, out []byte, now time.Time) error {
	switch rpcid {
	case "nzlxg":
		var c flowrpc.Credits
		if json.Unmarshal(out, &c) != nil {
			return nil
		}
		return saveCreditSnapshot(s, c, now)
	case "Zzl0ze":
		var items []flowrpc.Media
		if json.Unmarshal(out, &items) != nil {
			return nil
		}
		pid, _ := in["project_id"].(string)
		for _, m := range items {
			if m.ProjectID == "" {
				m.ProjectID = pid
			}
			if err := saveMedia(s, m, now); err != nil {
				return err
			}
		}
		return saveMediaListing(s, pid, now)
	case "as29s":
		var m flowrpc.Media
		if json.Unmarshal(out, &m) != nil || m.ID == "" {
			return nil
		}
		return saveMedia(s, m, now)
	case "UpteDb":
		var page flowrpc.ProjectPage
		if json.Unmarshal(out, &page) != nil {
			return nil
		}
		for _, p := range page.Projects {
			b, err := json.Marshal(p)
			if err != nil {
				continue
			}
			if err := s.UpsertProjects(b); err != nil {
				return err
			}
		}
	}
	return nil
}

// saveMediaListing records that projectID's media listing succeeded at at.
func saveMediaListing(s *store.Store, projectID string, at time.Time) error {
	if !flowrpc.IsUUID(projectID) {
		return nil
	}
	b, err := json.Marshal(map[string]string{"project_id": projectID, "listed_at": at.Format(time.RFC3339Nano)})
	if err != nil {
		return err
	}
	return kvPut(s, mediaListingType, projectID, b)
}

// loadMediaListings returns project id -> last successful listing time.
func loadMediaListings(s *store.Store) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	if s == nil {
		return out, nil
	}
	err := kvScan(s, mediaListingType, func(id string, data json.RawMessage) bool {
		var row struct {
			ProjectID string `json:"project_id"`
			ListedAt  string `json:"listed_at"`
		}
		if json.Unmarshal(data, &row) != nil {
			return true
		}
		if t, ok := parseFlowTime(row.ListedAt); ok {
			out[firstNonEmpty(row.ProjectID, id)] = t
		}
		return true
	})
	if missingTable(err) {
		err = nil
	}
	return out, err
}

func saveCreditSnapshot(s *store.Store, c flowrpc.Credits, at time.Time) error {
	snap := CreditSnapshot{Balance: c.Balance, RefreshAt: c.RefreshAt, CapturedAt: at.Format(time.RFC3339Nano)}
	b, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	return kvPut(s, creditSnapshotType, snap.CapturedAt, b)
}

// saveMedia upserts one media record. Signed media URLs are bearer links
// that expire: they are never stored. The incoming record carries none, and
// any an older build left on this row is removed (by primary key) before the
// upsert, because the store's merge keeps a field the incoming row leaves
// out; the upsert then rewrites the typed columns and the FTS row from the
// clean data.
func saveMedia(s *store.Store, m flowrpc.Media, at time.Time) error {
	m.VideoURL, m.ImageURL, m.PosterURL = "", "", ""
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if obj, err := store.DecodeJSONObject(b); err == nil {
		if id := store.ResolveStorageID("media", obj); id != "" {
			stripStoredMediaURLs(s, id)
		}
	}
	if err := s.UpsertMedia(b); err != nil {
		return err
	}
	if m.Status == "" {
		return nil
	}
	key := m.ID + "|" + m.Status
	if _, err := kvGet(s, mediaHistoryType, key); err == nil {
		return nil // first sighting already recorded
	}
	h, _ := json.Marshal(map[string]any{
		"id": m.ID, "workflow_id": m.WorkflowID, "status": m.Status,
		"status_code": m.StatusCode, "seen_at": at.Format(time.RFC3339Nano),
	})
	return kvPut(s, mediaHistoryType, key, h)
}

const (
	stripURLKeysSQL = `json_remove(data, '$.video_url', '$.image_url', '$.poster_url')`
	hasURLKeysSQL   = `(json_type(data, '$.video_url') IS NOT NULL OR json_type(data, '$.image_url') IS NOT NULL OR json_type(data, '$.poster_url') IS NOT NULL)`
	hasURLColsSQL   = `(video_url IS NOT NULL OR image_url IS NOT NULL OR poster_url IS NOT NULL)`
)

// stripStoredMediaURLs removes signed URL fields an older build stored on
// the media row with storage id id: one primary-key update per table.
func stripStoredMediaURLs(s *store.Store, id string) {
	_, _ = s.DB().Exec(`UPDATE resources SET data = `+stripURLKeysSQL+` WHERE resource_type = 'media' AND id = ? AND `+hasURLKeysSQL, id)
	_, _ = s.DB().Exec(`UPDATE media SET data = `+stripURLKeysSQL+`, video_url = NULL, image_url = NULL, poster_url = NULL WHERE id = ? AND (`+hasURLKeysSQL+` OR `+hasURLColsSQL+`)`, id)
}

// The one-time cleanup of signed URLs older builds stored; its marker row
// makes later opens a single primary-key read.
const (
	flowStoreMetaType     = "flow_store_meta"
	mediaURLCleanupMarker = "media_urls_removed_v1"
)

// cleanStoredMediaURLsFn is the cleanup the recorder runs on open (a
// variable so a test can make it fail).
var cleanStoredMediaURLsFn = cleanStoredMediaURLs

// urlInIndexRE matches a URL inside an FTS content string.
var urlInIndexRE = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>]*`)

// cleanStoredMediaURLs runs once per store (guarded by a marker row) when
// the recorder opens it. In one transaction, on one connection with
// PRAGMA secure_delete=ON (so the removed bytes are zeroed in the file,
// not left in free pages), it removes the URL keys from every media row's
// data, NULLs the typed URL columns, removes URLs from every media FTS
// row, and writes the marker last. Any error rolls all of it back.
func cleanStoredMediaURLs(s *store.Store) error {
	if _, err := kvGet(s, flowStoreMetaType, mediaURLCleanupMarker); err == nil {
		return nil
	}
	ctx := context.Background()
	conn, err := s.DB().Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var prevSecure int
	if err := conn.QueryRowContext(ctx, `PRAGMA secure_delete`).Scan(&prevSecure); err != nil {
		return fmt.Errorf("reading secure_delete: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA secure_delete = ON`); err != nil {
		return fmt.Errorf("setting secure_delete: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(ctx, fmt.Sprintf(`PRAGMA secure_delete = %d`, prevSecure)) }()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE media SET data = ` + stripURLKeysSQL + `, video_url = NULL, image_url = NULL, poster_url = NULL WHERE ` + hasURLKeysSQL + ` OR ` + hasURLColsSQL); err != nil && !missingTable(err) {
		return fmt.Errorf("media table: %w", err)
	}
	if _, err := tx.Exec(`UPDATE resources SET data = ` + stripURLKeysSQL + ` WHERE resource_type = 'media' AND ` + hasURLKeysSQL); err != nil {
		return fmt.Errorf("resources table: %w", err)
	}
	type ftsRow struct {
		rowid   int64
		content string
	}
	var fix []ftsRow
	rows, err := tx.Query(`SELECT rowid, content FROM resources_fts WHERE resource_type = 'media' AND content LIKE '%://%'`)
	switch {
	case missingTable(err):
	case err != nil:
		return fmt.Errorf("search index: %w", err)
	default:
		for rows.Next() {
			var r ftsRow
			if err := rows.Scan(&r.rowid, &r.content); err != nil {
				_ = rows.Close()
				return fmt.Errorf("search index: %w", err)
			}
			fix = append(fix, r)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("search index: %w", err)
		}
	}
	for _, r := range fix {
		clean := strings.Join(strings.Fields(urlInIndexRE.ReplaceAllString(r.content, "")), " ")
		if _, err := tx.Exec(`UPDATE resources_fts SET content = ? WHERE rowid = ?`, clean, r.rowid); err != nil {
			return fmt.Errorf("search index: %w", err)
		}
	}
	if err := kvPutTx(tx, flowStoreMetaType, mediaURLCleanupMarker, []byte(`{"done":true}`)); err != nil {
		return fmt.Errorf("marker: %w", err)
	}
	return tx.Commit()
}

// loadCreditSnapshots returns recorded balance reads, oldest first.
func loadCreditSnapshots(s *store.Store) ([]CreditSnapshot, error) {
	out := make([]CreditSnapshot, 0)
	err := kvScan(s, creditSnapshotType, func(_ string, data json.RawMessage) bool {
		var c CreditSnapshot
		if json.Unmarshal(data, &c) == nil {
			out = append(out, c)
		}
		return true
	})
	sortSnapshots(out)
	return out, err
}

func sortSnapshots(s []CreditSnapshot) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j].CapturedAt < s[j-1].CapturedAt; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
