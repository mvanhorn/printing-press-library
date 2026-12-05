// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: recent pro form for a team from synced pro matches.
// pp:data-source local

package cli

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type teamFormMatch struct {
	MatchID   int64  `json:"match_id"`
	StartTime string `json:"start_time"`
	League    string `json:"league"`
	Opponent  string `json:"opponent"`
	Side      string `json:"side"`
	Result    string `json:"result"`
	Score     string `json:"score"`
}

type teamFormView struct {
	Team           string          `json:"team"`
	Opponent       string          `json:"opponent,omitempty"`
	League         string          `json:"league,omitempty"`
	Wins           int             `json:"wins"`
	Losses         int             `json:"losses"`
	Streak         string          `json:"streak"`
	Matches        []teamFormMatch `json:"matches"`
	ScannedMatches int             `json:"scanned_matches"`
	WindowFrom     string          `json:"window_from,omitempty"`
	WindowTo       string          `json:"window_to,omitempty"`
	Note           string          `json:"note,omitempty"`
}

func teamMatches(query, name string, id int64) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if n, err := strconv.ParseInt(q, 10, 64); err == nil {
		return n == id
	}
	return q != "" && strings.ToLower(name) == q
}

func teamMatchesLoose(query, name string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if _, err := strconv.ParseInt(q, 10, 64); err == nil {
		return false // numeric queries match team ids only
	}
	return q != "" && strings.Contains(strings.ToLower(name), q)
}

func newNovelTeamFormCmd(flags *rootFlags) *cobra.Command {
	var vs string
	var league string
	var last int

	cmd := &cobra.Command{
		Use:   "team-form [team]",
		Short: "Recent pro results, streak and head-to-head for a team from synced pro matches.",
		Long: strings.Trim(`
Recent results, win/loss, current streak and optional head-to-head for a pro team,
computed from the locally synced pro matches (zero API calls). The team can be a
name ("Team Liquid"), a case-insensitive fragment ("liquid"), or a numeric team id.

Results only cover the synced pro-match window, which the output reports as
window_from/window_to. Older matches are not in the default sync; page back live with
'opendota-pp-cli pro-matches --less-than-match-id <id>', which also stores them locally.`, "\n"),
		Example: strings.Trim(`
  opendota-pp-cli team-form "Team Liquid" --last 10 --agent
  opendota-pp-cli team-form liquid --vs spirit`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "team=Team Yandex;--last=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("team name or id is required"))
			}
			team := args[0]
			if last < 0 {
				return usageErr(fmt.Errorf("--last must be 0 or more, got %d", last))
			}
			// Validate inputs before the dry-run preview so bad calls fail here too.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "team-form")
			}
			dbPath := defaultDBPath("opendota-pp-cli")
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: opendota-pp-cli sync --resources pro-matches\n", dbPath)
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), teamFormView{Team: team, Matches: make([]teamFormMatch, 0), Note: "no local mirror; run: opendota-pp-cli sync --resources pro-matches"}, flags)
				}
				return nil
			}
			db, err := openStoreForRead(cmd.Context(), "opendota-pp-cli")
			if err != nil {
				return err
			}
			if db != nil {
				defer db.Close()
			}
			if !hintIfUnsynced(cmd, db, "pro-matches") {
				hintIfStale(cmd, db, "pro-matches", flags.maxAge)
			}
			rows, err := localResourceRows(cmd.Context(), db, "pro-matches")
			if err != nil {
				return err
			}
			// Exact name/id match first; fall back to substring only when nothing matches exactly.
			matchFn := func(name string, id int64) bool { return teamMatches(team, name, id) }
			exact := false
			for _, r := range rows {
				if matchFn(strField(r, "radiant_name"), int64(numField(r, "radiant_team_id"))) || matchFn(strField(r, "dire_name"), int64(numField(r, "dire_team_id"))) {
					exact = true
					break
				}
			}
			if !exact {
				matchFn = func(name string, _ int64) bool { return teamMatchesLoose(team, name) }
				// A fragment that hits several teams would blend their records; refuse it.
				hits := map[int64]string{}
				for _, r := range rows {
					for _, side := range []string{"radiant", "dire"} {
						name := strField(r, side+"_name")
						if teamMatchesLoose(team, name) {
							hits[int64(numField(r, side+"_team_id"))] = name
						}
					}
				}
				if len(hits) == 0 {
					return notFoundErr(fmt.Errorf("team %q not found in the %d synced pro matches; this is not proof the team has none. Page back with 'opendota-pp-cli pro-matches --less-than-match-id <oldest match id>' to store older matches", team, len(rows)))
				}
				if len(hits) > 1 {
					names := make([]string, 0, len(hits))
					for _, n := range hits {
						names = append(names, n)
					}
					sort.Strings(names)
					return usageErr(fmt.Errorf("team %q matches several teams: %s; use the full name or team id", team, strings.Join(names, ", ")))
				}
			}
			view := teamFormView{Team: team, Opponent: vs, League: league, Matches: make([]teamFormMatch, 0), ScannedMatches: len(rows)}
			var minT, maxT int64
			type cand struct {
				start int64
				m     teamFormMatch
			}
			var cands []cand
			for _, r := range rows {
				start := int64(numField(r, "start_time"))
				if start > 0 && (minT == 0 || start < minT) {
					minT = start
				}
				if start > maxT {
					maxT = start
				}
				rName, dName := strField(r, "radiant_name"), strField(r, "dire_name")
				rID, dID := int64(numField(r, "radiant_team_id")), int64(numField(r, "dire_team_id"))
				var side, us, them string
				switch {
				case matchFn(rName, rID):
					side, us, them = "radiant", rName, dName
				case matchFn(dName, dID):
					side, us, them = "dire", dName, rName
				default:
					continue
				}
				if vs != "" {
					oppID := dID
					if side == "dire" {
						oppID = rID
					}
					if !teamMatches(vs, them, oppID) && !teamMatchesLoose(vs, them) {
						continue
					}
				}
				leagueName := strField(r, "league_name")
				if league != "" && !teamMatchesLoose(league, leagueName) {
					continue
				}
				radiantWin, _ := r["radiant_win"].(bool)
				won := (side == "radiant") == radiantWin
				result := "loss"
				if won {
					result = "win"
				}
				rs, ds := int(numField(r, "radiant_score")), int(numField(r, "dire_score"))
				score := fmt.Sprintf("%d-%d", rs, ds)
				if side == "dire" {
					score = fmt.Sprintf("%d-%d", ds, rs)
				}
				view.Team = us
				cands = append(cands, cand{start, teamFormMatch{
					MatchID: int64(numField(r, "match_id")), StartTime: time.Unix(start, 0).UTC().Format(time.RFC3339),
					League: leagueName, Opponent: them, Side: side, Result: result, Score: score,
				}})
			}
			sort.Slice(cands, func(i, j int) bool { return cands[i].start > cands[j].start })
			for i, c := range cands {
				if last > 0 && i >= last {
					break
				}
				view.Matches = append(view.Matches, c.m)
				if c.m.Result == "win" {
					view.Wins++
				} else {
					view.Losses++
				}
			}
			if len(view.Matches) > 0 {
				first := view.Matches[0].Result
				n := 0
				for _, m := range view.Matches {
					if m.Result != first {
						break
					}
					n++
				}
				view.Streak = fmt.Sprintf("%d %s", n, map[string]string{"win": "W", "loss": "L"}[first])
			}
			if minT > 0 {
				view.WindowFrom = time.Unix(minT, 0).UTC().Format(time.RFC3339)
				view.WindowTo = time.Unix(maxT, 0).UTC().Format(time.RFC3339)
			}
			if len(view.Matches) == 0 {
				view.Note = fmt.Sprintf("no matches for %q in the %d synced pro matches; this is not proof the team has none. Page back with 'opendota-pp-cli pro-matches --less-than-match-id <oldest match id>' to store older matches", team, len(rows))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "%s: %d-%d, streak %s (window %s to %s)\n", view.Team, view.Wins, view.Losses, view.Streak, view.WindowFrom, view.WindowTo)
				w := newTabWriter(out)
				fmt.Fprintf(w, "DATE\tRESULT\tSCORE\tOPPONENT\tLEAGUE\tMATCH\n")
				for _, m := range view.Matches {
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%d\n", m.StartTime[:10], m.Result, m.Score, m.Opponent, m.League, m.MatchID)
				}
				if view.Note != "" {
					fmt.Fprintln(cmd.ErrOrStderr(), view.Note)
				}
				return w.Flush()
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&vs, "vs", "", "Only matches against this opponent (name, fragment or team id) for head-to-head")
	cmd.Flags().StringVar(&league, "league", "", "Only matches whose league name contains this text")
	cmd.Flags().IntVar(&last, "last", 10, "Number of most recent matches to show (0 for all in the window)")
	return cmd
}
