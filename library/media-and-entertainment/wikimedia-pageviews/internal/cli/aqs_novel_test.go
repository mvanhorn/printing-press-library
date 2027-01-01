// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
	"time"
)

func TestComputeStatsZeroFill(t *testing.T) {
	st := computeStats([]dayPoint{{"2026-11-01", 10}, {"2026-11-02", 0}, {"2026-11-03", 30}})
	if st.Total != 40 || st.ZeroDays != 1 || st.PeakDate != "2026-11-03" || st.Median != 10 {
		t.Fatalf("unexpected stats: %+v", st)
	}
}

func TestFindSpikes(t *testing.T) {
	var s []dayPoint
	for i := 0; i < 20; i++ {
		s = append(s, dayPoint{Date: "d", Views: 100})
	}
	s[18].Views = 500
	got := findSpikes(s, 14, 3, 100)
	if len(got) != 1 || got[0].Multiplier != 5 {
		t.Fatalf("want one 5x spike, got %+v", got)
	}
}

func TestDiffTopAndNoise(t *testing.T) {
	cur := filterNoise([]topArticle{{"Main_Page", 1000, 1}, {"A", 500, 2}, {"B", 100, 3}}, false)
	prev := []topArticle{{"A", 100, 5}, {"C", 90, 6}}
	movers, dropped := diffTop(cur, prev, 0)
	if len(movers) != 2 || movers[0].Article != "A" || movers[0].Delta != 400 || !movers[1].New {
		t.Fatalf("unexpected movers: %+v", movers)
	}
	if len(dropped) != 1 || dropped[0] != "C" {
		t.Fatalf("unexpected dropped: %v", dropped)
	}
}

func TestBuildTopHistoryStreakUsesCoverage(t *testing.T) {
	covered := []string{"2026-11-01", "2026-11-02", "2026-11-03"}
	apps := []topAppearance{{"2026-11-01", 9, 1}, {"2026-11-03", 4, 1}}
	r := buildTopHistory(covered, apps)
	if r.CurrentStreak != 1 || *r.BestRank != 4 || r.DaysCovered != 3 {
		t.Fatalf("unexpected history: %+v", r)
	}
}

func TestCollectMonthlyShapes(t *testing.T) {
	raw := json.RawMessage(`{"items":[{"results":[{"timestamp":"2026-11-01T00:00:00.000Z","editors":5}]},{"timestamp":"2026110100","views":7}]}`)
	if got := collectMonthly(raw, "editors"); got["2026-11"] != 5 {
		t.Fatalf("editors: %v", got)
	}
	if got := collectMonthly(raw, "views"); got["2026-11"] != 7 {
		t.Fatalf("views: %v", got)
	}
}

func TestBotSignalsAndRankGaps(t *testing.T) {
	if len(botSignals(25, 50, 5000)) != 1 || len(botSignals(1, 5, 5000)) != 1 || len(botSignals(1, 50, 5000)) != 0 {
		t.Fatal("bot signal thresholds wrong")
	}
	v := 10.0
	rows := []gapRow{{"A", 100, 10, &v}, {"B", 50, 0, nil}}
	rankGaps(rows)
	if rows[0].Article != "B" {
		t.Fatalf("zero-edit page should rank first: %+v", rows)
	}
}

func TestResolveWindow(t *testing.T) {
	s, e, err := resolveWindow(0, "2026-11-01", "20261103")
	if err != nil || s.Format(aqsDay) != "20261101" || e.Format(aqsDay) != "20261103" {
		t.Fatalf("got %v %v %v", s, e, err)
	}
	if _, _, err := resolveWindow(0, "", ""); err == nil {
		t.Fatal("want error for --days 0")
	}
}

func TestTopHistoryStreakStopsAtCoverageGap(t *testing.T) {
	covered := []string{"2026-11-01", "2026-11-15", "2026-11-16"}
	apps := []topAppearance{{"2026-11-01", 3, 1}, {"2026-11-15", 2, 1}, {"2026-11-16", 1, 1}}
	if r := buildTopHistory(covered, apps); r.CurrentStreak != 2 {
		t.Fatalf("streak across a coverage gap: got %d, want 2", r.CurrentStreak)
	}
}

func TestFindSpikesZeroBaseline(t *testing.T) {
	s := make([]dayPoint, 16)
	s[15].Views = 5000
	got := findSpikes(s, 14, 3, 100)
	if len(got) != 1 || got[0].Views != 5000 {
		t.Fatalf("quiet article jump not reported: %+v", got)
	}
}

func TestComputeStatsAllZeroHasNoPeak(t *testing.T) {
	if st := computeStats([]dayPoint{{"2026-11-01", 0}, {"2026-11-02", 0}}); st.PeakDate != "" {
		t.Fatalf("all-zero series reported a peak date: %+v", st)
	}
}

func TestDiffTopNewEntryDeltaFromFloor(t *testing.T) {
	prev := []topArticle{{"A", 500, 1}, {"B", 200, 2}}
	movers, _ := diffTop([]topArticle{{"C", 900, 1}}, prev, 0)
	if movers[0].Delta != 700 || !movers[0].DeltaMin || movers[0].PrevViews != nil {
		t.Fatalf("new entry delta should be measured from the baseline floor: %+v", movers[0])
	}
}

func TestResolveWindowRejectsUnloadedAndEarlyDays(t *testing.T) {
	future := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
	if _, _, err := resolveWindow(7, "", future); err == nil {
		t.Fatal("want error for an end after the latest loaded day")
	}
	if _, _, err := resolveWindow(0, "2015-01-01", "2015-08-01"); err == nil {
		t.Fatal("want error for a start before 2015-07-01")
	}
	s, e, err := resolveWindow(7, "", "")
	if err != nil || e.Sub(s) != 6*24*time.Hour || !e.Equal(defaultEndDay()) {
		t.Fatalf("--days window: %v %v %v", s, e, err)
	}
}
