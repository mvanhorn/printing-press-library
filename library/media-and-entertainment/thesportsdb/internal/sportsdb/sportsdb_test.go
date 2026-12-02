// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

package sportsdb

import (
	"encoding/json"
	"testing"
	"time"
)

func sp(s string) *string { return &s }

func TestParseEventList(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		{"events key", `{"events":[{"idEvent":"1"},{"idEvent":"2"}]}`, 2},
		{"results key", `{"results":[{"idEvent":"9"}]}`, 1},
		{"null array", `{"events":null}`, 0},
		{"missing id skipped", `{"events":[{"strEvent":"x"}]}`, 0},
	}
	if _, err := ParseEventList(json.RawMessage(`{"events":"upgrade for more"}`)); err == nil {
		t.Error("a text notice in place of the list must be an error")
	}
	for _, c := range cases {
		got, err := ParseEventList(json.RawMessage(c.body))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(got) != c.want {
			t.Errorf("%s: got %d events, want %d", c.name, len(got), c.want)
		}
	}
}

func TestKickoff(t *testing.T) {
	cases := []struct {
		e    Event
		want string
		ok   bool
	}{
		{Event{StrTimestamp: "2026-12-02T19:30:00"}, "2026-12-02T19:30:00Z", true},
		{Event{StrTimestamp: "2026-12-02T19:30:00+00:00"}, "2026-12-02T19:30:00Z", true},
		{Event{DateEvent: "2026-12-02", StrTime: "20:15:00"}, "2026-12-02T20:15:00Z", true},
		{Event{DateEvent: "2026-12-02"}, "", false},
		{Event{DateEvent: "2026-12-02", StrTime: "00:00:00"}, "", false},
		{Event{StrTimestamp: "2026-12-02T00:00:00"}, "", false},
		{Event{}, "", false},
	}
	for _, c := range cases {
		got, ok := Kickoff(c.e)
		if ok != c.ok || (ok && got.Format(time.RFC3339) != c.want) {
			t.Errorf("Kickoff(%+v) = %v %v, want %s %v", c.e, got, ok, c.want, c.ok)
		}
	}
}

func TestScoreAndStatus(t *testing.T) {
	if _, _, ok := Score(Event{IntHomeScore: sp("1")}); ok {
		t.Error("one-sided score must not count")
	}
	if h, a, ok := Score(Event{IntHomeScore: sp("2"), IntAwayScore: sp("0")}); !ok || h != "2" || a != "0" {
		t.Errorf("Score = %s %s %v", h, a, ok)
	}
	if Status(Event{}) != "" || Status(Event{StrStatus: sp(" FT ")}) != "FT" {
		t.Error("Status trimming or null handling wrong")
	}
}

func TestClassify(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	past := "2026-12-01T15:00:00"
	future := "2026-12-03T15:00:00"
	cases := []struct {
		name string
		e    Event
		want string
	}{
		{"finished with score", Event{StrStatus: sp("FT"), IntHomeScore: sp("1"), IntAwayScore: sp("0"), StrTimestamp: past}, StateFinal},
		{"finished without score", Event{StrStatus: sp("FT"), StrTimestamp: past}, StateNoScoreYet},
		{"cancel beats score", Event{StrStatus: sp("Match Cancelled"), IntHomeScore: sp("0"), IntAwayScore: sp("0")}, StateCancelled},
		{"postponed flag", Event{StrPostponed: "yes", StrTimestamp: past}, StatePostponed},
		{"abandoned", Event{StrStatus: sp("ABD"), StrTimestamp: past}, StateAbandoned},
		{"in play", Event{StrStatus: sp("2H"), StrTimestamp: past}, StateInPlay},
		{"future", Event{StrStatus: sp("NS"), StrTimestamp: future}, StateNotStarted},
		{"null status old score", Event{IntHomeScore: sp("4"), IntAwayScore: sp("1"), StrTimestamp: past}, StateFinal},
		{"past no score", Event{StrStatus: sp("NS"), StrTimestamp: past}, StateNoScoreYet},
		{"null status recent score", Event{IntHomeScore: sp("1"), IntAwayScore: sp("0"), StrTimestamp: "2026-12-02T11:30:00"}, StateUnconfirmed},
		{"null status score no kickoff", Event{IntHomeScore: sp("1"), IntAwayScore: sp("0")}, StateUnconfirmed},
		{"unknown status", Event{StrStatus: sp("SUSP"), IntHomeScore: sp("1"), IntAwayScore: sp("0"), StrTimestamp: past}, StateUnknown},
		{"aet is final", Event{StrStatus: sp("AET"), IntHomeScore: sp("2"), IntAwayScore: sp("1"), StrTimestamp: past}, StateFinal},
	}
	for _, c := range cases {
		if got := Classify(c.e, now); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestResultFor(t *testing.T) {
	e := Event{IDHomeTeam: "1", IDAwayTeam: "2", IntHomeScore: sp("3"), IntAwayScore: sp("1")}
	cases := map[string]string{"1": "W", "2": "L", "3": ""}
	for team, want := range cases {
		if got := ResultFor(e, team); got != want {
			t.Errorf("ResultFor(%s) = %q, want %q", team, got, want)
		}
	}
	draw := Event{IDHomeTeam: "1", IDAwayTeam: "2", IntHomeScore: sp("2"), IntAwayScore: sp("2")}
	if ResultFor(draw, "2") != "D" {
		t.Error("draw not detected")
	}
	if ResultFor(Event{IDHomeTeam: "1"}, "1") != "" {
		t.Error("no score must give empty result")
	}
}

func TestDiffEvents(t *testing.T) {
	was := Event{StrTimestamp: "2026-12-02T19:30:00", IDVenue: "1", StrVenue: "A", StrStatus: sp("NS"), StrPostponed: "no"}
	if got := DiffEvents(was, was); len(got) != 0 {
		t.Errorf("identical events gave changes: %+v", got)
	}
	now := was
	now.StrTimestamp = "2026-12-02T20:00:00"
	now.StrStatus = sp("Postponed")
	got := DiffEvents(was, now)
	if len(got) != 2 || got[0].Field != "kickoff" || got[1].Field != "status" {
		t.Errorf("DiffEvents = %+v", got)
	}
}

func TestParseTeamList(t *testing.T) {
	teams, raws, err := ParseTeamList(json.RawMessage(`{"teams":[{"idTeam":"133604","strTeam":"Arsenal"}]}`))
	if err != nil || len(teams) != 1 || len(raws) != 1 || teams[0].StrTeam != "Arsenal" {
		t.Fatalf("ParseTeamList = %+v %v", teams, err)
	}
	teams, _, err = ParseTeamList(json.RawMessage(`{"teams":null}`))
	if err != nil || len(teams) != 0 {
		t.Fatalf("null teams = %+v %v", teams, err)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"Arsenal FC":          "arsenal",
		"Atlético Madrid":     "atletico madrid",
		"Brighton & Hove":     "brighton hove",
		"  The  Club  ":       "the club",
		"Paris Saint-Germain": "paris saint germain",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMatchTeams(t *testing.T) {
	teams := []Team{
		{IDTeam: "133604", StrTeam: "Arsenal", StrTeamAlternate: "Arsenal Football Club, AFC, Arsenal FC", StrTeamShort: "ARS", StrSport: "Soccer", StrCountry: "England"},
		{IDTeam: "135573", StrTeam: "Arsenal Tula", StrSport: "Soccer", StrCountry: "Russia"},
		{IDTeam: "133616", StrTeam: "Tottenham Hotspur", StrTeamAlternate: "Spurs", StrTeamShort: "TOT", StrSport: "Soccer", StrCountry: "England"},
		{IDTeam: "134880", StrTeam: "Los Angeles Lakers", StrSport: "Basketball", StrCountry: "USA"},
	}
	cases := []struct {
		name, q, sport, country string
		wantFirst, wantReason   string
		wantCount               int
	}{
		{"exact beats prefix", "Arsenal", "", "", "133604", ReasonExact, 2},
		{"country filter", "Arsenal", "Soccer", "Russia", "135573", ReasonPrefix, 1},
		{"sport filter excludes", "Arsenal", "Basketball", "", "", "", 0},
		{"alternate", "Spurs", "", "", "133616", ReasonAlternate, 1},
		{"short", "TOT", "", "", "133616", ReasonShort, 1},
		{"contains", "Lakers", "Basketball", "", "134880", ReasonContains, 1},
		{"no fuzzy", "Arsnal", "", "", "", "", 0},
		{"no reverse prefix", "Tottenham Hotspur Women", "", "", "", "", 0},
	}
	for _, c := range cases {
		got := MatchTeams(c.q, teams, c.sport, c.country)
		if len(got) != c.wantCount {
			t.Errorf("%s: got %d matches, want %d (%+v)", c.name, len(got), c.wantCount, got)
			continue
		}
		if c.wantCount > 0 && (got[0].Team.IDTeam != c.wantFirst || got[0].Reason != c.wantReason) {
			t.Errorf("%s: first = %s/%s, want %s/%s", c.name, got[0].Team.IDTeam, got[0].Reason, c.wantFirst, c.wantReason)
		}
	}
}

func TestConfidentAndAmbiguous(t *testing.T) {
	a := Match{Team: Team{IDTeam: "1"}, Score: 1.0}
	b := Match{Team: Team{IDTeam: "2"}, Score: 0.9}
	weak := Match{Team: Team{IDTeam: "3"}, Score: 0.6}
	if !Confident([]Match{a, weak}) || Ambiguous([]Match{a, weak}) {
		t.Error("one strong match must be confident and not ambiguous")
	}
	if Confident([]Match{a, b}) || !Ambiguous([]Match{a, b}) {
		t.Error("two strong matches must be ambiguous")
	}
	if Confident([]Match{weak}) {
		t.Error("a prefix match alone must not be confident")
	}
}

func TestAfterExtraTime(t *testing.T) {
	if !AfterExtraTime(Event{StrStatus: sp("PEN")}) || AfterExtraTime(Event{StrStatus: sp("FT")}) {
		t.Error("AfterExtraTime wrong")
	}
}
