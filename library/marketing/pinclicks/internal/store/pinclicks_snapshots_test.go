package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestPinClicksSnapshots(t *testing.T) {
	s, err := OpenWithContext(context.Background(), filepath.Join(t.TempDir(), "snap.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err = s.SaveTopPins(ctx, "Self  Care", json.RawMessage(`[1]`), base); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveTopPins(ctx, "self care", json.RawMessage(`[2]`), base.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	pins, at, ok, err := s.LatestTopPins(ctx, "SELF CARE")
	if err != nil || !ok || string(pins) != "[2]" || !at.Equal(base.Add(time.Minute)) {
		t.Fatalf("latest: %s %v %v %v", pins, at, ok, err)
	}
	for _, d := range []time.Duration{time.Minute, 2 * time.Minute} {
		if err = s.SaveResourceSnapshot(ctx, "rankings", "all", json.RawMessage(`{}`), base.Add(d)); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.ListResourceSnapshots(ctx, "rankings", "all", base.Add(2*time.Minute))
	if err != nil || len(rows) != 1 || !rows[0].CapturedAt.Equal(base.Add(2*time.Minute)) {
		t.Fatalf("rows: %+v %v", rows, err)
	}
	if _, found, err := s.LatestKeywordMetric(ctx, "missing"); err != nil || found {
		t.Fatalf("missing metric found=%v err=%v", found, err)
	}
	if err = s.SaveKeywordMetrics(ctx, KeywordMetric{Keyword: "nullable", CapturedAt: base}); err != nil {
		t.Fatal(err)
	}
	m, found, err := s.LatestKeywordMetric(ctx, "nullable")
	if err != nil || !found || m.SearchVolume != nil || m.FollowerCount != nil {
		t.Fatalf("nullable metric=%+v found=%v err=%v", m, found, err)
	}
}
