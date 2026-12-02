// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/config"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/sportsdb"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/store"
)

// tsdbDBName is the local store name shared by the hand-written commands.
const tsdbDBName = "thesportsdb-pp-cli"

// Resource types the hand-written commands read and write in the local store.
const (
	tsdbEventsResource = "events"
	tsdbTeamsResource  = "teams"
	// tsdbMovedBaseline holds the copy of each event that 'moved' last saw.
	// Only 'moved' writes it, so other commands cannot hide a change.
	tsdbMovedBaseline = "moved_baseline"
)

// eventView is how the hand-written commands print one event.
type eventView struct {
	ID           string `json:"id_event"`
	Event        string `json:"event"`
	Sport        string `json:"sport,omitempty"`
	LeagueID     string `json:"id_league,omitempty"`
	League       string `json:"league,omitempty"`
	Season       string `json:"season,omitempty"`
	HomeID       string `json:"id_home_team,omitempty"`
	Home         string `json:"home_team,omitempty"`
	AwayID       string `json:"id_away_team,omitempty"`
	Away         string `json:"away_team,omitempty"`
	KickoffUTC   string `json:"kickoff_utc,omitempty"`
	KickoffLocal string `json:"kickoff_local,omitempty"`
	Venue        string `json:"venue,omitempty"`
	Status       string `json:"status"`
	State        string `json:"state"`
	HomeScore    string `json:"home_score,omitempty"`
	AwayScore    string `json:"away_score,omitempty"`
	Result       string `json:"result,omitempty"`
	// AfterExtraTime is true when the score includes extra time or penalties,
	// so it is not the regulation-time result.
	AfterExtraTime bool `json:"after_extra_time,omitempty"`
}

// toEventView converts an event for output. teamID, when set, fills Result
// with that team's W/D/L.
func toEventView(e sportsdb.Event, now time.Time, teamID string) eventView {
	v := eventView{
		ID: e.IDEvent, Event: e.StrEvent, Sport: e.StrSport,
		LeagueID: e.IDLeague, League: e.StrLeague, Season: e.StrSeason,
		HomeID: e.IDHomeTeam, Home: e.StrHomeTeam, AwayID: e.IDAwayTeam, Away: e.StrAwayTeam,
		Venue:          e.StrVenue,
		Status:         sportsdb.Status(e),
		State:          sportsdb.Classify(e, now),
		AfterExtraTime: sportsdb.AfterExtraTime(e),
	}
	// W/D/L only for final games decided in regulation time.
	if v.State == sportsdb.StateFinal && !v.AfterExtraTime {
		v.Result = sportsdb.ResultFor(e, teamID)
	}
	if k, ok := sportsdb.Kickoff(e); ok {
		v.KickoffUTC = k.Format(time.RFC3339)
		v.KickoffLocal = k.Local().Format("2006-01-02 15:04 MST")
	}
	if h, a, ok := sportsdb.Score(e); ok {
		v.HomeScore, v.AwayScore = h, a
	}
	return v
}

// fetchEvents calls one TheSportsDB endpoint and returns the events in it.
func fetchEvents(ctx context.Context, c *client.Client, path string, params map[string]string) ([]sportsdb.RawEvent, error) {
	// No response cache: a 5-minute-old status or kickoff is the data these
	// commands exist to catch.
	data, err := c.GetNoCache(ctx, path, params)
	if err != nil {
		var rl *cliutil.RateLimitError
		if errors.As(err, &rl) {
			return nil, rateLimitErr(fmt.Errorf("calling %s: %w", path, err))
		}
		return nil, fmt.Errorf("calling %s: %w", path, err)
	}
	evs, err := sportsdb.ParseEventList(data)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return evs, nil
}

// openTSDBStore opens (and creates when missing) the local store.
// It returns nil without error when THESPORTSDB_NO_LOCAL_DATA=1.
func openTSDBStore(ctx context.Context) (*store.Store, error) {
	if localDataDisabled() {
		return nil, nil
	}
	db, err := store.OpenWithContext(ctx, defaultDBPath(tsdbDBName))
	if err != nil {
		return nil, fmt.Errorf("opening local store: %w", err)
	}
	return db, nil
}

// openTSDBStoreIfExists opens the local store only when its file exists.
// It returns nil without error when there is no store yet.
func openTSDBStoreIfExists(ctx context.Context) (*store.Store, error) {
	if localDataDisabled() {
		return nil, nil
	}
	path := defaultDBPath(tsdbDBName)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, nil
	}
	return openTSDBStore(ctx)
}

// saveEvents writes events to the local store so later local reads see them.
// It does nothing when db is nil (local data turned off).
func saveEvents(db *store.Store, evs []sportsdb.RawEvent) error {
	for _, ev := range evs {
		if err := replaceResource(db, tsdbEventsResource, ev.Event.IDEvent, ev.Raw); err != nil {
			return fmt.Errorf("saving event %s: %w", ev.Event.IDEvent, err)
		}
	}
	return nil
}

// replaceResource stores raw as the whole new copy of a row. store.Upsert alone
// merges and keeps old values where the new copy has null, but in TheSportsDB a
// null means cleared (a removed score or a kickoff now to be decided).
func replaceResource(db *store.Store, resourceType, id string, raw json.RawMessage) error {
	if db == nil {
		return nil
	}
	if _, err := db.DB().Exec(`DELETE FROM resources WHERE resource_type = ? AND id = ?`, resourceType, id); err != nil {
		return err
	}
	return db.Upsert(resourceType, id, raw)
}

// replaceAllInTx stores each event as the whole new copy of its row, all in one
// transaction: either every row is replaced or none is. It writes the resources
// table directly, so the rows are not added to search indexes.
func replaceAllInTx(db *store.Store, resourceType string, evs []sportsdb.RawEvent) error {
	tx, err := db.DB().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, ev := range evs {
		if _, err := tx.Exec(`DELETE FROM resources WHERE resource_type = ? AND id = ?`, resourceType, ev.Event.IDEvent); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO resources (id, resource_type, data) VALUES (?, ?, ?)`, ev.Event.IDEvent, resourceType, string(ev.Raw)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// storedEvent returns the stored copy of an event, or false when none is stored.
func storedEvent(db *store.Store, id string) (sportsdb.Event, bool, error) {
	return storedEventIn(db, tsdbEventsResource, id)
}

// storedEventIn reads an event from the given resource type.
func storedEventIn(db *store.Store, resourceType, id string) (sportsdb.Event, bool, error) {
	if db == nil {
		return sportsdb.Event{}, false, nil
	}
	raw, err := db.Get(resourceType, id)
	if err == sql.ErrNoRows {
		return sportsdb.Event{}, false, nil
	}
	if err != nil {
		return sportsdb.Event{}, false, fmt.Errorf("reading stored event %s: %w", id, err)
	}
	var e sportsdb.Event
	if err := json.Unmarshal(raw, &e); err != nil {
		return sportsdb.Event{}, false, fmt.Errorf("decoding stored event %s: %w", id, err)
	}
	return e, true, nil
}

// queryStoredEvents reads stored events matching a SQL condition on the JSON data.
// Rows are drained before returning so callers may query again.
func queryStoredEvents(ctx context.Context, db *store.Store, where string, args ...any) ([]sportsdb.Event, error) {
	q := `SELECT data FROM resources WHERE resource_type = ?`
	all := append([]any{tsdbEventsResource}, args...)
	if where != "" {
		q += " AND " + where
	}
	rows, err := db.DB().QueryContext(ctx, q, all...)
	if err != nil {
		return nil, fmt.Errorf("querying stored events: %w", err)
	}
	raws := make([]string, 0)
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("reading stored event: %w", err)
		}
		raws = append(raws, data)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("reading stored events: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	out := make([]sportsdb.Event, 0, len(raws))
	for _, data := range raws {
		var e sportsdb.Event
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			return nil, fmt.Errorf("decoding stored event: %w", err)
		}
		if e.IDEvent != "" {
			out = append(out, e)
		}
	}
	return out, nil
}

// usingFreeKey reports whether requests use the shared free key, whose
// row caps truncate list results.
func usingFreeKey(flags *rootFlags) bool {
	cfg, err := config.Load(flags.configPath)
	if err != nil {
		return true
	}
	return cfg.PremiumKey() == ""
}

// splitCSV splits a comma-separated flag value, dropping empty items.
func splitCSV(s string) []string {
	out := make([]string, 0)
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// printEventTable prints events as an aligned human table.
func printEventTable(w io.Writer, events []eventView) {
	tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "KICKOFF (LOCAL)\tEVENT\tSTATE\tSCORE\tID")
	for _, e := range events {
		score := ""
		if e.HomeScore != "" {
			score = e.HomeScore + "-" + e.AwayScore
		}
		if e.Result != "" {
			score += " " + e.Result
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", e.KickoffLocal, e.Event, e.State, score, e.ID)
	}
	_ = tw.Flush()
}
