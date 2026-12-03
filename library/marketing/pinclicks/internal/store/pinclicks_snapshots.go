package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

func NormalizeKeyword(keyword string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(keyword))), " ")
}
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

type KeywordMetric struct {
	Keyword       string    `json:"keyword"`
	InterestID    string    `json:"interest_id"`
	SearchVolume  *int64    `json:"search_volume"`
	FollowerCount *int64    `json:"follower_count"`
	CapturedAt    time.Time `json:"captured_at"`
}
type ResourceSnapshot struct {
	Kind       string
	Key        string
	CapturedAt time.Time
	Data       json.RawMessage
}

func (s *Store) SaveTopPins(ctx context.Context, keyword string, pins json.RawMessage, at time.Time) error {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO top_pins_snapshots VALUES(?,?,?,?)`, NormalizeKeyword(keyword), keyword, stamp(at), string(pins))
	return err
}
func (s *Store) LatestTopPins(ctx context.Context, keyword string) (json.RawMessage, time.Time, bool, error) {
	var raw, ts string
	err := s.db.QueryRowContext(ctx, `SELECT pins_json,captured_at FROM top_pins_snapshots WHERE keyword_norm=? ORDER BY captured_at DESC LIMIT 1`, NormalizeKeyword(keyword)).Scan(&raw, &ts)
	if err == sql.ErrNoRows {
		return nil, time.Time{}, false, nil
	}
	if isMissingTable(err) {
		return nil, time.Time{}, false, nil
	}
	if err != nil {
		return nil, time.Time{}, false, err
	}
	t, err := time.Parse(time.RFC3339, ts)
	return json.RawMessage(raw), t, true, err
}
func (s *Store) SaveKeywordMetrics(ctx context.Context, m KeywordMetric) error {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO keyword_metrics VALUES(?,?,?,?,?,?)`, NormalizeKeyword(m.Keyword), m.Keyword, nullString(m.InterestID), nullableInt(m.SearchVolume), nullableInt(m.FollowerCount), stamp(m.CapturedAt))
	return err
}
func nullableInt(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}
func nullString(v string) any {
	if v == "" {
		return nil
	}
	return v
}
func (s *Store) LatestKeywordMetric(ctx context.Context, keyword string) (KeywordMetric, bool, error) {
	var m KeywordMetric
	var interest sql.NullString
	var volume, followers sql.NullInt64
	var ts string
	err := s.db.QueryRowContext(ctx, `SELECT keyword,interest_id,search_volume,follower_count,captured_at FROM keyword_metrics WHERE keyword_norm=? ORDER BY captured_at DESC LIMIT 1`, NormalizeKeyword(keyword)).Scan(&m.Keyword, &interest, &volume, &followers, &ts)
	if err == sql.ErrNoRows {
		return m, false, nil
	}
	if isMissingTable(err) {
		return m, false, nil
	}
	if err != nil {
		return m, false, err
	}
	if interest.Valid {
		m.InterestID = interest.String
	}
	if volume.Valid {
		m.SearchVolume = &volume.Int64
	}
	if followers.Valid {
		m.FollowerCount = &followers.Int64
	}
	m.CapturedAt, err = time.Parse(time.RFC3339, ts)
	return m, true, err
}
func (s *Store) SaveResourceSnapshot(ctx context.Context, kind, key string, data json.RawMessage, at time.Time) error {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO resource_snapshots VALUES(?,?,?,?)`, kind, key, stamp(at), string(data))
	return err
}
func (s *Store) ListResourceSnapshots(ctx context.Context, kind, key string, since time.Time) ([]ResourceSnapshot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind,key,captured_at,data_json FROM resource_snapshots WHERE kind=? AND key=? AND captured_at>=? ORDER BY captured_at ASC`, kind, key, stamp(since))
	if isMissingTable(err) {
		return []ResourceSnapshot{}, nil
	}
	if err != nil {
		return []ResourceSnapshot{}, err
	}
	out := []ResourceSnapshot{}
	for rows.Next() {
		var r ResourceSnapshot
		var ts, raw string
		if err = rows.Scan(&r.Kind, &r.Key, &ts, &raw); err != nil {
			_ = rows.Close()
			return nil, err
		}
		r.CapturedAt, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		r.Data = json.RawMessage(raw)
		out = append(out, r)
	}
	err = rows.Err()
	_ = rows.Close()
	return out, err
}

// isMissingTable reports a snapshot table that a read-only open has not
// migrated yet (an older local DB); callers treat it as "nothing stored".
func isMissingTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no such table")
}
