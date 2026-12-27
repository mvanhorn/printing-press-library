// Copyright 2026 praburajasekaran and contributors. Licensed under Apache-2.0. See LICENSE.

package meetup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/meetup/internal/cliutil"
	_ "modernc.org/sqlite"
)

// EventStore persists synced Meetup events in a local SQLite database for offline search and drift tracking.
type EventStore struct {
	db   *sql.DB
	path string
}

// DefaultDBPath resolves data-meetup.db inside the shared Printing Press data directory
// without touching the filesystem, so --dry-run creates zero directories and combined
// --home + MEETUP_DATA_DIR overrides follow the exact same precedence ladder as `local-data purge`.
func DefaultDBPath() (string, error) {
	dataDir, err := cliutil.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataDir, "data-meetup.db"), nil
}

// OpenEventStore opens (and initializes) the local Meetup SQLite database for writes.
func OpenEventStore(dbPath string) (*EventStore, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	s := &EventStore{db: db, path: dbPath}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// OpenEventStoreReadOnly opens an existing local Meetup SQLite database without creating
// directories or empty database files when no sync has run yet.
func OpenEventStoreReadOnly(dbPath string) (*EventStore, error) {
	if _, err := os.Stat(dbPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("no synced Meetup data at %s; run `meetup-pp-cli sync` first", dbPath)
		}
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	return &EventStore{db: db, path: dbPath}, nil
}

func (s *EventStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *EventStore) Path() string {
	return s.path
}

func (s *EventStore) initSchema() error {
	const ddl = `
CREATE TABLE IF NOT EXISTS meetup_events (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	date_time TEXT NOT NULL,
	end_time TEXT NOT NULL DEFAULT '',
	event_url TEXT NOT NULL,
	event_type TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT '',
	venue_name TEXT NOT NULL DEFAULT '',
	venue_address TEXT NOT NULL DEFAULT '',
	venue_city TEXT NOT NULL DEFAULT '',
	group_name TEXT NOT NULL DEFAULT '',
	group_urlname TEXT NOT NULL DEFAULT '',
	fee_amount REAL NOT NULL DEFAULT 0,
	fee_currency TEXT NOT NULL DEFAULT '',
	source_query TEXT NOT NULL DEFAULT '',
	first_seen_at TEXT NOT NULL,
	last_seen_at TEXT NOT NULL,
	prev_date_time TEXT NOT NULL DEFAULT '',
	raw_json TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_meetup_events_datetime ON meetup_events(date_time);
CREATE INDEX IF NOT EXISTS idx_meetup_events_last_seen ON meetup_events(last_seen_at);

CREATE TABLE IF NOT EXISTS meetup_sync_runs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	synced_at TEXT NOT NULL,
	city TEXT NOT NULL DEFAULT '',
	queries TEXT NOT NULL DEFAULT '',
	total_fetched INTEGER NOT NULL DEFAULT 0,
	new_count INTEGER NOT NULL DEFAULT 0,
	rescheduled_count INTEGER NOT NULL DEFAULT 0
);
`
	_, err := s.db.Exec(ddl)
	return err
}

type SyncSummary struct {
	SyncedAt         string `json:"synced_at"`
	DBPath           string `json:"db_path"`
	City             string `json:"city,omitempty"`
	Queries          string `json:"queries,omitempty"`
	TotalFetched     int    `json:"total_fetched"`
	NewCount         int    `json:"new_count"`
	RescheduledCount int    `json:"rescheduled_count"`
	NewEventIDs      []string `json:"new_event_ids,omitempty"`
}

// UpsertEvents stores fetched events and tracks new & rescheduled items.
func (s *EventStore) UpsertEvents(ctx context.Context, events []Event, city, queries string) (SyncSummary, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	summary := SyncSummary{
		SyncedAt:     now,
		DBPath:       s.path,
		City:         city,
		Queries:      queries,
		TotalFetched: len(events),
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return summary, err
	}
	defer func() { _ = tx.Rollback() }()

	for _, e := range events {
		var existingDate, existingFirstSeen string
		err := tx.QueryRowContext(ctx, `SELECT date_time, first_seen_at FROM meetup_events WHERE id = ?`, e.ID).Scan(&existingDate, &existingFirstSeen)
		isNew := err == sql.ErrNoRows
		if err != nil && !isNew {
			return summary, err
		}

		firstSeen := existingFirstSeen
		prevDate := ""
		if isNew {
			firstSeen = now
			summary.NewCount++
			summary.NewEventIDs = append(summary.NewEventIDs, e.ID)
		} else if existingDate != e.DateTime {
			prevDate = existingDate
			summary.RescheduledCount++
		}

		v := e.PrimaryVenue()
		var vName, vAddr, vCity string
		if v != nil {
			vName, vAddr, vCity = v.Name, v.Address, v.City
		}
		var gName, gSlug string
		if e.Group != nil {
			gName, gSlug = e.Group.Name, e.Group.URLName
		}
		var feeAmt float64
		var feeCur string
		if e.FeeSettings != nil {
			feeAmt, feeCur = e.FeeSettings.Amount, e.FeeSettings.Currency
		}
		raw, _ := json.Marshal(e)

		_, err = tx.ExecContext(ctx, `
INSERT INTO meetup_events (
	id, title, description, date_time, end_time, event_url, event_type, status,
	venue_name, venue_address, venue_city, group_name, group_urlname,
	fee_amount, fee_currency, source_query, first_seen_at, last_seen_at, prev_date_time, raw_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	title = excluded.title,
	description = CASE WHEN excluded.description != '' THEN excluded.description ELSE meetup_events.description END,
	date_time = excluded.date_time,
	end_time = excluded.end_time,
	event_url = excluded.event_url,
	event_type = excluded.event_type,
	status = excluded.status,
	venue_name = excluded.venue_name,
	venue_address = excluded.venue_address,
	venue_city = excluded.venue_city,
	group_name = excluded.group_name,
	group_urlname = excluded.group_urlname,
	fee_amount = excluded.fee_amount,
	fee_currency = excluded.fee_currency,
	source_query = CASE WHEN excluded.source_query != '' THEN excluded.source_query ELSE meetup_events.source_query END,
	last_seen_at = excluded.last_seen_at,
	prev_date_time = excluded.prev_date_time,
	raw_json = excluded.raw_json
`, e.ID, e.Title, e.Description, e.DateTime, e.EndTime, e.EventURL, e.EventType, e.Status,
			vName, vAddr, vCity, gName, gSlug, feeAmt, feeCur, e.SourceQuery, firstSeen, now, prevDate, string(raw))
		if err != nil {
			return summary, err
		}
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO meetup_sync_runs (synced_at, city, queries, total_fetched, new_count, rescheduled_count)
VALUES (?, ?, ?, ?, ?, ?)
`, now, city, queries, summary.TotalFetched, summary.NewCount, summary.RescheduledCount)
	if err != nil {
		return summary, err
	}

	if err := tx.Commit(); err != nil {
		return summary, err
	}
	return summary, nil
}

type StoredEvent struct {
	Event
	FirstSeenAt  string `json:"first_seen_at"`
	LastSeenAt   string `json:"last_seen_at"`
	PrevDateTime string `json:"prev_date_time,omitempty"`
}

type WatchReport struct {
	LastSyncAt   string        `json:"last_sync_at"`
	PrevSyncAt   string        `json:"prev_sync_at,omitempty"`
	NewEvents    []StoredEvent `json:"new_events"`
	Rescheduled  []StoredEvent `json:"rescheduled_events"`
	TotalTracked int           `json:"total_tracked"`
}

// Watch compares the latest sync run against prior state to surface new and rescheduled events.
func (s *EventStore) Watch(ctx context.Context) (WatchReport, error) {
	var report WatchReport
	rows, err := s.db.QueryContext(ctx, `SELECT synced_at FROM meetup_sync_runs ORDER BY id DESC LIMIT 2`)
	if err != nil {
		return report, err
	}
	defer rows.Close()
	var syncTimes []string
	for rows.Next() {
		var ts string
		if err := rows.Scan(&ts); err != nil {
			return report, err
		}
		syncTimes = append(syncTimes, ts)
	}
	if len(syncTimes) == 0 {
		return report, fmt.Errorf("no sync runs found yet; run `meetup-pp-cli sync` first")
	}
	report.LastSyncAt = syncTimes[0]
	if len(syncTimes) > 1 {
		report.PrevSyncAt = syncTimes[1]
	}

	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM meetup_events`).Scan(&report.TotalTracked)

	evRows, err := s.db.QueryContext(ctx, `
SELECT raw_json, first_seen_at, last_seen_at, prev_date_time
FROM meetup_events
WHERE first_seen_at = ? OR (prev_date_time != '' AND last_seen_at = ?)
ORDER BY date_time ASC
`, report.LastSyncAt, report.LastSyncAt)
	if err != nil {
		return report, err
	}
	defer evRows.Close()

	report.NewEvents = []StoredEvent{}
	report.Rescheduled = []StoredEvent{}
	for evRows.Next() {
		var raw, firstSeen, lastSeen, prevDate string
		if err := evRows.Scan(&raw, &firstSeen, &lastSeen, &prevDate); err != nil {
			return report, err
		}
		var e Event
		if err := json.Unmarshal([]byte(raw), &e); err != nil {
			continue
		}
		se := StoredEvent{
			Event:        e,
			FirstSeenAt:  firstSeen,
			LastSeenAt:   lastSeen,
			PrevDateTime: prevDate,
		}
		if firstSeen == report.LastSyncAt {
			report.NewEvents = append(report.NewEvents, se)
		}
		if prevDate != "" && lastSeen == report.LastSyncAt {
			report.Rescheduled = append(report.Rescheduled, se)
		}
	}
	sortStoredEvents(report.NewEvents)
	sortStoredEvents(report.Rescheduled)
	return report, nil
}

func sortStoredEvents(events []StoredEvent) {
	sort.Slice(events, func(i, j int) bool {
		if cmp := CompareEventTime(events[i].DateTime, events[j].DateTime); cmp != 0 {
			return cmp < 0
		}
		return events[i].ID < events[j].ID
	})
}

// QueryLocalEvents searches locally synced upcoming events with optional text filter.
func (s *EventStore) QueryLocalEvents(ctx context.Context, textFilter string, inPersonOnly bool) ([]StoredEvent, error) {
	var keywords []string
	if strings.TrimSpace(textFilter) != "" {
		keywords = []string{strings.TrimSpace(textFilter)}
	}
	return s.QueryLocalEventsMulti(ctx, keywords, inPersonOnly)
}

// QueryLocalEventsMulti searches locally synced upcoming events matching any of the provided keywords.
func (s *EventStore) QueryLocalEventsMulti(ctx context.Context, keywords []string, inPersonOnly bool) ([]StoredEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT raw_json, first_seen_at, last_seen_at, prev_date_time
FROM meetup_events
ORDER BY date_time ASC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	needles := make([]string, 0, len(keywords))
	for _, kw := range keywords {
		if n := strings.ToLower(strings.TrimSpace(kw)); n != "" {
			needles = append(needles, n)
		}
	}
	out := []StoredEvent{}
	for rows.Next() {
		var raw, firstSeen, lastSeen, prevDate string
		if err := rows.Scan(&raw, &firstSeen, &lastSeen, &prevDate); err != nil {
			return nil, err
		}
		var e Event
		if err := json.Unmarshal([]byte(raw), &e); err != nil {
			continue
		}
		if inPersonOnly && IsLikelyOnline(e) {
			continue
		}
		if len(needles) > 0 {
			hay := strings.ToLower(e.Title + " " + e.Description + " " + e.VenueSummary())
			if e.Group != nil {
				hay += " " + strings.ToLower(e.Group.Name)
			}
			matched := false
			for _, needle := range needles {
				if strings.Contains(hay, needle) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, StoredEvent{
			Event:        e,
			FirstSeenAt:  firstSeen,
			LastSeenAt:   lastSeen,
			PrevDateTime: prevDate,
		})
	}
	sortStoredEvents(out)
	return out, nil
}
