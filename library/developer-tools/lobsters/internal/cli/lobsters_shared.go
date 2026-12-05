// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/lobsters"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/store"
)

// Lobsters rejects (404/500) when a comma in a multi-tag path (/t/go,rust.json) arrives
// percent-encoded as %2C. The generated path escaper encodes commas, so this
// hook restores literal commas on the wire for every client (CLI and MCP).
func init() {
	registerClientHook(func(c *client.Client) error {
		if c == nil || c.HTTPClient == nil {
			return nil
		}
		base := c.HTTPClient.Transport
		if base == nil {
			base = http.DefaultTransport
		}
		c.HTTPClient.Transport = commaPathTransport{base: base}
		return nil
	})
}

type commaPathTransport struct{ base http.RoundTripper }

func (t commaPathTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	escaped := req.URL.EscapedPath()
	if strings.Contains(escaped, "%2C") || strings.Contains(escaped, "%2c") {
		clone := req.Clone(req.Context())
		u := *req.URL
		u.RawPath = strings.NewReplacer("%2C", ",", "%2c", ",").Replace(escaped)
		clone.URL = &u
		return t.base.RoundTrip(clone)
	}
	return t.base.RoundTrip(req)
}

// lobstersFeedPath maps a feed name and 1-based page to its JSON path.
func lobstersFeedPath(feed string, page int) (string, error) {
	if page < 1 {
		page = 1
	}
	p := strconv.Itoa(page)
	switch feed {
	case "hottest", "":
		return "/page/" + p + ".json", nil
	case "newest":
		return "/newest/page/" + p + ".json", nil
	case "active":
		return "/active/page/" + p + ".json", nil
	}
	return "", fmt.Errorf("unknown feed %q (use hottest, newest or active)", feed)
}

// fetchLobstersStories GETs a story feed path and decodes it. It skips the
// response-cache read so scores recorded as snapshots are observed now, not
// replayed from a cached response up to five minutes old.
func fetchLobstersStories(ctx context.Context, c *client.Client, path string) ([]lobsters.Story, error) {
	data, err := c.GetNoCache(ctx, path, map[string]string{})
	if err != nil {
		return nil, err
	}
	return lobsters.ParseStories(data)
}

// requireLocalData refuses commands that write the local store while the
// operator has disabled local data with LOBSTERS_NO_LOCAL_DATA=1.
func requireLocalData(name string) error {
	if localDataDisabled() {
		return usageErr(fmt.Errorf("%s is disabled while %s=1: it records stories and snapshots in the local store", name, noLocalDataEnvVar))
	}
	return nil
}

// openLobstersStore opens the local store and ensures the novel tables exist.
func openLobstersStore(ctx context.Context, dbPath string) (*store.Store, error) {
	if dbPath == "" {
		dbPath = defaultDBPath("lobsters-pp-cli")
	}
	db, err := store.OpenWithContext(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening local store %s: %w", dbPath, err)
	}
	if err := ensureLobstersTables(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func ensureLobstersTables(ctx context.Context, db *store.Store) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS lobsters_seen (
			short_id TEXT PRIMARY KEY,
			seen_at DATETIME NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS lobsters_snapshots (
			short_id TEXT NOT NULL,
			score INTEGER NOT NULL,
			comment_count INTEGER NOT NULL,
			observed_at DATETIME NOT NULL,
			PRIMARY KEY (short_id, observed_at)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_lobsters_snapshots_id ON lobsters_snapshots(short_id, observed_at)`,
	}
	for _, s := range stmts {
		if _, err := db.DB().ExecContext(ctx, s); err != nil {
			return fmt.Errorf("creating lobsters tables: %w", err)
		}
	}
	return nil
}

// cacheLobstersStories stores fetched stories in the shared resources table
// so 'search', 'trends' and 'analytics' see them without a separate sync.
func cacheLobstersStories(db *store.Store, stories []lobsters.Story) error {
	if len(stories) == 0 {
		return nil
	}
	items := make([]json.RawMessage, 0, len(stories))
	for _, s := range stories {
		raw, err := json.Marshal(s)
		if err != nil {
			return err
		}
		items = append(items, raw)
	}
	if _, _, err := db.UpsertBatch("stories", items); err != nil {
		return fmt.Errorf("caching stories locally: %w", err)
	}
	return nil
}

// recordLobstersSnapshots writes one score/comment observation per story.
func recordLobstersSnapshots(ctx context.Context, db *store.Store, stories []lobsters.Story, at time.Time) error {
	tx, err := db.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	stamp := at.UTC().Format(snapshotTimeLayout)
	for _, s := range stories {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR REPLACE INTO lobsters_snapshots (short_id, score, comment_count, observed_at) VALUES (?, ?, ?, ?)`,
			s.ShortID, s.Score, s.CommentCount, stamp); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("recording snapshot: %w", err)
		}
	}
	return tx.Commit()
}

// loadLatestSnapshots returns the most recent snapshot per short_id taken
// strictly before cutoff.
func loadLatestSnapshots(ctx context.Context, db *store.Store, cutoff time.Time) (map[string]lobsters.Snapshot, error) {
	rows, err := db.DB().QueryContext(ctx, `
		SELECT s.short_id, s.score, s.comment_count, s.observed_at
		FROM lobsters_snapshots s
		JOIN (
			SELECT short_id, MAX(observed_at) AS latest
			FROM lobsters_snapshots
			WHERE observed_at < ?
			GROUP BY short_id
		) m ON m.short_id = s.short_id AND m.latest = s.observed_at`,
		cutoff.UTC().Format(snapshotTimeLayout))
	if err != nil {
		return nil, fmt.Errorf("reading snapshots: %w", err)
	}
	out := make(map[string]lobsters.Snapshot)
	for rows.Next() {
		var snap lobsters.Snapshot
		var observed string
		if err := rows.Scan(&snap.ShortID, &snap.Score, &snap.CommentCount, &observed); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scanning snapshot: %w", err)
		}
		t, perr := time.Parse(snapshotTimeLayout, observed)
		if perr != nil {
			t, perr = time.Parse(time.RFC3339Nano, observed)
		}
		if perr != nil {
			continue
		}
		snap.ObservedAt = t
		out[snap.ShortID] = snap
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	return out, rows.Close()
}

// joinEscapedTags path-escapes each tag and joins them with literal commas,
// the multi-tag form Lobsters accepts (/t/go,rust.json).
func joinEscapedTags(tags []string) string {
	escaped := make([]string, 0, len(tags))
	for _, t := range tags {
		escaped = append(escaped, cliutil.EscapePathParam(t))
	}
	return strings.Join(escaped, ",")
}

func splitCSV(s string) []string {
	out := make([]string, 0)
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// snapshotTimeLayout is fixed-width so observed_at values sort correctly as
// strings in SQLite (RFC3339Nano trims trailing zeros and does not).
const snapshotTimeLayout = "2006-01-02T15:04:05.000000000Z"
