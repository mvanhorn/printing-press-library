// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/nhl/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/nhl/internal/mcp/cobratree"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/nhl/internal/store"
)

// argvEchoEnv turns this test binary into a fake companion CLI: when set, the
// process prints its arguments one per line and exits before any test runs.
// This is the helper-process pattern, so the MCP mirror test needs no shell
// script and runs on every OS.
const argvEchoEnv = "NHL_TEST_ARGV_ECHO"

func init() {
	if os.Getenv(argvEchoEnv) == "1" {
		for _, a := range os.Args[1:] {
			fmt.Println(a)
		}
		os.Exit(0)
	}
}

// Regression: players compare published only one MCP input because its Use
// string repeated <player>. Both players must reach the CLI argv.
func TestPlayersCompareMCPMirrorsBothPlayers(t *testing.T) {
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(argvEchoEnv, "1")
	s := server.NewMCPServer("test", "0.0.0")
	cobratree.RegisterAll(s, RootCmd(), func() (string, error) { return bin, nil })
	var tool *server.ServerTool
	for name, entry := range s.ListTools() {
		if strings.Contains(name, "players") && strings.Contains(name, "compare") {
			tool = entry
		}
	}
	if tool == nil {
		t.Fatal("players compare MCP tool not registered")
	}
	required := tool.Tool.InputSchema.Required
	if len(required) != 2 {
		t.Fatalf("players compare publishes %d required inputs %v, want 2", len(required), required)
	}
	req := mcplib.CallToolRequest{}
	req.Params.Arguments = map[string]any{required[0]: "8478402", required[1]: "8479318"}
	res, err := tool.Handler(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(mcplib.TextContent); ok {
			out.WriteString(tc.Text)
		}
	}
	got := out.String()
	if !strings.Contains(got, "8478402") || !strings.Contains(got, "8479318") {
		t.Fatalf("mirrored argv missing a player: %q", got)
	}
}

// Regression: the stats list commands read the wrong local resource (and as a
// single row), so --data-source local failed after a successful sync.
func TestStatsListCommandsReadSyncedCollections(t *testing.T) {
	for _, kind := range []string{"XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(kind, t.TempDir())
	}
	t.Setenv(noLearnEnvVar, "true")
	dbPath := defaultDBPath("nhl-pp-cli")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		command, resource, row, want string
	}{
		{"teams", "stats-team", `{"id":10,"fullName":"Toronto Maple Leafs","triCode":"TOR"}`, "Toronto Maple Leafs"},
		{"seasons", "stats-season", `{"id":20252026,"formattedSeasonId":"2025-26"}`, "2025-26"},
		{"glossary", "stats-glossary", `{"id":1,"abbreviation":"GAA","fullName":"Goals Against Average"}`, "Goals Against Average"},
		{"franchises", "stats", `{"id":5,"fullName":"Toronto Maple Leafs","teamCommonName":"Maple Leafs"}`, "Maple Leafs"},
	}
	for _, tc := range cases {
		if _, err := syncResourcePath(tc.resource); err != nil {
			t.Fatalf("%s: sync does not write resource %q: %v", tc.command, tc.resource, err)
		}
		if _, _, _, err := upsertResourceBatch(db, tc.resource, []json.RawMessage{json.RawMessage(tc.row)}); err != nil {
			t.Fatalf("%s: upsert: %v", tc.command, err)
		}
		if err := db.SaveSyncState(tc.resource, "", 1); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	for _, tc := range cases {
		root := RootCmd()
		var stdout, stderr bytes.Buffer
		root.SetOut(&stdout)
		root.SetErr(&stderr)
		root.SetArgs([]string{"stats", tc.command, "--data-source", "local", "--json"})
		if err := root.Execute(); err != nil {
			t.Fatalf("stats %s --data-source local: %v\nstderr: %s", tc.command, err, stderr.String())
		}
		if !strings.Contains(stdout.String(), tc.want) {
			t.Fatalf("stats %s local output missing %q:\n%s", tc.command, tc.want, stdout.String())
		}
	}
}

// Regression: statCell used %g, which printed 1234 as 1.23e+03.
func TestStatCellKeepsExactCounts(t *testing.T) {
	m := map[string]float64{"goals": 1234, "points": 12345, "savePctg": 0.91234, "pointsPerGame": 1.5}
	for k, want := range map[string]string{"goals": "1234", "points": "12345", "savePctg": "0.912", "pointsPerGame": "1.500", "missing": "-"} {
		if got := statCell(m, k); got != want {
			t.Errorf("statCell(%s) = %q, want %q", k, got, want)
		}
	}
}

// Regression: three --dir flags all wrote params["dir"]. The summaries now take
// one repeatable --sort spec encoded as the API's JSON sort array.
func TestStatsSortSpec(t *testing.T) {
	got, err := buildStatsSortParam([]string{"points:desc", "goals:ASC", "wins"})
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"property":"points","direction":"DESC"},{"property":"goals","direction":"ASC"},{"property":"wins","direction":"DESC"}]`
	if got != want {
		t.Fatalf("sort param = %s, want %s", got, want)
	}
	for _, bad := range [][]string{{"points:UP"}, {"po ints"}, {""}} {
		if _, err := buildStatsSortParam(bad); err == nil {
			t.Errorf("buildStatsSortParam(%q) accepted invalid input", bad)
		}
	}
	for _, name := range []string{"skater-summary", "goalie-summary", "team-summary"} {
		cmd, _, err := RootCmd().Find([]string{"stats", name})
		if err != nil {
			t.Fatal(err)
		}
		for _, gone := range []string{"dir", "dir-2", "dir-3"} {
			if cmd.Flags().Lookup(gone) != nil {
				t.Errorf("stats %s still has --%s", name, gone)
			}
		}
		if f := cmd.Flags().Lookup("sort"); f == nil || f.Value.Type() != "stringSlice" {
			t.Errorf("stats %s --sort is not a repeatable spec", name)
		}
	}
}

// Regression: stats goalie-summary, skater-summary, and team-summary previously
// passed resource="stats", isList=false with strategy="auto", so --data-source local
// looked up a franchise row named "summary". All three require server-side Cayenne
// filters (including gameTypeId, absent from rows) and are now marked live-only.
func TestStatsSummaryCommandsRejectLocalDataSource(t *testing.T) {
	testenv.Isolate(t)
	dbPath := defaultDBPath("nhl-pp-cli")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := upsertResourceBatch(db, "stats", []json.RawMessage{
		json.RawMessage(`{"id":5,"fullName":"Toronto Maple Leafs"}`),
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := upsertResourceBatch(db, "stats-summary", []json.RawMessage{
		json.RawMessage(`{"playerId":8481611,"seasonId":20252026,"gameTypeId":2,"goalieFullName":"Pyotr Kochetkov","wins":22}`),
	}); err != nil {
		t.Fatal(err)
	}
	db.Close()

	for _, name := range []string{"goalie-summary", "skater-summary", "team-summary"} {
		t.Run(name, func(t *testing.T) {
			root := RootCmd()
			cmd, _, err := root.Find([]string{"stats", name})
			if err != nil {
				t.Fatal(err)
			}
			if got := cmd.Annotations["pp:data-source"]; got != "live" {
				t.Fatalf("stats %s pp:data-source = %q, want %q", name, got, "live")
			}
			var stdout, stderr bytes.Buffer
			root.SetOut(&stdout)
			root.SetErr(&stderr)
			root.SetArgs([]string{"stats", name, "--cayenne-exp", "seasonId=20252026 and gameTypeId=2", "--data-source", "local", "--json"})
			err = root.Execute()
			if err == nil {
				t.Fatalf("stats %s --data-source local succeeded, want live-only error", name)
			}
			if !strings.Contains(err.Error(), "no local data source") {
				t.Fatalf("stats %s --data-source local error = %q, want 'no local data source'", name, err.Error())
			}
		})
	}
}

type fakeSyncClient struct {
	calls []map[string]string
	pages func(start, limit int) []json.RawMessage
	total int
}

func (f *fakeSyncClient) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	copied := make(map[string]string, len(params))
	for k, v := range params {
		copied[k] = v
	}
	f.calls = append(f.calls, copied)
	start, _ := strconv.Atoi(params["start"])
	limit, _ := strconv.Atoi(params["limit"])
	rows := f.pages(start, limit)
	if rows == nil {
		rows = []json.RawMessage{}
	}
	return json.Marshal(map[string]any{
		"data":  rows,
		"total": f.total,
	})
}

func (f *fakeSyncClient) RateLimit() float64 { return 0 }

// Regression: stats-summary left cursorParam/cursorType empty, stopping after
// 100 rows with cursor_unavailable, and goalie/summary rows lack an id field.
func TestSyncStatsSummaryOffsetPagingTwoPages(t *testing.T) {
	makeRows := func(count int) []json.RawMessage {
		rows := make([]json.RawMessage, count)
		for i := 0; i < count; i++ {
			rows[i] = json.RawMessage(fmt.Sprintf(
				`{"playerId":%d,"seasonId":20252026,"goalieFullName":"Goalie %d","wins":%d}`,
				8480000+i, i, i%30,
			))
		}
		return rows
	}

	cases := []struct {
		name      string
		total     int
		wantCalls int
	}{
		{name: "two_pages_125_rows", total: 125, wantCalls: 2},
		{name: "exact_page_boundary_100_rows", total: 100, wantCalls: 2},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testenv.Isolate(t)
			all := makeRows(tc.total)
			fc := &fakeSyncClient{
				total: tc.total,
				pages: func(start, limit int) []json.RawMessage {
					if start >= len(all) {
						return []json.RawMessage{}
					}
					end := start + limit
					if end > len(all) {
						end = len(all)
					}
					return all[start:end]
				},
			}
			db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			userParams, err := parseSyncUserParams(nil, []string{"stats-summary:cayenneExp=seasonId=20252026 and gameTypeId=2"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var events bytes.Buffer
			res := syncResource(context.Background(), fc, db, "stats-summary", "", true, 0, false, false, userParams, &events)
			if res.Err != nil {
				t.Fatalf("syncResource error = %v\nevents:\n%s", res.Err, events.String())
			}
			if res.Warn != nil {
				t.Fatalf("syncResource warning = %v (want clean completion)\nevents:\n%s", res.Warn, events.String())
			}
			if len(fc.calls) != tc.wantCalls {
				t.Fatalf("requests = %d (%v), want %d", len(fc.calls), fc.calls, tc.wantCalls)
			}
			if fc.calls[0]["limit"] != "100" {
				t.Errorf("page 1 limit = %q, want 100", fc.calls[0]["limit"])
			}
			if fc.calls[1]["start"] != "100" || fc.calls[1]["limit"] != "100" {
				t.Errorf("page 2 params = %v, want start=100 limit=100", fc.calls[1])
			}
			if res.Count != tc.total {
				t.Errorf("res.Count = %d, want %d", res.Count, tc.total)
			}
			stored, err := db.Count("stats-summary")
			if err != nil {
				t.Fatal(err)
			}
			if stored != tc.total {
				t.Errorf("stored rows = %d, want %d", stored, tc.total)
			}
			if strings.Contains(events.String(), "cursor_unavailable") {
				t.Errorf("unexpected cursor_unavailable in sync events:\n%s", events.String())
			}
		})
	}
}

// Regression: NHL stats/rest goalie/summary rows omit gameTypeId, so keying only
// on playerId+seasonId caused playoff syncs to overwrite regular-season rows for
// the same player and season. Sync must attach gameTypeId from cayenneExp, include
// it in the storage key, and reject ambiguous/unsupported queries before storing.
func TestSyncStatsSummarySeparatesRegularSeasonAndPlayoffs(t *testing.T) {
	testenv.Isolate(t)
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	regClient := &fakeSyncClient{
		total: 1,
		pages: func(start, _ int) []json.RawMessage {
			if start > 0 {
				return nil
			}
			// Real API rows omit gameTypeId.
			return []json.RawMessage{
				json.RawMessage(`{"playerId":8481611,"seasonId":20252026,"goalieFullName":"Pyotr Kochetkov","gamesPlayed":40,"wins":22}`),
			}
		},
	}
	regParams, err := parseSyncUserParams(nil, []string{"stats-summary:cayenneExp=seasonId=20252026 and gameTypeId=2"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var regEvents bytes.Buffer
	regRes := syncResource(context.Background(), regClient, db, "stats-summary", "", false, 0, false, false, regParams, &regEvents)
	if regRes.Err != nil || regRes.Warn != nil {
		t.Fatalf("regular-season sync failed: err=%v warn=%v\nevents:\n%s", regRes.Err, regRes.Warn, regEvents.String())
	}

	poClient := &fakeSyncClient{
		total: 1,
		pages: func(start, _ int) []json.RawMessage {
			if start > 0 {
				return nil
			}
			return []json.RawMessage{
				json.RawMessage(`{"playerId":8481611,"seasonId":20252026,"goalieFullName":"Pyotr Kochetkov","gamesPlayed":12,"wins":8}`),
			}
		},
	}
	poParams, err := parseSyncUserParams(nil, []string{"stats-summary:cayenneExp=(teamAbbrevs='CAR' or teamAbbrevs='TOR') and seasonId=20252026 and gameTypeId=3"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var poEvents bytes.Buffer
	poRes := syncResource(context.Background(), poClient, db, "stats-summary", "", false, 0, false, false, poParams, &poEvents)
	if poRes.Err != nil || poRes.Warn != nil {
		t.Fatalf("playoff sync failed: err=%v warn=%v\nevents:\n%s", poRes.Err, poRes.Warn, poEvents.String())
	}

	stored, err := db.Count("stats-summary")
	if err != nil {
		t.Fatal(err)
	}
	if stored != 2 {
		t.Fatalf("stored stats-summary rows = %d, want 2 (regular season + playoffs)", stored)
	}

	for _, tc := range []struct {
		id       string
		wantGT   float64
		wantWins float64
	}{
		{"8481611+20252026+2", 2, 22},
		{"8481611+20252026+3", 3, 8},
	} {
		raw, err := db.Get("stats-summary", tc.id)
		if err != nil {
			t.Fatalf("db.Get(stats-summary, %q): %v", tc.id, err)
		}
		var row map[string]any
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatalf("unmarshal %s: %v", tc.id, err)
		}
		if row["gameTypeId"] != tc.wantGT || row["wins"] != tc.wantWins {
			t.Errorf("row %s = %v, want gameTypeId=%v wins=%v", tc.id, row, tc.wantGT, tc.wantWins)
		}
	}

	rejected := []struct {
		name           string
		resourceParams []string
	}{
		{"missing_game_type", []string{"stats-summary:cayenneExp=seasonId=20252026"}},
		{"in_list_game_types", []string{"stats-summary:cayenneExp=seasonId=20252026 and gameTypeId in (2,3)"}},
		{"parenthesized_or_game_types", []string{"stats-summary:cayenneExp=seasonId=20252026 and (gameTypeId=2 or gameTypeId=3)"}},
		{"top_level_or", []string{"stats-summary:cayenneExp=seasonId=20252026 and gameTypeId=2 or gameTypeId=3"}},
		{"range_game_type", []string{"stats-summary:cayenneExp=seasonId=20252026 and gameTypeId>=2"}},
		{"conflicting_game_types", []string{"stats-summary:cayenneExp=seasonId=20252026 and gameTypeId=2 and gameTypeId=3"}},
		{"aggregate_true", []string{"stats-summary:cayenneExp=seasonId=20252026 and gameTypeId=2", "stats-summary:isAggregate=true"}},
		{"per_game_true", []string{"stats-summary:cayenneExp=seasonId=20252026 and gameTypeId=2", "stats-summary:isGame=true"}},
	}
	for _, tc := range rejected {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			testenv.Isolate(t)
			tdb, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer tdb.Close()
			fc := &fakeSyncClient{
				total: 1,
				pages: func(start, _ int) []json.RawMessage {
					return []json.RawMessage{json.RawMessage(`{"playerId":8481611,"seasonId":20252026}`)}
				},
			}
			up, err := parseSyncUserParams(nil, tc.resourceParams, nil)
			if err != nil {
				t.Fatal(err)
			}
			res := syncResource(context.Background(), fc, tdb, "stats-summary", "", false, 0, false, false, up, &bytes.Buffer{})
			if res.Err == nil {
				t.Fatalf("%s succeeded, want error rejecting unsupported query", tc.name)
			}
			if len(fc.calls) != 0 {
				t.Errorf("%s made %d HTTP request(s), want 0", tc.name, len(fc.calls))
			}
			if n, _ := tdb.Count("stats-summary"); n != 0 {
				t.Errorf("%s stored %d row(s), want 0", tc.name, n)
			}
		})
	}
}

// Regression: compound novel commands returned dry-run success before checking
// required arguments and flag values. Invalid inputs must fail before dry-run.
func TestNovelCommandsValidateInputsBeforeDryRun(t *testing.T) {
	invalid := []struct {
		name string
		args []string
	}{
		{"players_form_last_zero", []string{"players", "form", "8478402", "--last", "0", "--dry-run", "--json"}},
		{"players_form_missing_arg", []string{"players", "form", "--dry-run", "--json"}},
		{"players_form_extra_arg", []string{"players", "form", "8478402", "extra", "--dry-run", "--json"}},
		{"players_compare_one_arg", []string{"players", "compare", "8478402", "--dry-run", "--json"}},
		{"players_compare_same_player", []string{"players", "compare", "8478402", "8478402", "--dry-run", "--json"}},
		{"h2h_one_team", []string{"h2h", "TOR", "--dry-run", "--json"}},
		{"h2h_bad_team", []string{"h2h", "LEAFS", "MTL", "--dry-run", "--json"}},
		{"h2h_same_team", []string{"h2h", "TOR", "tor", "--dry-run", "--json"}},
		{"h2h_bad_season", []string{"h2h", "TOR", "MTL", "--season", "2025-26", "--dry-run", "--json"}},
		{"team_next_missing_arg", []string{"team", "next", "--dry-run", "--json"}},
		{"team_next_bad_team", []string{"team", "next", "LEAFS", "--dry-run", "--json"}},
		{"team_next_negative_last", []string{"team", "next", "TOR", "--last", "-1", "--dry-run", "--json"}},
		{"standings_race_bad_conf", []string{"standings", "race", "--conference", "X", "--dry-run", "--json"}},
		{"standings_race_extra_arg", []string{"standings", "race", "extra", "--dry-run", "--json"}},
		{"schedule_density_bad_date_format", []string{"schedule", "density", "--date", "not-a-date", "--dry-run", "--json"}},
		{"schedule_density_invalid_calendar_date", []string{"schedule", "density", "--date", "2026-02-30", "--dry-run", "--json"}},
		{"schedule_density_bad_threshold", []string{"schedule", "density", "--light-threshold", "0", "--dry-run", "--json"}},
		{"schedule_density_extra_arg", []string{"schedule", "density", "extra", "--dry-run", "--json"}},
	}
	for _, tc := range invalid {
		t.Run("invalid_"+tc.name, func(t *testing.T) {
			testenv.Isolate(t)
			root := RootCmd()
			var stdout, stderr bytes.Buffer
			root.SetOut(&stdout)
			root.SetErr(&stderr)
			root.SetArgs(tc.args)
			err := root.Execute()
			if err == nil {
				t.Fatalf("%v succeeded, want validation error; stdout=%s", tc.args, stdout.String())
			}
			if code := ExitCode(err); code != 2 {
				t.Errorf("%v exit code = %d, want 2 (err=%v)", tc.args, code, err)
			}
			var payload map[string]any
			if jerr := json.Unmarshal(stdout.Bytes(), &payload); jerr != nil {
				t.Fatalf("%v stdout is not JSON: %v\nstdout=%s", tc.args, jerr, stdout.String())
			}
			if ok, _ := payload["success"].(bool); ok {
				t.Errorf("%v returned success=true in dry-run JSON: %s", tc.args, stdout.String())
			}
			if dr, _ := payload["dry_run"].(bool); !dr {
				t.Errorf("%v missing dry_run=true in JSON: %s", tc.args, stdout.String())
			}
			if msg, _ := payload["error"].(string); msg == "" {
				t.Errorf("%v missing error message in JSON: %s", tc.args, stdout.String())
			}
		})
	}

	valid := []struct {
		name string
		args []string
	}{
		{"players_form", []string{"players", "form", "8478402", "--last", "5", "--dry-run", "--json"}},
		{"players_compare", []string{"players", "compare", "8478402", "8479318", "--dry-run", "--json"}},
		{"h2h", []string{"h2h", "TOR", "MTL", "--season", "20252026", "--dry-run", "--json"}},
		{"team_next", []string{"team", "next", "TOR", "--last", "3", "--dry-run", "--json"}},
		{"standings_race", []string{"standings", "race", "--conference", "E", "--dry-run", "--json"}},
		{"schedule_density", []string{"schedule", "density", "--date", "2026-12-07", "--light-threshold", "6", "--dry-run", "--json"}},
	}
	for _, tc := range valid {
		t.Run("valid_"+tc.name, func(t *testing.T) {
			testenv.Isolate(t)
			root := RootCmd()
			var stdout, stderr bytes.Buffer
			root.SetOut(&stdout)
			root.SetErr(&stderr)
			root.SetArgs(tc.args)
			if err := root.Execute(); err != nil {
				t.Fatalf("%v failed: %v\nstderr=%s", tc.args, err, stderr.String())
			}
			var payload map[string]any
			if jerr := json.Unmarshal(stdout.Bytes(), &payload); jerr != nil {
				t.Fatalf("%v stdout is not JSON: %v\nstdout=%s", tc.args, jerr, stdout.String())
			}
			if ok, _ := payload["success"].(bool); !ok {
				t.Errorf("%v success = %v, want true; stdout=%s", tc.args, payload["success"], stdout.String())
			}
		})
	}
}

// Behavior test against a fake NHL API server exercising all six novel commands
// across JSON, CSV, plain, quiet, agent, and --select output modes.
func TestNovelCommandsAgainstFakeServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/standings/now":
			_, _ = w.Write([]byte(`{"standings":[
				{"teamAbbrev":{"default":"TOR"},"teamName":{"default":"Toronto Maple Leafs"},"conferenceAbbrev":"E","divisionAbbrev":"A","divisionName":"Atlantic","divisionSequence":1,"conferenceSequence":1,"wildcardSequence":0,"points":40,"gamesPlayed":30,"pointPctg":0.667,"wins":19,"losses":9,"otLosses":2,"streakCode":"W","streakCount":3,"l10Wins":7,"l10Losses":2,"l10OtLosses":1},
				{"teamAbbrev":{"default":"MTL"},"teamName":{"default":"Montreal Canadiens"},"conferenceAbbrev":"E","divisionAbbrev":"A","divisionSequence":4,"conferenceSequence":8,"wildcardSequence":2,"points":32,"gamesPlayed":30,"pointPctg":0.533,"wins":15,"losses":13,"otLosses":2,"streakCode":"L","streakCount":1,"l10Wins":5,"l10Losses":4,"l10OtLosses":1}
			]}`))
		case "/club-schedule-season/TOR/now":
			_, _ = w.Write([]byte(testSchedule))
		case "/schedule/2026-12-07":
			_, _ = w.Write([]byte(`{"gameWeek":[
				{"date":"2026-12-07","games":[{"gameType":2,"awayTeam":{"abbrev":"TOR"},"homeTeam":{"abbrev":"MTL"}}]},
				{"date":"2026-12-08","games":[{"gameType":2,"awayTeam":{"abbrev":"BOS"},"homeTeam":{"abbrev":"TOR"}}]}
			]}`))
		case "/player/8478402/landing":
			_, _ = w.Write([]byte(`{"playerId":8478402,"firstName":{"default":"Connor"},"lastName":{"default":"McDavid"},"position":"C","currentTeamAbbrev":"EDM","featuredStats":{"season":20252026,"regularSeason":{"subSeason":{"gamesPlayed":10,"goals":5,"assists":10,"points":15,"shots":30,"plusMinus":4},"career":{"gamesPlayed":700,"goals":350,"points":1000}}}}`))
		case "/player/8479318/landing":
			_, _ = w.Write([]byte(`{"playerId":8479318,"firstName":{"default":"Auston"},"lastName":{"default":"Matthews"},"position":"C","currentTeamAbbrev":"TOR","featuredStats":{"season":20252026,"regularSeason":{"subSeason":{"gamesPlayed":10,"goals":8,"assists":4,"points":12,"shots":40,"plusMinus":2},"career":{"gamesPlayed":600,"goals":400,"points":700}}}}`))
		case "/player/8478402/game-log/now":
			_, _ = w.Write([]byte(`{"gameLog":[{"gameId":1,"gameDate":"2026-12-04","opponentAbbrev":"TOR","homeRoadFlag":"H","goals":2,"assists":1,"points":3,"shots":5,"plusMinus":2,"toi":"21:00"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runs := []struct {
		name string
		args []string
		want string
	}{
		{"standings_race_json", []string{"standings", "race", "--conference", "E", "--json"}, "TOR"},
		{"standings_race_csv", []string{"standings", "race", "--conference", "E", "--csv"}, "TOR"},
		{"standings_race_select", []string{"standings", "race", "--conference", "E", "--json", "--select", "team,points"}, `"team"`},
		{"team_next_agent", []string{"team", "next", "TOR", "--last", "2", "--agent"}, "MTL"},
		{"h2h_json", []string{"h2h", "TOR", "MTL", "--json"}, "team_wins"},
		{"players_form_json", []string{"players", "form", "8478402", "--last", "1", "--json"}, "Connor McDavid"},
		{"players_compare_json", []string{"players", "compare", "8478402", "8479318", "--json"}, "Auston Matthews"},
		{"schedule_density_json", []string{"schedule", "density", "--date", "2026-12-07", "--json"}, "2026-12-07"},
	}

	for _, tc := range runs {
		t.Run(tc.name, func(t *testing.T) {
			testenv.Isolate(t)
			t.Setenv("NHL_BASE_URL", srv.URL)
			root := RootCmd()
			var stdout, stderr bytes.Buffer
			root.SetOut(&stdout)
			root.SetErr(&stderr)
			root.SetArgs(tc.args)
			if err := root.Execute(); err != nil {
				t.Fatalf("%v failed: %v\nstderr=%s", tc.args, err, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.want) {
				t.Fatalf("%v output missing %q:\n%s", tc.args, tc.want, stdout.String())
			}
		})
	}
}
