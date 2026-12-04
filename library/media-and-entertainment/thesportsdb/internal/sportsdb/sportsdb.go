// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

// Package sportsdb holds the TheSportsDB-specific logic behind the hand-written
// commands: reading events and teams from API responses, labelling an event's
// state, matching team names and finding changes between two copies of an event.
package sportsdb

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Event is the subset of a TheSportsDB event the commands use.
// TheSportsDB sends numbers as strings and uses null for missing values.
type Event struct {
	IDEvent      string  `json:"idEvent"`
	StrEvent     string  `json:"strEvent"`
	StrSport     string  `json:"strSport"`
	IDLeague     string  `json:"idLeague"`
	StrLeague    string  `json:"strLeague"`
	StrSeason    string  `json:"strSeason"`
	IDHomeTeam   string  `json:"idHomeTeam"`
	IDAwayTeam   string  `json:"idAwayTeam"`
	StrHomeTeam  string  `json:"strHomeTeam"`
	StrAwayTeam  string  `json:"strAwayTeam"`
	IntHomeScore *string `json:"intHomeScore"`
	IntAwayScore *string `json:"intAwayScore"`
	DateEvent    string  `json:"dateEvent"`
	StrTime      string  `json:"strTime"`
	StrTimestamp string  `json:"strTimestamp"`
	StrStatus    *string `json:"strStatus"`
	StrPostponed string  `json:"strPostponed"`
	IDVenue      string  `json:"idVenue"`
	StrVenue     string  `json:"strVenue"`
	StrVideo     string  `json:"strVideo"`
}

// RawEvent keeps the parsed event next to the API's full JSON for it.
type RawEvent struct {
	Event Event
	Raw   json.RawMessage
}

// ParseEventList reads the event array from a TheSportsDB response.
// The array sits under one of several keys depending on the endpoint
// ("events" for most, "results" for a team's last events). A null array
// means no events and returns an empty slice.
func ParseEventList(data json.RawMessage) ([]RawEvent, error) {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, fmt.Errorf("decoding events response: %w", err)
	}
	out := make([]RawEvent, 0)
	for _, key := range []string{"events", "results", "event"} {
		arr, ok := body[key]
		if !ok || string(arr) == "null" {
			continue
		}
		var items []json.RawMessage
		if err := json.Unmarshal(arr, &items); err != nil {
			// A text notice or other value in place of the list must not read as "no events".
			return nil, fmt.Errorf("TheSportsDB sent %s instead of an event list under %q", truncate(string(arr), 120), key)
		}
		for _, item := range items {
			var e Event
			if err := json.Unmarshal(item, &e); err != nil {
				return nil, fmt.Errorf("decoding event: %w", err)
			}
			if e.IDEvent == "" {
				continue
			}
			out = append(out, RawEvent{Event: e, Raw: item})
		}
	}
	return out, nil
}

// Kickoff returns the event's start time in UTC.
// strTimestamp is UTC without a zone; dateEvent plus strTime is the fallback.
// TheSportsDB writes 00:00:00 (or no time) while a kickoff is still to be
// decided, so a midnight or missing time counts as unknown: a guessed kickoff
// could make a running game look finished.
func Kickoff(e Event) (time.Time, bool) {
	ts := strings.TrimSpace(e.StrTimestamp)
	if ts != "" {
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
			if t, err := time.Parse(layout, ts); err == nil {
				t = t.UTC()
				if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
					return time.Time{}, false
				}
				return t, true
			}
		}
	}
	clock := strings.TrimSpace(e.StrTime)
	if e.DateEvent == "" || clock == "" || strings.HasPrefix(clock, "00:00") {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02 15:04:05Z07:00", "2006-01-02 15:04Z07:00"} {
		if t, err := time.Parse(layout, e.DateEvent+" "+clock); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// Score returns the home and away scores and whether both are set.
func Score(e Event) (string, string, bool) {
	if e.IntHomeScore == nil || e.IntAwayScore == nil {
		return "", "", false
	}
	h, a := strings.TrimSpace(*e.IntHomeScore), strings.TrimSpace(*e.IntAwayScore)
	if h == "" || a == "" {
		return "", "", false
	}
	return h, a, true
}

// Status returns the raw status text, or "" when the API sent null.
func Status(e Event) string {
	if e.StrStatus == nil {
		return ""
	}
	return strings.TrimSpace(*e.StrStatus)
}

// States an event can be in, as reported by Classify.
const (
	StateFinal      = "final"
	StateNoScoreYet = "no_score_yet"
	StatePostponed  = "postponed"
	StateCancelled  = "cancelled"
	StateAbandoned  = "abandoned"
	StateInPlay     = "in_play"
	StateNotStarted = "not_started"
	// StateUnconfirmed is a game with a score but no status that may still be running.
	StateUnconfirmed = "unconfirmed"
	// StateUnknown is a status text this package does not recognise.
	StateUnknown = "unknown"
)

// FinalAfter is how long after kickoff a scored game with no status counts as
// final. TheSportsDB leaves the status null on many older events.
const FinalAfter = 4 * time.Hour

// notStartedStatuses are status texts that mean the event has not begun.
var notStartedStatuses = map[string]bool{
	"ns": true, "not started": true, "tbd": true, "scheduled": true,
}

// finishedStatuses are status texts that mean the event has ended normally.
var finishedStatuses = map[string]bool{
	"ft": true, "aet": true, "pen": true, "match finished": true, "finished": true,
	"aot": true, "after over time": true, "after extra time": true, "after penalties": true,
	"ended": true, "final": true,
}

// extraTimeStatuses are finished statuses whose score includes extra time or penalties.
var extraTimeStatuses = map[string]bool{
	"aet": true, "pen": true, "aot": true, "after over time": true, "after extra time": true, "after penalties": true,
}

// AfterExtraTime reports whether the event's final score includes extra time
// or penalties, so it is not the regulation-time result.
func AfterExtraTime(e Event) bool {
	return extraTimeStatuses[strings.ToLower(Status(e))]
}

// inPlayStatuses are status texts that mean the event is running now.
var inPlayStatuses = map[string]bool{
	"1h": true, "2h": true, "ht": true, "et": true, "bt": true, "p": true, "live": true,
	"q1": true, "q2": true, "q3": true, "q4": true, "ot": true, "in progress": true,
	"first half": true, "second half": true, "half time": true,
}

// Classify labels an event's state at time now.
// The status text wins over the score: a cancelled match never counts as final.
// A scored game with no status counts as final only when its kickoff is known
// and at least FinalAfter ago; otherwise it is unconfirmed. Status texts this
// package does not know give StateUnknown, never final.
func Classify(e Event, now time.Time) string {
	st := strings.ToLower(Status(e))
	switch {
	case strings.Contains(st, "cancel") || st == "canc":
		return StateCancelled
	case strings.Contains(st, "abandon") || st == "abd":
		return StateAbandoned
	case strings.Contains(st, "postpone") || st == "pst" || st == "postp" || strings.EqualFold(e.StrPostponed, "yes"):
		return StatePostponed
	}
	_, _, scored := Score(e)
	kickoff, known := Kickoff(e)
	switch {
	case finishedStatuses[st]:
		if scored {
			return StateFinal
		}
		return StateNoScoreYet
	case inPlayStatuses[st]:
		return StateInPlay
	case st == "":
		switch {
		case known && kickoff.After(now):
			return StateNotStarted
		case scored && known && !kickoff.After(now.Add(-FinalAfter)):
			return StateFinal
		case scored:
			return StateUnconfirmed
		case known:
			return StateNoScoreYet
		default:
			return StateUnknown
		}
	case notStartedStatuses[st]:
		if known && !kickoff.After(now) {
			return StateNoScoreYet
		}
		return StateNotStarted
	default:
		return StateUnknown
	}
}

// ResultFor returns W, D or L for the team, or "" when the event has no score
// or the team did not play in it.
func ResultFor(e Event, teamID string) string {
	h, a, ok := Score(e)
	if !ok || teamID == "" {
		return ""
	}
	var hs, as int
	if _, err := fmt.Sscan(h, &hs); err != nil {
		return ""
	}
	if _, err := fmt.Sscan(a, &as); err != nil {
		return ""
	}
	var mine, theirs int
	switch teamID {
	case e.IDHomeTeam:
		mine, theirs = hs, as
	case e.IDAwayTeam:
		mine, theirs = as, hs
	default:
		return ""
	}
	switch {
	case mine > theirs:
		return "W"
	case mine < theirs:
		return "L"
	default:
		return "D"
	}
}

// Change is one field that differs between the stored and the live copy of an event.
type Change struct {
	Field string `json:"field"`
	Was   string `json:"was"`
	Now   string `json:"now"`
}

// DiffEvents lists the schedule fields that differ between two copies of an event:
// kickoff, venue, status and the postponed flag.
func DiffEvents(was, now Event) []Change {
	changes := make([]Change, 0)
	add := func(field, a, b string) {
		if strings.TrimSpace(a) != strings.TrimSpace(b) {
			changes = append(changes, Change{Field: field, Was: a, Now: b})
		}
	}
	wk, wok := Kickoff(was)
	nk, nok := Kickoff(now)
	switch {
	case wok && nok:
		if !wk.Equal(nk) {
			changes = append(changes, Change{Field: "kickoff", Was: wk.Format(time.RFC3339), Now: nk.Format(time.RFC3339)})
		}
	case wok != nok:
		add("kickoff", was.StrTimestamp, now.StrTimestamp)
	}
	add("date", was.DateEvent, now.DateEvent)
	add("time", was.StrTime, now.StrTime)
	add("venue", was.IDVenue+" "+was.StrVenue, now.IDVenue+" "+now.StrVenue)
	add("status", Status(was), Status(now))
	add("postponed", was.StrPostponed, now.StrPostponed)
	return changes
}

// Team is the subset of a TheSportsDB team the resolver uses.
type Team struct {
	IDTeam           string `json:"idTeam"`
	StrTeam          string `json:"strTeam"`
	StrTeamAlternate string `json:"strTeamAlternate"`
	StrTeamShort     string `json:"strTeamShort"`
	StrSport         string `json:"strSport"`
	StrLeague        string `json:"strLeague"`
	IDLeague         string `json:"idLeague"`
	StrCountry       string `json:"strCountry"`
	StrGender        string `json:"strGender"`
}

// ParseTeamList reads the "teams" array from a TheSportsDB response.
func ParseTeamList(data json.RawMessage) ([]Team, []json.RawMessage, error) {
	var body struct {
		Teams json.RawMessage `json:"teams"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, nil, fmt.Errorf("decoding teams response: %w", err)
	}
	teams := make([]Team, 0)
	raws := make([]json.RawMessage, 0)
	if len(body.Teams) == 0 || string(body.Teams) == "null" {
		return teams, raws, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(body.Teams, &items); err != nil {
		return nil, nil, fmt.Errorf("TheSportsDB sent %s instead of a team list", truncate(string(body.Teams), 120))
	}
	for _, item := range items {
		var t Team
		if err := json.Unmarshal(item, &t); err != nil {
			return nil, nil, fmt.Errorf("decoding team: %w", err)
		}
		if t.IDTeam == "" {
			continue
		}
		teams = append(teams, t)
		raws = append(raws, item)
	}
	return teams, raws, nil
}

// Normalize folds a name for matching: lower case, accents removed,
// punctuation dropped, common club words ("FC", "AFC", "CF") removed.
func Normalize(name string) string {
	decomposed := norm.NFD.String(strings.ToLower(name))
	var b strings.Builder
	for _, r := range decomposed {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	words := strings.Fields(b.String())
	kept := words[:0]
	for _, w := range words {
		switch w {
		case "fc", "afc", "cf", "sc", "the", "club", "football":
			continue
		}
		kept = append(kept, w)
	}
	if len(kept) == 0 {
		return strings.Join(words, " ")
	}
	return strings.Join(kept, " ")
}

// Match is one candidate team for a name, with why it matched.
type Match struct {
	Team   Team    `json:"team"`
	Reason string  `json:"reason"`
	Score  float64 `json:"score"`
}

// Match reasons, best first.
const (
	ReasonExact     = "exact"
	ReasonAlternate = "alternate_name"
	ReasonShort     = "short_name"
	ReasonPrefix    = "prefix"
	ReasonContains  = "contains"
)

// MatchTeams ranks teams for a name. sport and country filter exactly
// (ignoring case) when not empty. Only exact, alternate, short-name, prefix and
// contains matches are returned: no fuzzy guessing, because a wrong ID is worse
// than no ID.
func MatchTeams(name string, teams []Team, sport, country string) []Match {
	q := Normalize(name)
	out := make([]Match, 0)
	if q == "" {
		return out
	}
	seen := map[string]bool{}
	for _, t := range teams {
		if seen[t.IDTeam] {
			continue
		}
		if sport != "" && !strings.EqualFold(t.StrSport, sport) {
			continue
		}
		if country != "" && !strings.EqualFold(t.StrCountry, country) {
			continue
		}
		reason, score := scoreTeam(q, t)
		if reason == "" {
			continue
		}
		seen[t.IDTeam] = true
		out = append(out, Match{Team: t, Reason: reason, Score: score})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Team.StrTeam < out[j].Team.StrTeam
	})
	return out
}

func scoreTeam(q string, t Team) (string, float64) {
	main := Normalize(t.StrTeam)
	if main == q {
		return ReasonExact, 1.0
	}
	for _, alt := range strings.Split(t.StrTeamAlternate, ",") {
		if a := Normalize(alt); a != "" && a == q {
			return ReasonAlternate, 0.9
		}
	}
	if s := Normalize(t.StrTeamShort); s != "" && s == q {
		return ReasonShort, 0.8
	}
	// Only "query is the start of the team name". The reverse ("Celtic B" matching
	// "Celtic") would give a senior team for a reserve or women's side.
	if strings.HasPrefix(main, q+" ") {
		return ReasonPrefix, 0.6
	}
	if len(q) >= 4 && strings.Contains(" "+main+" ", " "+q+" ") {
		return ReasonContains, 0.4
	}
	return "", 0
}

// Confident reports whether a match list has exactly one strong match
// (exact, alternate or short name), so its ID can be used without review.
func Confident(matches []Match) bool {
	strong := 0
	for _, m := range matches {
		if m.Score >= 0.8 {
			strong++
		}
	}
	return strong == 1 && matches[0].Score >= 0.8
}

// Ambiguous reports whether two or more matches are strong.
func Ambiguous(matches []Match) bool {
	strong := 0
	for _, m := range matches {
		if m.Score >= 0.8 {
			strong++
		}
	}
	return strong > 1 || (strong == 0 && len(matches) > 1 && matches[0].Score == matches[1].Score)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
