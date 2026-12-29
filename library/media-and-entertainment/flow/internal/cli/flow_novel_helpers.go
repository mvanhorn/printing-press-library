// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/platform"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"
)

// Shared plumbing for the hand-written credit and batch commands.

const (
	// catalogSnapshotType caches the last live HTrJv catalog so local-only
	// commands (reconcile, spend) can price records offline.
	catalogSnapshotType = "model_catalog"
	catalogSnapshotID   = "latest"

	// handoffEventType is written by `queue handoff`: one row per handed-off
	// item, data {"item_id","project_id","kind","model","count","at"}.
	handoffEventType = "handoff_events"
)

// rpcPath is the generated client's path for one rpc id.
func rpcPath(rpcid string) string { return flowrpc.BatchPath + "?rpcids=" + rpcid }

// flowRPC calls one read-only rpc through the generated client and decodes
// the normalized JSON reply into out. Every hand-written live read goes
// through it.
func flowRPC(ctx context.Context, c interface {
	PostQueryWithParams(context.Context, string, map[string]string, any) (json.RawMessage, int, error)
}, rpcid string, params map[string]string, out any) error {
	data, _, err := c.PostQueryWithParams(ctx, rpcPath(rpcid), params, map[string]any{})
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decoding %s reply: %w", rpcid, err)
	}
	return nil
}

// catalogSnapshot is the cached HTrJv catalog.
type catalogSnapshot struct {
	CapturedAt string          `json:"captured_at"`
	Models     []flowrpc.Model `json:"models"`
}

// saveCatalogSnapshot caches a live catalog. Failures are ignored: the
// cache only helps later offline pricing.
func saveCatalogSnapshot(models []flowrpc.Model) {
	if cliutil.IsVerifyEnv() || localDataDisabled() || len(models) == 0 {
		return
	}
	b, err := json.Marshal(catalogSnapshot{CapturedAt: time.Now().UTC().Format(time.RFC3339), Models: models})
	if err != nil {
		return
	}
	flowStoreWarn(withFlowStore(func(s *store.Store) error {
		return kvPut(s, catalogSnapshotType, catalogSnapshotID, b)
	}))
}

// loadCatalogSnapshot reads the cached catalog; ok is false when none exists.
func loadCatalogSnapshot(s *store.Store) (catalogSnapshot, bool) {
	var snap catalogSnapshot
	if s == nil {
		return snap, false
	}
	raw, err := kvGet(s, catalogSnapshotType, catalogSnapshotID)
	if err != nil || len(raw) == 0 {
		return snap, false
	}
	if json.Unmarshal(raw, &snap) != nil || len(snap.Models) == 0 {
		return snap, false
	}
	return snap, true
}

// localStore opens the local mirror read-only. exists is false (and s nil)
// when no mirror file exists yet; that is an empty state, not an error.
func localStore(ctx context.Context) (s *store.Store, path string, exists bool, err error) {
	path = defaultDBPath("flow-pp-cli")
	if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
		return nil, path, false, nil
	}
	s, err = store.OpenReadOnlyContext(ctx, path)
	if err != nil {
		return nil, path, true, fmt.Errorf("opening local store %s: %w", path, err)
	}
	return s, path, true, nil
}

// missingTable reports SQLite's "no such table" so a store created before a
// table existed reads as empty.
func missingTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no such table")
}

// mediaFilter narrows loadLocalMedia.
type mediaFilter struct {
	ProjectID string
	Since     time.Time // zero = no lower bound on created_at
	Statuses  []string  // empty = any
}

// loadLocalMedia reads media rows from the typed media table.
func loadLocalMedia(s *store.Store, f mediaFilter) ([]flowrpc.Media, error) {
	out := make([]flowrpc.Media, 0)
	if s == nil {
		return out, nil
	}
	q := `SELECT data FROM media WHERE 1=1`
	var args []any
	if f.ProjectID != "" {
		q += ` AND project_id = ?`
		args = append(args, f.ProjectID)
	}
	if !f.Since.IsZero() {
		q += ` AND created_at >= ?`
		args = append(args, f.Since.UTC().Format(time.RFC3339))
	}
	if len(f.Statuses) > 0 {
		q += ` AND status IN (` + strings.TrimSuffix(strings.Repeat("?,", len(f.Statuses)), ",") + `)`
		for _, st := range f.Statuses {
			args = append(args, st)
		}
	}
	q += ` ORDER BY created_at ASC`
	rows, err := s.Query(q, args...)
	if err != nil {
		if missingTable(err) {
			return out, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var m flowrpc.Media
		if json.Unmarshal([]byte(data), &m) == nil && m.ID != "" {
			out = append(out, m)
		}
	}
	return out, rows.Err()
}

// projectTitles maps project id -> title from the local projects table.
func projectTitles(s *store.Store) map[string]string {
	out := map[string]string{}
	if s == nil {
		return out
	}
	rows, err := s.Query(`SELECT data FROM projects`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var data string
		if rows.Scan(&data) != nil {
			continue
		}
		var p flowrpc.Project
		if json.Unmarshal([]byte(data), &p) == nil && p.ID != "" {
			out[p.ID] = p.Title
		}
	}
	return out
}

// handoffEvent is one `queue handoff` record.
type handoffEvent struct {
	ItemID    string    `json:"item_id"`
	ProjectID string    `json:"project_id"`
	Kind      string    `json:"kind"`
	Model     string    `json:"model"`
	Count     int       `json:"count"`
	At        string    `json:"at"`
	Time      time.Time `json:"-"`
}

// loadHandoffEvents returns recorded handoffs at or after since, oldest first.
func loadHandoffEvents(s *store.Store, since time.Time) ([]handoffEvent, error) {
	out := make([]handoffEvent, 0)
	if s == nil {
		return out, nil
	}
	err := kvScan(s, handoffEventType, func(id string, data json.RawMessage) bool {
		var e handoffEvent
		if json.Unmarshal(data, &e) != nil {
			return true
		}
		ts := e.At
		if ts == "" {
			ts, _, _ = strings.Cut(id, "|")
		}
		t, ok := parseFlowTime(ts)
		if !ok || t.Before(since) {
			return true
		}
		e.Time = t
		if e.Count <= 0 {
			e.Count = 1
		}
		out = append(out, e)
		return true
	})
	if missingTable(err) {
		err = nil
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out, err
}

// parseFlowTime parses the RFC3339 forms the store and queue files use.
func parseFlowTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// parseWindowStart turns --since (7d, 24h, 2w, 90m, or a date / RFC3339
// time) into the start of the window. Empty means no lower bound.
func parseWindowStart(since string, now time.Time) (time.Time, error) {
	since = strings.TrimSpace(since)
	if since == "" {
		return time.Time{}, nil
	}
	if t, ok := parseFlowTime(since); ok {
		return t, nil
	}
	d, err := cliutil.ParseDurationLoose(since)
	if err != nil || d <= 0 {
		return time.Time{}, fmt.Errorf("--since %q: use a window like 7d, 24h, 2w or a date like 2026-12-01", since)
	}
	return now.Add(-d), nil
}

// normalizePrompt folds a prompt for equality matching.
func normalizePrompt(p string) string {
	return strings.Join(strings.Fields(strings.ToLower(p)), " ")
}

// mediaPrompt is the text Flow kept for a record: the prompt, else the caption.
func mediaPrompt(m flowrpc.Media) string {
	if m.Prompt != "" {
		return m.Prompt
	}
	return m.Caption
}

// inFlight reports a status that is still being generated.
func inFlight(status string) bool { return status == "submitted" || status == "running" }

// statusClass buckets a media status: done, in_flight, failed (missing or
// any unmeasured status_N), or unknown when Flow gave none.
func statusClass(status string) string {
	switch {
	case status == "done":
		return "done"
	case inFlight(status):
		return "in_flight"
	case status == "":
		return "unknown"
	}
	return "failed"
}

// shortText trims a prompt for tables.
func shortText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// humanDuration renders a duration as 3d4h, 2h5m, 4m10s.
func humanDuration(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	d = d.Round(time.Second)
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%dd%dh", int(d.Hours())/24, int(d.Hours())%24)
	case d >= time.Hour:
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	case d >= time.Minute:
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%ds", int(d.Seconds()))
}

// noLocalMirrorHint prints the stderr hint for an empty local store.
func noLocalMirrorHint(w interface{ Write([]byte) (int, error) }, path, what string) {
	fmt.Fprintf(w, "no local history at %s\n%s\n", path, what)
}

// parseLooseDuration accepts Go durations plus d/w suffixes (7d, 2w).
func parseLooseDuration(s string) (time.Duration, error) { return cliutil.ParseDurationLoose(s) }

// jsonFingerprint is a value's JSON encoding, for change detection.
func jsonFingerprint(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// firstNonEmpty returns the first non-empty string.
func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

// mediaKey is the id a generation is tracked by: its workflow id, else its id.
func mediaKey(m flowrpc.Media) string { return firstNonEmpty(m.WorkflowID, m.ID) }

// isArchived reports media the Zzl0ze listing marked as trashed.
func isArchived(m flowrpc.Media) bool { return m.Archived != nil && *m.Archived }

// isRateLimited reports Flow throttling by the client's typed errors: the
// exhausted-retry RateLimitedError, the shared RateLimitError, or an API
// error with HTTP 429.
func isRateLimited(err error) bool {
	if err == nil {
		return false
	}
	var rl *platform.RateLimitedError
	if errors.As(err, &rl) {
		return true
	}
	var crl *cliutil.RateLimitError
	if errors.As(err, &crl) {
		return true
	}
	var ae *client.APIError
	return errors.As(err, &ae) && ae.StatusCode == http.StatusTooManyRequests
}

// sanitizeTerm strips C0 and C1 control characters (keeping tab and
// newline) from server- or file-supplied text before it is printed for a
// person, so an escape sequence in a prompt or caption cannot drive the
// terminal. JSON output stays raw.
func sanitizeTerm(s string) string {
	clean := true
	for _, r := range s {
		if isTermControl(r) {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if !isTermControl(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isTermControl(r rune) bool {
	if r == '\t' || r == '\n' {
		return false
	}
	// utf8.RuneError also covers a raw C1 byte (0x80-0x9f) that is not
	// valid UTF-8, which 8-bit terminals read as a control.
	return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == utf8.RuneError
}

// novelQueuePath picks the queue file from the positional, --file, or the
// default name.
func novelQueuePath(args []string, flagFile string) (string, error) {
	switch {
	case len(args) > 1:
		return "", fmt.Errorf("expected one queue file, got %d arguments", len(args))
	case len(args) == 1 && flagFile != "" && args[0] != flagFile:
		return "", fmt.Errorf("give the queue file once: positional %q and --file %q differ", args[0], flagFile)
	case len(args) == 1:
		return args[0], nil
	case flagFile != "":
		return flagFile, nil
	}
	return DefaultQueueFile, nil
}
