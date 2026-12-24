// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
)

func TestNormalizeTeam(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"tor", "TOR", false},
		{" EDM ", "EDM", false},
		{"LEAFS", "", true},
		{"T1", "", true},
	}
	for _, tc := range cases {
		got, err := normalizeTeam(tc.in)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("normalizeTeam(%q) = %q, %v", tc.in, got, err)
		}
	}
}

func TestGameResultAndStreak(t *testing.T) {
	cases := []struct {
		gf, ga int
		ended  string
		gt     int
		want   string
	}{
		{4, 2, "REG", 2, "W"},
		{2, 3, "REG", 2, "L"},
		{2, 3, "OT", 2, "OTL"},
		{1, 2, "SO", 2, "OTL"},
		{3, 2, "SO", 2, "W"},
		{2, 3, "OT", 3, "L"},
	}
	for _, tc := range cases {
		if got := gameResult(tc.gf, tc.ga, tc.ended, tc.gt); got != tc.want {
			t.Errorf("gameResult(%d,%d,%s) = %s, want %s", tc.gf, tc.ga, tc.ended, got, tc.want)
		}
	}
	streaks := []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"L", "W", "W"}, "W2"},
		{[]string{"W", "OTL"}, "OTL1"},
	}
	for _, tc := range streaks {
		if got := streakOf(tc.in); got != tc.want {
			t.Errorf("streakOf(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

const testSchedule = `{"games":[
 {"id":3,"gameDate":"2026-12-10","startTimeUTC":"2026-12-11T00:00:00Z","gameState":"FUT","gameType":2,"awayTeam":{"abbrev":"MTL"},"homeTeam":{"abbrev":"TOR"}},
 {"id":1,"gameDate":"2026-10-10","startTimeUTC":"2026-10-11T00:00:00Z","gameState":"OFF","gameType":2,"awayTeam":{"abbrev":"TOR","score":2},"homeTeam":{"abbrev":"MTL","score":3},"gameOutcome":{"lastPeriodType":"OT"}},
 {"id":2,"gameDate":"2026-11-10","startTimeUTC":"2026-11-11T00:00:00Z","gameState":"FINAL","gameType":2,"awayTeam":{"abbrev":"MTL","score":1},"homeTeam":{"abbrev":"TOR","score":4},"gameOutcome":{"lastPeriodType":"REG"}},
 {"id":9,"gameDate":"2026-09-20","startTimeUTC":"2026-09-21T00:00:00Z","gameState":"OFF","gameType":1,"awayTeam":{"abbrev":"TOR","score":9},"homeTeam":{"abbrev":"MTL","score":0}},
 {"id":4,"gameDate":"2026-11-12","startTimeUTC":"2026-11-13T00:00:00Z","gameState":"OFF","gameType":2,"awayTeam":{"abbrev":"TOR","score":5},"homeTeam":{"abbrev":"BOS","score":1}}
]}`

func TestBuildH2H(t *testing.T) {
	games, err := parseScheduleGames(json.RawMessage(testSchedule))
	if err != nil {
		t.Fatal(err)
	}
	if games[0].ID != 9 {
		t.Fatalf("games not sorted by start time: first id %d", games[0].ID)
	}
	s := buildH2H(games, "TOR", "MTL", "current")
	if s.TeamWins != 1 || s.OpponentWins != 1 || s.TeamOTL != 1 {
		t.Errorf("record = %d-%d (otl %d), want 1-1 (otl 1)", s.TeamWins, s.OpponentWins, s.TeamOTL)
	}
	if len(s.Completed) != 2 || len(s.Remaining) != 1 {
		t.Errorf("completed=%d remaining=%d, want 2 and 1 (preseason excluded)", len(s.Completed), len(s.Remaining))
	}
	if s.TeamGoals != 6 || s.OppGoals != 4 {
		t.Errorf("goals = %d-%d, want 6-4", s.TeamGoals, s.OppGoals)
	}
}

func TestBuildRace(t *testing.T) {
	data := `{"standings":[
	 {"teamAbbrev":{"default":"AAA"},"conferenceAbbrev":"E","divisionAbbrev":"A","divisionSequence":1,"conferenceSequence":1,"wildcardSequence":0,"points":40,"gamesPlayed":30,"pointPctg":0.6667},
	 {"teamAbbrev":{"default":"BBB"},"conferenceAbbrev":"E","divisionAbbrev":"A","divisionSequence":4,"conferenceSequence":7,"wildcardSequence":2,"points":30,"gamesPlayed":31,"pointPctg":0.4839},
	 {"teamAbbrev":{"default":"CCC"},"conferenceAbbrev":"E","divisionAbbrev":"M","divisionSequence":5,"conferenceSequence":9,"wildcardSequence":3,"points":28,"gamesPlayed":29,"pointPctg":0.4828},
	 {"teamAbbrev":{"default":"DDD"},"conferenceAbbrev":"E","divisionAbbrev":"A","divisionSequence":3,"conferenceSequence":6,"wildcardSequence":0,"points":31,"gamesPlayed":30,"pointPctg":0.5167},
	 {"teamAbbrev":{"default":"WWW"},"conferenceAbbrev":"W","divisionAbbrev":"C","divisionSequence":1,"conferenceSequence":1,"wildcardSequence":0,"points":44,"gamesPlayed":30,"pointPctg":0.7333}
	]}`
	rows, err := parseStandings(json.RawMessage(data))
	if err != nil {
		t.Fatal(err)
	}
	race := buildRace(rows, "e")
	if len(race) != 4 {
		t.Fatalf("len = %d, want 4 (east only)", len(race))
	}
	byTeam := map[string]raceRow{}
	for _, r := range race {
		byTeam[r.Team] = r
	}
	if r := byTeam["CCC"]; r.Position != "out" || r.PointsVsCutline != -2 || r.GamesInHandVsCutline != 2 {
		t.Errorf("CCC = %+v, want out, -2 points, +2 games in hand", r)
	}
	if r := byTeam["BBB"]; r.Position != "wildcard 2" || r.PointsVsCutline != 2 || r.GamesInHandVsCutline != -2 {
		t.Errorf("BBB = %+v, want wildcard 2, +2 cushion, -2 games in hand", r)
	}
	// DDD is division 3, so it is measured against BBB, its division's 4th place.
	if r := byTeam["DDD"]; r.PointsVsCutline != 1 || r.GamesInHandVsCutline != 1 {
		t.Errorf("DDD = %+v, want +1 over its division's 4th place, +1 game in hand", r)
	}
	if r := byTeam["AAA"]; r.Pace82 != 109 {
		t.Errorf("AAA pace = %d, want 109", r.Pace82)
	}
}

func TestBuildDensity(t *testing.T) {
	data := `{"gameWeek":[
	 {"date":"2026-12-07","games":[{"gameType":2,"awayTeam":{"abbrev":"TOR"},"homeTeam":{"abbrev":"MTL"}}]},
	 {"date":"2026-12-08","games":[{"gameType":2,"awayTeam":{"abbrev":"BOS"},"homeTeam":{"abbrev":"TOR"}},{"gameType":2,"awayTeam":{"abbrev":"A1"},"homeTeam":{"abbrev":"A2"}},{"gameType":2,"awayTeam":{"abbrev":"B1"},"homeTeam":{"abbrev":"B2"}}]},
	 {"date":"2026-12-09","games":[]}
	]}`
	var w scheduleWeek
	if err := json.Unmarshal([]byte(data), &w); err != nil {
		t.Fatal(err)
	}
	if got := filterWeekFrom(w, "2026-12-08"); len(got.GameWeek) != 2 || len(w.GameWeek) != 3 {
		t.Errorf("filterWeekFrom kept %d days (orig %d), want 2 (orig 3)", len(got.GameWeek), len(w.GameWeek))
	}
	rows := buildDensity(w, 2)
	if rows[0].Team != "TOR" || rows[0].Games != 2 || rows[0].BackToBacks != 1 || rows[0].LightNightGames != 1 {
		t.Errorf("first row = %+v, want TOR 2 games, 1 light, 1 b2b", rows[0])
	}
}

func TestPickPlayer(t *testing.T) {
	hits := []playerHit{
		{PlayerID: "1", Name: "Brian McDavid", Active: false},
		{PlayerID: "2", Name: "Connor McDavid", Active: true},
	}
	if h, _ := pickPlayer(hits, "mcdavid"); h.PlayerID != "2" {
		t.Errorf("pickPlayer active = %s, want 2", h.PlayerID)
	}
	if h, _ := pickPlayer(hits, "brian mcdavid"); h.PlayerID != "2" {
		t.Errorf("pickPlayer prefers active over retired exact match; got %s", h.PlayerID)
	}
	if _, ok := pickPlayer(nil, "x"); ok {
		t.Error("pickPlayer(nil) ok = true")
	}
}

func TestBuildForm(t *testing.T) {
	log := []gameLogRow{
		{Goals: 2, Assists: 1, Points: 3, Shots: 5, TOI: "20:00"},
		{Goals: 0, Assists: 1, Points: 1, Shots: 3, TOI: "22:30"},
		{Goals: 1, Assists: 0, Points: 1, Shots: 2, TOI: "19:00"},
	}
	season := map[string]any{"gamesPlayed": float64(10), "goals": float64(5), "assists": float64(5), "points": float64(10), "shots": float64(30), "plusMinus": float64(0)}
	f := buildForm(log, 2, false, season)
	if f.Games != 2 || f.Totals["points"] != 4 || f.PerGame["points"] != 2 || f.Season["points"] != 1 || f.Delta["points"] != 1 {
		t.Errorf("skater form = %+v", f)
	}
	if f.PerGame["toi_minutes"] != 21.3 {
		t.Errorf("toi = %v, want 21.3", f.PerGame["toi_minutes"])
	}
	g := buildForm([]gameLogRow{{ShotsAgainst: 30, GoalsAgainst: 3, TOI: "60:00", Decision: "W"}}, 5, true,
		map[string]any{"gamesPlayed": float64(5), "savePctg": 0.9, "goalsAgainstAvg": 2.5})
	if g.PerGame["save_pct"] != 0.9 || g.PerGame["gaa"] != 3 || g.Decision["W"] != 1 || g.Delta["gaa"] != 0.5 {
		t.Errorf("goalie form = %+v", g)
	}
	if _, ok := f.Log[0]["save_pct"]; ok || f.Log[0]["points"] != 3 {
		t.Errorf("skater log row = %v, want skater fields only", f.Log[0])
	}
	if _, ok := g.Log[0]["points"]; ok || g.Log[0]["decision"] != "W" {
		t.Errorf("goalie log row = %v, want goalie fields only", g.Log[0])
	}
	if toiMinutes("bad") != 0 {
		t.Error("toiMinutes(bad) != 0")
	}
}

func TestTermSafe(t *testing.T) {
	if got := termSafe("TOR\x1b[31m\tok\n"); got != "TOR[31m\tok\n" {
		t.Errorf("termSafe = %q", got)
	}
	if !nhlPlayerIDRe.MatchString("8478402") || nhlPlayerIDRe.MatchString("../x") || nhlPlayerIDRe.MatchString("+1") {
		t.Error("nhlPlayerIDRe accepted or rejected the wrong input")
	}
}

func TestOtherActiveMatches(t *testing.T) {
	hits := []playerHit{
		{PlayerID: "1", Name: "Jack Hughes", TeamAbbrev: "NJD", Active: true},
		{PlayerID: "2", Name: "Quinn Hughes", TeamAbbrev: "VAN", Active: true},
		{PlayerID: "3", Name: "Old Hughes", Active: false},
	}
	others := otherActiveMatches(hits, hits[0], "hughes")
	if len(others) != 1 || others[0].PlayerID != "2" {
		t.Fatalf("otherActiveMatches surname = %+v, want only Quinn", others)
	}
	if got := otherActiveMatches(hits, hits[1], "quinn hughes"); got != nil {
		t.Errorf("exact name match should not be ambiguous, got %+v", got)
	}
}
