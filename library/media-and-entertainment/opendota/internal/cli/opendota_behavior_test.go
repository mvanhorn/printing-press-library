// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Fixture-based behavior tests for the OpenDota novel commands.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/opendota/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/opendota/internal/store"
)

const fixtureHeroes = `[
 {"id":1,"name":"npc_dota_hero_antimage","localized_name":"Anti-Mage"},
 {"id":2,"name":"npc_dota_hero_axe","localized_name":"Axe"},
 {"id":3,"name":"npc_dota_hero_bane","localized_name":"Bane"},
 {"id":14,"name":"npc_dota_hero_pudge","localized_name":"Pudge"}]`

const fixtureHeroStats = `[
 {"id":1,"localized_name":"Anti-Mage","5_pick":1000,"5_win":550,"pro_pick":10,"pro_win":7,"pro_ban":30},
 {"id":2,"localized_name":"Axe","5_pick":500,"5_win":240,"pro_pick":4,"pro_win":1,"pro_ban":2},
 {"id":3,"localized_name":"Bane","5_pick":50,"5_win":40,"pro_pick":0,"pro_win":0,"pro_ban":0},
 {"id":14,"localized_name":"Pudge","5_pick":2000,"5_win":1000,"pro_pick":2,"pro_win":1,"pro_ban":0}]`

// fixtureServer serves path -> JSON body; any other path is a 404.
func fixtureServer(t *testing.T, routes map[string]string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path]
		if !ok {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("OPENDOTA_BASE_URL", srv.URL)
}

// seedStore writes resource rows into the isolated local mirror.
func seedStore(t *testing.T, resourceType, idField, rowsJSON string) {
	t.Helper()
	path := defaultDBPath("opendota-pp-cli")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var rows []map[string]any
	if err := json.Unmarshal([]byte(rowsJSON), &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		data, _ := json.Marshal(r)
		id, _ := json.Marshal(r[idField])
		if _, err := db.DB().Exec(`INSERT INTO resources (id, resource_type, data) VALUES (?, ?, ?)`, string(id), resourceType, string(data)); err != nil {
			t.Fatal(err)
		}
	}
}

// runNovel executes the CLI with --json and decodes the result object.
func runNovel(t *testing.T, args ...string) (map[string]any, int) {
	t.Helper()
	cmd := RootCmd()
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs(append(args, "--json"))
	err := cmd.Execute()
	code := 0
	if err != nil {
		code = ExitCode(err)
		return nil, code
	}
	var v map[string]any
	if jerr := json.Unmarshal(out.Bytes(), &v); jerr != nil {
		t.Fatalf("%v: output is not a JSON object: %v\n%s\nstderr: %s", args, jerr, out.String(), errb.String())
	}
	if inner, ok := v["results"].(map[string]any); ok {
		v = inner
	}
	return v, code
}

func list(v map[string]any, key string) []map[string]any {
	raw, _ := v[key].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, r := range raw {
		if m, ok := r.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func TestMetaRanksBracketByWinRateWithFloor(t *testing.T) {
	testenv.Isolate(t)
	seedStore(t, "hero-stats", "id", fixtureHeroStats)
	v, code := runNovel(t, "meta", "--bracket", "5", "--min-picks", "100")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	heroes := list(v, "heroes")
	if len(heroes) != 3 {
		t.Fatalf("want 3 heroes over the 100-pick floor (Bane excluded), got %v", heroes)
	}
	if heroes[0]["hero"] != "Anti-Mage" || heroes[0]["win_rate"] != 0.55 {
		t.Fatalf("top hero = %v, want Anti-Mage at 0.55", heroes[0])
	}
	for _, h := range heroes {
		if h["hero"] == "Bane" {
			t.Fatalf("Bane is under the floor but was listed")
		}
	}
	pro, _ := runNovel(t, "meta", "--pro", "--sort", "contests")
	ph := list(pro, "heroes")
	if len(ph) == 0 || ph[0]["hero"] != "Anti-Mage" || ph[0]["contests"] != float64(40) {
		t.Fatalf("pro contests ranking = %v, want Anti-Mage with 40 contests first", ph)
	}
	if _, code := runNovel(t, "meta", "--sort", "contests"); code != 2 {
		t.Fatalf("--sort contests without --pro exit = %d, want 2", code)
	}
}

const fixtureProMatches = `[
 {"match_id":105,"start_time":1764900000,"radiant_name":"Team Spirit","radiant_team_id":7119388,"dire_name":"Team Liquid","dire_team_id":2163,"radiant_win":true,"radiant_score":30,"dire_score":12,"league_name":"DreamLeague"},
 {"match_id":104,"start_time":1764800000,"radiant_name":"Team Falcons","radiant_team_id":9247354,"dire_name":"Team Spirit","dire_team_id":7119388,"radiant_win":true,"radiant_score":25,"dire_score":20,"league_name":"DreamLeague"},
 {"match_id":103,"start_time":1764700000,"radiant_name":"Team Liquid","radiant_team_id":2163,"dire_name":"Team Spirit","dire_team_id":7119388,"radiant_win":true,"radiant_score":28,"dire_score":22,"league_name":"PGL Wallachia"},
 {"match_id":102,"start_time":1764600000,"radiant_name":"OG","radiant_team_id":2586976,"dire_name":"Team Falcons","dire_team_id":9247354,"radiant_win":false,"radiant_score":10,"dire_score":31,"league_name":"PGL Wallachia"}]`

func TestTeamFormResultsFiltersAndAmbiguity(t *testing.T) {
	testenv.Isolate(t)
	seedStore(t, "pro-matches", "match_id", fixtureProMatches)

	v, code := runNovel(t, "team-form", "Team Spirit")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if v["wins"] != float64(1) || v["losses"] != float64(2) || v["streak"] != "1 W" {
		t.Fatalf("Team Spirit form = %v-%v streak %v, want 1-2 streak 1 W", v["wins"], v["losses"], v["streak"])
	}
	m := list(v, "matches")
	if len(m) != 3 || m[0]["match_id"] != float64(105) || m[0]["score"] != "30-12" || m[1]["side"] != "dire" || m[1]["result"] != "loss" {
		t.Fatalf("matches = %v", m)
	}

	vs, _ := runNovel(t, "team-form", "Team Spirit", "--vs", "liquid")
	if got := list(vs, "matches"); len(got) != 2 || vs["wins"] != float64(1) || vs["losses"] != float64(1) {
		t.Fatalf("--vs liquid = %v", vs)
	}
	lg, _ := runNovel(t, "team-form", "7119388", "--league", "wallachia")
	if got := list(lg, "matches"); len(got) != 1 || got[0]["match_id"] != float64(103) {
		t.Fatalf("numeric id with --league = %v", lg)
	}
	if _, code := runNovel(t, "team-form", "team"); code != 2 {
		t.Fatalf("ambiguous fragment exit = %d, want 2", code)
	}
	if _, code := runNovel(t, "team-form", "Nonexistent Squad"); code != 3 {
		t.Fatalf("unknown team exit = %d, want 3", code)
	}
	if _, code := runNovel(t, "team-form", "999"); code != 3 {
		t.Fatalf("numeric id must not substring-match names; exit = %d, want 3", code)
	}
}

func draftRoutes(axeMatchups string) map[string]string {
	r := map[string]string{
		"/heroes": fixtureHeroes,
		// wins are the enemy's wins against each candidate.
		"/heroes/14/matchups": `[{"hero_id":1,"games_played":100,"wins":40},{"hero_id":3,"games_played":100,"wins":55},{"hero_id":2,"games_played":5,"wins":1}]`,
	}
	if axeMatchups != "" {
		r["/heroes/2/matchups"] = axeMatchups
	}
	return r
}

func TestDraftRanksAgainstLineupAndReportsPartialFailures(t *testing.T) {
	testenv.Isolate(t)
	fixtureServer(t, draftRoutes(`[{"hero_id":1,"games_played":100,"wins":50},{"hero_id":3,"games_played":100,"wins":30},{"hero_id":14,"games_played":100,"wins":50}]`))
	v, code := runNovel(t, "draft", "--enemy", "pudge,axe")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	picks := list(v, "picks")
	if len(picks) != 2 || picks[0]["hero"] != "Bane" || picks[0]["avg_advantage"] != 0.075 || picks[1]["hero"] != "Anti-Mage" || picks[1]["avg_advantage"] != 0.05 {
		t.Fatalf("picks = %v, want Bane (+0.075) then Anti-Mage (+0.05)", picks)
	}

	// Duplicate aliases fetch once; a missing matchup feed is reported, not hidden.
	testenv.Isolate(t)
	fixtureServer(t, draftRoutes(""))
	v, code = runNovel(t, "draft", "--enemy", "pudge,axe,npc_dota_hero_pudge")
	if code != 0 {
		t.Fatalf("partial failure exit %d", code)
	}
	if f := list(v, "fetch_failures"); len(f) != 1 || f[0]["enemy"] != "Axe" {
		t.Fatalf("fetch_failures = %v, want one for Axe", f)
	}
	if picks := list(v, "picks"); len(picks) == 0 || picks[0]["hero"] != "Anti-Mage" {
		t.Fatalf("with only Pudge covered, Anti-Mage (+0.10) should lead: %v", picks)
	}
	if _, code := runNovel(t, "draft", "--dry-run"); code != 2 {
		t.Fatalf("draft --dry-run without --enemy exit = %d, want 2", code)
	}
}

func TestMatchesSummarySidesAndWinner(t *testing.T) {
	testenv.Isolate(t)
	fixtureServer(t, map[string]string{
		"/heroes": fixtureHeroes,
		"/matches/123": `{"match_id":123,"radiant_win":false,"radiant_score":11,"dire_score":33,"duration":1985,"start_time":1764900000,
 "radiant_team":{"name":"Team Liquid"},"dire_team":{"name":"Team Spirit"},"league":{"name":"DreamLeague"},
 "players":[{"player_slot":0,"personaname":"r1","hero_id":1,"kills":2,"deaths":7,"assists":3,"gold_per_min":400},
            {"player_slot":128,"name":"d1","hero_id":14,"kills":9,"deaths":1,"assists":12,"net_worth":20000}]}`,
	})
	v, code := runNovel(t, "matches", "summary", "123")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if v["winner"] != "dire" || v["radiant_name"] != "Team Liquid" || v["dire_score"] != float64(33) || v["duration"] != "33:05" {
		t.Fatalf("summary = %v", v)
	}
	p := list(v, "players")
	if len(p) != 2 || p[0]["side"] != "radiant" || p[0]["hero"] != "Anti-Mage" || p[1]["side"] != "dire" || p[1]["name"] != "d1" || p[1]["hero"] != "Pudge" {
		t.Fatalf("players = %v", p)
	}
	if _, code := runNovel(t, "matches", "summary", "999"); code != 3 {
		t.Fatalf("missing match exit = %d, want 3", code)
	}
	if _, code := runNovel(t, "matches", "summary", "abc", "--dry-run"); code != 2 {
		t.Fatalf("invalid id dry-run exit = %d, want 2", code)
	}
}

func TestWhoisAndPoolCombinePlayerData(t *testing.T) {
	testenv.Isolate(t)
	fixtureServer(t, map[string]string{
		"/heroes":                   fixtureHeroes,
		"/heroStats":                fixtureHeroStats,
		"/players/87":               `{"profile":{"personaname":"tester"},"rank_tier":54,"computed_mmr":3200}`,
		"/players/87/wl":            `{"win":60,"lose":40}`,
		"/players/87/heroes":        `[{"hero_id":2,"games":10,"win":3},{"hero_id":1,"games":40,"win":28},{"hero_id":3,"games":2,"win":2}]`,
		"/players/87/recentMatches": `[{"match_id":9,"hero_id":14,"player_slot":130,"radiant_win":false,"kills":5,"deaths":2,"assists":7,"duration":2400,"start_time":1764900000,"game_mode":22}]`,
	})
	w, code := runNovel(t, "whois", "87")
	if code != 0 {
		t.Fatalf("whois exit %d", code)
	}
	if w["name"] != "tester" || w["rank"] != "Legend 4" || w["win_rate"] != 0.6 {
		t.Fatalf("whois = %v", w)
	}
	if th := list(w, "top_heroes"); len(th) == 0 || th[0]["hero"] != "Anti-Mage" {
		t.Fatalf("top heroes = %v, want Anti-Mage first (most games)", th)
	}
	if rm := list(w, "recent_matches"); len(rm) != 1 || rm[0]["result"] != "win" || rm[0]["kda"] != "5/2/7" || rm[0]["game_mode"] == "" {
		t.Fatalf("recent matches = %v (dire slot with dire win should be a win)", rm)
	}

	p, code := runNovel(t, "pool", "87", "--bracket", "5", "--min-games", "5", "--sort", "delta")
	if code != 0 {
		t.Fatalf("pool exit %d", code)
	}
	heroes := list(p, "heroes")
	if len(heroes) != 2 || heroes[0]["hero"] != "Anti-Mage" || heroes[0]["delta"] != 0.15 || heroes[1]["hero"] != "Axe" || heroes[1]["delta"] != -0.18 {
		t.Fatalf("pool = %v, want Anti-Mage +0.15 then Axe -0.18 (Bane under --min-games)", heroes)
	}
	if _, code := runNovel(t, "pool", "87", "--bracket", "9", "--dry-run"); code != 2 {
		t.Fatalf("pool bad bracket dry-run exit = %d, want 2", code)
	}
}

func runNovelRaw(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	cmd := RootCmd()
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs(args)
	err := cmd.Execute()
	code := 0
	if err != nil {
		code = ExitCode(err)
	}
	return out.String(), errb.String(), code
}

func TestTeamFormUnknownResultsExcludedFromWinsLossesAndStreak(t *testing.T) {
	testenv.Isolate(t)
	// Match 205: null radiant_win (newest) -> unknown
	// Match 204: Spirit Radiant, radiant_win true -> win
	// Match 203: Spirit Dire, radiant_win null -> unknown (must not count as Dire win!)
	// Match 202: Spirit Dire, radiant_win false -> win
	// Match 201: Spirit Radiant, radiant_win false -> loss
	seedStore(t, "pro-matches", "match_id", `[
 {"match_id":205,"start_time":1765000000,"radiant_name":"Team Spirit","radiant_team_id":7119388,"dire_name":"Team Liquid","dire_team_id":2163,"radiant_win":null,"radiant_score":10,"dire_score":10,"league_name":"DreamLeague"},
 {"match_id":204,"start_time":1764900000,"radiant_name":"Team Spirit","radiant_team_id":7119388,"dire_name":"Team Liquid","dire_team_id":2163,"radiant_win":true,"radiant_score":30,"dire_score":12,"league_name":"DreamLeague"},
 {"match_id":203,"start_time":1764800000,"radiant_name":"Team Liquid","radiant_team_id":2163,"dire_name":"Team Spirit","dire_team_id":7119388,"radiant_win":null,"radiant_score":15,"dire_score":15,"league_name":"DreamLeague"},
 {"match_id":202,"start_time":1764700000,"radiant_name":"Team Liquid","radiant_team_id":2163,"dire_name":"Team Spirit","dire_team_id":7119388,"radiant_win":false,"radiant_score":14,"dire_score":29,"league_name":"DreamLeague"},
 {"match_id":201,"start_time":1764600000,"radiant_name":"Team Spirit","radiant_team_id":7119388,"dire_name":"Team Liquid","dire_team_id":2163,"radiant_win":false,"radiant_score":11,"dire_score":27,"league_name":"DreamLeague"}]`)

	v, code := runNovel(t, "team-form", "Team Spirit")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if v["wins"] != float64(2) || v["losses"] != float64(1) || v["unknown"] != float64(2) || v["streak"] != "2 W" {
		t.Fatalf("form = wins:%v losses:%v unknown:%v streak:%v, want 2-1 (2 unknown) streak 2 W", v["wins"], v["losses"], v["unknown"], v["streak"])
	}
	matches := list(v, "matches")
	if len(matches) != 5 || matches[0]["result"] != "unknown" || matches[1]["result"] != "win" || matches[2]["result"] != "unknown" || matches[3]["result"] != "win" || matches[4]["result"] != "loss" {
		t.Fatalf("match results = %v", matches)
	}

	// All-unknown window produces empty streak and human output shows unknown count + streak none.
	testenv.Isolate(t)
	seedStore(t, "pro-matches", "match_id", `[
 {"match_id":301,"start_time":1765000000,"radiant_name":"Team Liquid","radiant_team_id":2163,"dire_name":"Team Spirit","dire_team_id":7119388,"radiant_win":null,"radiant_score":0,"dire_score":0,"league_name":"DreamLeague"}]`)
	v, code = runNovel(t, "team-form", "Team Spirit")
	if code != 0 {
		t.Fatalf("all-unknown exit %d", code)
	}
	if v["wins"] != float64(0) || v["losses"] != float64(0) || v["unknown"] != float64(1) || v["streak"] != "" {
		t.Fatalf("all-unknown form = %v, want 0-0 unknown=1 streak=''", v)
	}
	out, _, code := runNovelRaw(t, "team-form", "Team Spirit", "--human-friendly")
	if code != 0 {
		t.Fatalf("human all-unknown exit %d", code)
	}
	if !strings.Contains(out, "0-0 (1 unknown)") || !strings.Contains(out, "streak none") {
		t.Fatalf("human output missing unknown/streak none: %s", out)
	}
}

func TestTeamFormVsResolutionAmbiguityAndNumericLeague(t *testing.T) {
	testenv.Isolate(t)
	seedStore(t, "pro-matches", "match_id", `[
 {"match_id":405,"start_time":1765000000,"radiant_name":"Team Spirit","radiant_team_id":7119388,"dire_name":"Team Liquid","dire_team_id":2163,"radiant_win":true,"radiant_score":30,"dire_score":12,"league_name":"DreamLeague Season 25"},
 {"match_id":404,"start_time":1764900000,"radiant_name":"Team Spirit","radiant_team_id":7119388,"dire_name":"Team Liquid Academy","dire_team_id":888888,"radiant_win":false,"radiant_score":15,"dire_score":28,"league_name":"DreamLeague Season 25"},
 {"match_id":403,"start_time":1764800000,"radiant_name":"Team Falcons","radiant_team_id":9247354,"dire_name":"Team Spirit","dire_team_id":7119388,"radiant_win":true,"radiant_score":25,"dire_score":20,"league_name":"PGL Wallachia"},
 {"match_id":402,"start_time":1764700000,"radiant_name":"Alpha Stack","radiant_team_id":0,"dire_name":"Alpha Mix","dire_team_id":0,"radiant_win":true,"radiant_score":20,"dire_score":10,"league_name":"Open Qualifier"}]`)

	// Ambiguous --vs fragment must be rejected rather than blending multiple opponents.
	if _, code := runNovel(t, "team-form", "Team Spirit", "--vs", "team"); code != 2 {
		t.Fatalf("ambiguous --vs team exit = %d, want 2", code)
	}
	if _, code := runNovel(t, "team-form", "Team Spirit", "--vs", "liquid"); code != 2 {
		t.Fatalf("ambiguous --vs liquid (Liquid vs Liquid Academy) exit = %d, want 2", code)
	}
	// Exact opponent name must match only Team Liquid, not Team Liquid Academy.
	vsExact, code := runNovel(t, "team-form", "Team Spirit", "--vs", "Team Liquid")
	if code != 0 {
		t.Fatalf("exact --vs Team Liquid exit %d", code)
	}
	if got := list(vsExact, "matches"); len(got) != 1 || got[0]["match_id"] != float64(405) || vsExact["wins"] != float64(1) || vsExact["losses"] != float64(0) {
		t.Fatalf("exact --vs Team Liquid mixed opponents: %v", vsExact)
	}
	// Numeric opponent team id resolves cleanly.
	vsID, code := runNovel(t, "team-form", "Team Spirit", "--vs", "2163")
	if code != 0 {
		t.Fatalf("numeric --vs 2163 exit %d", code)
	}
	if got := list(vsID, "matches"); len(got) != 1 || got[0]["match_id"] != float64(405) || vsID["opponent"] != "Team Liquid" {
		t.Fatalf("numeric --vs 2163 = %v", vsID)
	}
	// Unknown opponent returns exit 3.
	if _, code := runNovel(t, "team-form", "Team Spirit", "--vs", "Nonexistent"); code != 3 {
		t.Fatalf("unknown --vs exit = %d, want 3", code)
	}
	// Two id-less teams matching the same fragment are still treated as ambiguous.
	if _, code := runNovel(t, "team-form", "alpha"); code != 2 {
		t.Fatalf("ambiguous id-less teams exit = %d, want 2", code)
	}
	// Numeric --league fragment matches season numbers in league names.
	lg, code := runNovel(t, "team-form", "Team Spirit", "--league", "25")
	if code != 0 {
		t.Fatalf("numeric --league 25 exit %d", code)
	}
	if got := list(lg, "matches"); len(got) != 2 {
		t.Fatalf("--league 25 matches = %v, want 2 DreamLeague Season 25 matches", got)
	}
}

func TestWhoisAndMatchesSummaryHandleNullRadiantWinAndPlayerSlot(t *testing.T) {
	testenv.Isolate(t)
	fixtureServer(t, map[string]string{
		"/heroes":            fixtureHeroes,
		"/players/87":        `{"profile":{"personaname":"tester"},"rank_tier":54,"computed_mmr":3200}`,
		"/players/87/wl":     `{"win":60,"lose":40}`,
		"/players/87/heroes": `[{"hero_id":1,"games":40,"win":28}]`,
		"/players/87/recentMatches": `[
 {"match_id":11,"hero_id":14,"player_slot":130,"radiant_win":null,"kills":5,"deaths":2,"assists":7,"duration":2400,"start_time":1764900000,"game_mode":22},
 {"match_id":12,"hero_id":1,"player_slot":null,"radiant_win":true,"kills":3,"deaths":1,"assists":4,"duration":1800,"start_time":1764800000,"game_mode":22}]`,
		"/matches/456": `{"match_id":456,"radiant_win":null,"radiant_score":11,"dire_score":12,"duration":1985,"start_time":1764900000,
 "radiant_team":{"name":"Team Liquid"},"dire_team":{"name":"Team Spirit"},
 "players":[{"player_slot":null,"personaname":"p0","hero_id":1,"kills":2,"deaths":1,"assists":3}]}`,
	})

	w, code := runNovel(t, "whois", "87")
	if code != 0 {
		t.Fatalf("whois exit %d", code)
	}
	rm := list(w, "recent_matches")
	if len(rm) != 2 || rm[0]["result"] != "unknown" || rm[1]["result"] != "unknown" {
		t.Fatalf("whois null radiant_win/player_slot should yield unknown results, got %v", rm)
	}

	s, code := runNovel(t, "matches", "summary", "456")
	if code != 0 {
		t.Fatalf("matches summary exit %d", code)
	}
	if s["winner"] != "unknown" {
		t.Fatalf("matches summary null radiant_win winner = %v, want unknown", s["winner"])
	}
	players := list(s, "players")
	if len(players) != 1 || players[0]["side"] != "unknown" {
		t.Fatalf("matches summary null player_slot side = %v, want unknown", players)
	}
	human, _, code := runNovelRaw(t, "matches", "summary", "456", "--human-friendly")
	if code != 0 {
		t.Fatalf("matches summary human exit %d", code)
	}
	if !strings.Contains(human, "winner unknown") || strings.Contains(human, "Team Spirit won") {
		t.Fatalf("matches summary human output invented winner: %s", human)
	}
}

func TestWhoisHelpDocumentsAccurateAPICallCounts(t *testing.T) {
	testenv.Isolate(t)
	help, _, code := runNovelRaw(t, "whois", "--help")
	if code != 0 {
		t.Fatalf("whois --help exit %d", code)
	}
	if !strings.Contains(help, "4-5 API calls") || !strings.Contains(help, "5-6") {
		t.Fatalf("whois --help must document 4-5 / 5-6 API calls, got:\n%s", help)
	}
}

func TestLiveDataSourceSkipsLocalStoreOnWhoisAndPool(t *testing.T) {
	testenv.Isolate(t)
	// Seed stale local hero names that differ from the live API.
	seedStore(t, "heroes", "id", `[{"id":1,"name":"npc_dota_hero_antimage","localized_name":"Stale Local Hero"}]`)
	seedStore(t, "hero-stats", "id", `[{"id":1,"localized_name":"Stale Local Hero","5_pick":1000,"5_win":100}]`)

	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits[r.URL.Path]++
		routes := map[string]string{
			"/heroes":                   fixtureHeroes,
			"/heroStats":                fixtureHeroStats,
			"/players/87":               `{"profile":{"personaname":"tester"},"rank_tier":54}`,
			"/players/87/wl":            `{"win":10,"lose":10}`,
			"/players/87/heroes":        `[{"hero_id":1,"games":40,"win":28}]`,
			"/players/87/recentMatches": `[{"match_id":9,"hero_id":1,"player_slot":0,"radiant_win":true,"kills":5,"deaths":2,"assists":7,"duration":2400,"start_time":1764900000,"game_mode":22}]`,
		}
		body, ok := routes[r.URL.Path]
		if !ok {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("OPENDOTA_BASE_URL", srv.URL)

	w, code := runNovel(t, "whois", "87", "--data-source", "live")
	if code != 0 {
		t.Fatalf("whois --data-source live exit %d", code)
	}
	if hits["/heroes"] == 0 {
		t.Fatalf("whois --data-source live read local store instead of fetching /heroes")
	}
	if th := list(w, "top_heroes"); len(th) == 0 || th[0]["hero"] != "Anti-Mage" {
		t.Fatalf("whois --data-source live hero = %v, want live Anti-Mage", th)
	}

	p, code := runNovel(t, "pool", "87", "--bracket", "5", "--min-games", "5", "--data-source", "live")
	if code != 0 {
		t.Fatalf("pool --data-source live exit %d", code)
	}
	if hits["/heroStats"] == 0 || p["meta_source"] != "live" {
		t.Fatalf("pool --data-source live did not fetch /heroStats live (hits=%d, meta_source=%v)", hits["/heroStats"], p["meta_source"])
	}
}
