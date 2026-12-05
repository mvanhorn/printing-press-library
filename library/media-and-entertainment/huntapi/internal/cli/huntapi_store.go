// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Local job, metadata and usage history for the HuntAPI novel commands.
// HuntAPI has no list-jobs endpoint, so these tables (created in
// internal/store/extras.go) are the only record of submitted jobs.

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/store"
)

const huntStoreName = "huntapi-pp-cli"

// huntJob is one row of hunt_jobs.
type huntJob struct {
	ID           string   `json:"id"`
	Endpoint     string   `json:"endpoint"`
	Query        string   `json:"query"`
	CanonicalURL string   `json:"canonical_url"`
	ArgsJSON     string   `json:"-"`
	Status       string   `json:"status"`
	Progress     int      `json:"progress"`
	Success      *bool    `json:"success"`
	ResponseURL  string   `json:"response_url,omitempty"`
	Title        string   `json:"title,omitempty"`
	Channel      string   `json:"channel,omitempty"`
	Duration     float64  `json:"duration,omitempty"`
	Extractor    string   `json:"extractor,omitempty"`
	Error        string   `json:"error,omitempty"`
	LocalPath    string   `json:"local_path,omitempty"`
	SHA256       string   `json:"sha256,omitempty"`
	Bytes        int64    `json:"bytes,omitempty"`
	CreatedAt    string   `json:"created_at,omitempty"`
	CompletedAt  string   `json:"completed_at,omitempty"`
	SubmittedAt  string   `json:"submitted_at,omitempty"`
	UpdatedAt    string   `json:"updated_at,omitempty"`
	Args         jsonArgs `json:"args,omitempty"`
}

// jsonArgs keeps the submitted download arguments readable in JSON output.
type jsonArgs map[string]any

// huntMetadata is one row of hunt_metadata.
type huntMetadata struct {
	CanonicalURL  string  `json:"canonical_url"`
	Query         string  `json:"query"`
	Available     bool    `json:"available"`
	Error         string  `json:"error,omitempty"`
	Title         string  `json:"title,omitempty"`
	Channel       string  `json:"channel,omitempty"`
	Duration      float64 `json:"duration,omitempty"`
	Filesize      int64   `json:"filesize,omitempty"`
	FilesizeHuman string  `json:"filesize_human,omitempty"`
	Extractor     string  `json:"extractor,omitempty"`
	UploadDate    string  `json:"upload_date,omitempty"`
	RawJSON       string  `json:"-"`
	FetchedAt     string  `json:"fetched_at,omitempty"`
}

// huntUsageSnapshot is one row of hunt_usage_snapshots.
type huntUsageSnapshot struct {
	TakenAt     string `json:"taken_at"`
	Remaining   int64  `json:"remaining"`
	TotalUsed   int64  `json:"total_used"`
	RenewalDate string `json:"renewal_date,omitempty"`
}

// snapshotTimeLayout is fixed width, so text order is time order.
const snapshotTimeLayout = "2006-01-02T15:04:05.000000000Z"

func huntDBPath() string { return defaultDBPath(huntStoreName) }

// openHuntStore opens (and migrates) the local store for writing.
func openHuntStore(ctx context.Context) (*store.Store, error) {
	return store.OpenWithContext(ctx, huntDBPath())
}

// openHuntStoreIfPresent returns nil, nil when no local database exists yet,
// so read-only commands can report an empty history without creating files.
func openHuntStoreIfPresent(ctx context.Context) (*store.Store, error) {
	if _, err := os.Stat(huntDBPath()); os.IsNotExist(err) {
		return nil, nil
	}
	return store.OpenWithContext(ctx, huntDBPath())
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

const huntJobColumns = `id, endpoint, query, canonical_url, args_json, status, progress, success,
	response_url, title, channel, duration, extractor, error, local_path, sha256, bytes,
	created_at, completed_at, submitted_at, updated_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanHuntJob(r rowScanner) (huntJob, error) {
	var j huntJob
	var success sql.NullInt64
	err := r.Scan(&j.ID, &j.Endpoint, &j.Query, &j.CanonicalURL, &j.ArgsJSON, &j.Status, &j.Progress, &success,
		&j.ResponseURL, &j.Title, &j.Channel, &j.Duration, &j.Extractor, &j.Error, &j.LocalPath, &j.SHA256, &j.Bytes,
		&j.CreatedAt, &j.CompletedAt, &j.SubmittedAt, &j.UpdatedAt)
	if err != nil {
		return j, err
	}
	if success.Valid {
		b := success.Int64 == 1
		j.Success = &b
	}
	j.Args = decodeArgs(j.ArgsJSON)
	return j, nil
}

// upsertHuntJob merges j into hunt_jobs. Empty fields in j never erase
// values already stored, so a poll result does not wipe the submitted args
// and a submit does not wipe a saved file path.
func upsertHuntJob(ctx context.Context, db *store.Store, j huntJob) error {
	if db == nil || strings.TrimSpace(j.ID) == "" {
		return nil
	}
	var success any
	if j.Success != nil {
		if *j.Success {
			success = 1
		} else {
			success = 0
		}
	}
	j.UpdatedAt = nowUTC()
	_, err := db.DB().ExecContext(ctx, `INSERT INTO hunt_jobs (`+huntJobColumns+`)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			endpoint = CASE WHEN hunt_jobs.endpoint <> '' THEN hunt_jobs.endpoint ELSE excluded.endpoint END,
			query = CASE WHEN excluded.query <> '' THEN excluded.query ELSE hunt_jobs.query END,
			canonical_url = CASE WHEN excluded.canonical_url <> '' THEN excluded.canonical_url ELSE hunt_jobs.canonical_url END,
			args_json = CASE WHEN hunt_jobs.args_json <> '' THEN hunt_jobs.args_json ELSE excluded.args_json END,
			status = CASE WHEN excluded.status <> '' THEN excluded.status ELSE hunt_jobs.status END,
			progress = CASE WHEN excluded.status <> '' THEN excluded.progress ELSE hunt_jobs.progress END,
			success = COALESCE(excluded.success, hunt_jobs.success),
			response_url = CASE WHEN excluded.response_url <> '' THEN excluded.response_url ELSE hunt_jobs.response_url END,
			title = CASE WHEN excluded.title <> '' THEN excluded.title ELSE hunt_jobs.title END,
			channel = CASE WHEN excluded.channel <> '' THEN excluded.channel ELSE hunt_jobs.channel END,
			duration = CASE WHEN excluded.duration > 0 THEN excluded.duration ELSE hunt_jobs.duration END,
			extractor = CASE WHEN excluded.extractor <> '' THEN excluded.extractor ELSE hunt_jobs.extractor END,
			error = CASE WHEN excluded.status <> '' THEN excluded.error ELSE hunt_jobs.error END,
			local_path = CASE WHEN excluded.local_path <> '' THEN excluded.local_path ELSE hunt_jobs.local_path END,
			sha256 = CASE WHEN excluded.sha256 <> '' THEN excluded.sha256 ELSE hunt_jobs.sha256 END,
			bytes = CASE WHEN excluded.bytes > 0 THEN excluded.bytes ELSE hunt_jobs.bytes END,
			created_at = CASE WHEN excluded.created_at <> '' THEN excluded.created_at ELSE hunt_jobs.created_at END,
			completed_at = CASE WHEN excluded.completed_at <> '' THEN excluded.completed_at ELSE hunt_jobs.completed_at END,
			submitted_at = CASE WHEN hunt_jobs.submitted_at <> '' THEN hunt_jobs.submitted_at ELSE excluded.submitted_at END,
			updated_at = excluded.updated_at`,
		j.ID, j.Endpoint, j.Query, j.CanonicalURL, j.ArgsJSON, j.Status, j.Progress, success,
		j.ResponseURL, j.Title, j.Channel, j.Duration, j.Extractor, j.Error, j.LocalPath, j.SHA256, j.Bytes,
		j.CreatedAt, j.CompletedAt, j.SubmittedAt, j.UpdatedAt)
	if err != nil {
		return fmt.Errorf("recording job %s locally: %w", j.ID, err)
	}
	return nil
}

func getHuntJob(ctx context.Context, db *store.Store, id string) (huntJob, bool, error) {
	if db == nil {
		return huntJob{}, false, nil
	}
	row := db.DB().QueryRowContext(ctx, `SELECT `+huntJobColumns+` FROM hunt_jobs WHERE id = ?`, id)
	j, err := scanHuntJob(row)
	if err == sql.ErrNoRows {
		return huntJob{}, false, nil
	}
	if err != nil {
		return huntJob{}, false, err
	}
	return j, true, nil
}

// findReusableJob returns the newest job for canonicalURL on endpoint that
// either completed with a file or is still in flight. When optsKey is set,
// only jobs submitted with the same download options match (see
// downloadOptions.key), so a 30-second clip is never reused for a full file.
func findReusableJob(ctx context.Context, db *store.Store, canonicalURL, endpoint, optsKey string) (huntJob, bool, error) {
	if db == nil || canonicalURL == "" {
		return huntJob{}, false, nil
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT `+huntJobColumns+` FROM hunt_jobs
		WHERE canonical_url = ? AND endpoint = ?
		  AND ((status = 'CompletedJob' AND COALESCE(success, 1) = 1 AND response_url <> '')
		       OR status IN ('Queued','Running',''))
		ORDER BY CASE WHEN status = 'CompletedJob' THEN 0 ELSE 1 END, submitted_at DESC`, canonicalURL, endpoint)
	if err != nil {
		return huntJob{}, false, err
	}
	defer rows.Close()
	for rows.Next() {
		j, err := scanHuntJob(rows)
		if err != nil {
			return huntJob{}, false, err
		}
		if optsKey == "" || downloadOptionsFromArgs(j).key() == optsKey {
			return j, true, nil
		}
	}
	return huntJob{}, false, rows.Err()
}

// markJobGone records that HuntAPI no longer knows a job, so it stops being
// reused or re-polled.
func markJobGone(ctx context.Context, db *store.Store, id string) error {
	return upsertHuntJob(ctx, db, huntJob{ID: id, Status: "NotFound", Error: "job is no longer known to HuntAPI"})
}

// huntJobFilter selects rows for history, reconcile and manifest.
type huntJobFilter struct {
	Statuses     []string
	NotStatuses  []string
	Since        time.Time
	URLContains  string
	CanonicalURL string
	Endpoint     string
	// Unsaved keeps only jobs that have a hosted file but no local copy yet.
	Unsaved bool
	Limit   int
}

func listHuntJobs(ctx context.Context, db *store.Store, f huntJobFilter) ([]huntJob, error) {
	out := make([]huntJob, 0)
	if db == nil {
		return out, nil
	}
	var where []string
	var args []any
	if len(f.Statuses) > 0 {
		where = append(where, "status IN ("+placeholders(len(f.Statuses))+")")
		for _, s := range f.Statuses {
			args = append(args, s)
		}
	}
	if len(f.NotStatuses) > 0 {
		where = append(where, "status NOT IN ("+placeholders(len(f.NotStatuses))+")")
		for _, s := range f.NotStatuses {
			args = append(args, s)
		}
	}
	if !f.Since.IsZero() {
		where = append(where, "COALESCE(NULLIF(submitted_at,''), NULLIF(created_at,''), updated_at) >= ?")
		args = append(args, f.Since.UTC().Format(time.RFC3339))
	}
	if f.URLContains != "" {
		where = append(where, "(query LIKE ? OR canonical_url LIKE ?)")
		like := "%" + f.URLContains + "%"
		args = append(args, like, like)
	}
	if f.CanonicalURL != "" {
		where = append(where, "canonical_url = ?")
		args = append(args, f.CanonicalURL)
	}
	if f.Endpoint != "" {
		where = append(where, "endpoint = ?")
		args = append(args, f.Endpoint)
	}
	if f.Unsaved {
		where = append(where, "COALESCE(local_path, '') = '' AND COALESCE(response_url, '') <> ''")
	}
	q := `SELECT ` + huntJobColumns + ` FROM hunt_jobs`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY COALESCE(NULLIF(submitted_at,''), NULLIF(created_at,''), updated_at) DESC"
	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", f.Limit)
	}
	rows, err := db.DB().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("reading local job history: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		j, err := scanHuntJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func upsertHuntMetadata(ctx context.Context, db *store.Store, m huntMetadata) error {
	if db == nil || m.CanonicalURL == "" {
		return nil
	}
	if m.FetchedAt == "" {
		m.FetchedAt = nowUTC()
	}
	avail := 0
	if m.Available {
		avail = 1
	}
	_, err := db.DB().ExecContext(ctx, `INSERT INTO hunt_metadata
		(canonical_url, query, available, error, title, channel, duration, filesize, filesize_human, extractor, upload_date, raw_json, fetched_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(canonical_url) DO UPDATE SET query=excluded.query, available=excluded.available, error=excluded.error,
			title=excluded.title, channel=excluded.channel, duration=excluded.duration, filesize=excluded.filesize,
			filesize_human=excluded.filesize_human, extractor=excluded.extractor, upload_date=excluded.upload_date,
			raw_json=excluded.raw_json, fetched_at=excluded.fetched_at`,
		m.CanonicalURL, m.Query, avail, m.Error, m.Title, m.Channel, m.Duration, m.Filesize, m.FilesizeHuman,
		m.Extractor, m.UploadDate, m.RawJSON, m.FetchedAt)
	if err != nil {
		return fmt.Errorf("caching metadata for %s: %w", m.Query, err)
	}
	return nil
}

func getHuntMetadata(ctx context.Context, db *store.Store, canonicalURL string) (huntMetadata, bool, error) {
	if db == nil {
		return huntMetadata{}, false, nil
	}
	var m huntMetadata
	var avail int
	err := db.DB().QueryRowContext(ctx, `SELECT canonical_url, query, available, error, title, channel, duration, filesize,
		filesize_human, extractor, upload_date, raw_json, fetched_at FROM hunt_metadata WHERE canonical_url = ?`, canonicalURL).
		Scan(&m.CanonicalURL, &m.Query, &avail, &m.Error, &m.Title, &m.Channel, &m.Duration, &m.Filesize,
			&m.FilesizeHuman, &m.Extractor, &m.UploadDate, &m.RawJSON, &m.FetchedAt)
	if err == sql.ErrNoRows {
		return huntMetadata{}, false, nil
	}
	if err != nil {
		return huntMetadata{}, false, err
	}
	m.Available = avail == 1
	return m, true, nil
}

func insertUsageSnapshot(ctx context.Context, db *store.Store, s huntUsageSnapshot, raw string) error {
	if db == nil {
		return nil
	}
	if s.TakenAt == "" {
		s.TakenAt = time.Now().UTC().Format(snapshotTimeLayout)
	}
	_, err := db.DB().ExecContext(ctx, `INSERT OR REPLACE INTO hunt_usage_snapshots (taken_at, remaining, total_used, renewal_date, raw_json)
		VALUES (?,?,?,?,?)`, s.TakenAt, s.Remaining, s.TotalUsed, s.RenewalDate, raw)
	if err != nil {
		return fmt.Errorf("recording usage snapshot: %w", err)
	}
	return nil
}

func listUsageSnapshots(ctx context.Context, db *store.Store, since time.Time) ([]huntUsageSnapshot, error) {
	out := make([]huntUsageSnapshot, 0)
	if db == nil {
		return out, nil
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT taken_at, remaining, total_used, renewal_date FROM hunt_usage_snapshots
		WHERE taken_at >= ? ORDER BY taken_at ASC`, since.UTC().Format(snapshotTimeLayout))
	if err != nil {
		return nil, fmt.Errorf("reading usage snapshots: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s huntUsageSnapshot
		if err := rows.Scan(&s.TakenAt, &s.Remaining, &s.TotalUsed, &s.RenewalDate); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
