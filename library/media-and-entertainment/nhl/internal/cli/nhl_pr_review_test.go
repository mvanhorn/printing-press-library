// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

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
