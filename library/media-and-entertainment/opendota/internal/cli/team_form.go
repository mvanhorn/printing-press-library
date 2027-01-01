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
	Unknown        int             `json:"unknown,omitempty"`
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
	return q != "" && strings.ToLower(strings.TrimSpace(name)) == q
}

func teamMatchesLoose(query, name string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if _, err := strconv.ParseInt(q, 10, 64); err == nil {
		return false // numeric queries match team ids only
	}
	return q != "" && strings.Contains(strings.ToLower(name), q)
}

func teamMatchKey(name string, id int64) string {
	if id != 0 {
		return fmt.Sprintf("id:%d", id)
	}
	return "name:" + strings.ToLower(strings.TrimSpace(name))
}

func resolvedTeamMatcher(resolvedID int64, resolvedName string) func(name string, id int64) bool {
	wantName := strings.ToLower(strings.TrimSpace(resolvedName))
	return func(name string, id int64) bool {
		if resolvedID != 0 && id != 0 {
			return id == resolvedID
		}
		return wantName != "" && strings.ToLower(strings.TrimSpace(name)) == wantName
	}
}

// resolveTeamFilter resolves query to exactly one team present in rows:
// exact name or numeric team id first, then substring match only when unambiguous.
func resolveTeamFilter(rows []map[string]any, query, label string) (func(name string, id int64) bool, string, error) {
	type hit struct {
		id   int64
		name string
	}
	exactIDs := map[int64]string{}
	var exactName string
	exactFound := false
	for _, r := range rows {
		for _, side := range []string{"radiant", "dire"} {
			name := strField(r, side+"_name")
			id := int64(numField(r, side+"_team_id"))
			if teamMatches(query, name, id) {
				exactFound = true
				if name != "" {
					exactName = name
				}
				if id != 0 {
					exactIDs[id] = name
				}
			}
		}
	}
	if exactFound {
		if len(exactIDs) > 1 {
			parts := make([]string, 0, len(exactIDs))
			for id, name := range exactIDs {
				parts = append(parts, fmt.Sprintf("%s (%d)", name, id))
			}
			sort.Strings(parts)
			return nil, "", usageErr(fmt.Errorf("%s %q matches several teams: %s; use the team id", label, query, strings.Join(parts, ", ")))
		}
		var resolvedID int64
		for id, name := range exactIDs {
			resolvedID = id
			if name != "" {
				exactName = name
			}
		}
		if exactName == "" {
			exactName = query
		}
		return resolvedTeamMatcher(resolvedID, exactName), exactName, nil
	}

	hits := map[string]hit{}
	var onlyKey string
	for _, r := range rows {
		for _, side := range []string{"radiant", "dire"} {
			name := strField(r, side+"_name")
			id := int64(numField(r, side+"_team_id"))
			if teamMatchesLoose(query, name) {
				k := teamMatchKey(name, id)
				hits[k] = hit{id: id, name: name}
				onlyKey = k
			}
		}
	}
	if len(hits) == 0 {
		return nil, "", notFoundErr(fmt.Errorf("%s %q not found in the %d synced pro matches; this is not proof the team has none. Page back with 'opendota-pp-cli pro-matches --less-than-match-id <oldest match id>' to store older matches", label, query, len(rows)))
	}
	if len(hits) > 1 {
		names := make([]string, 0, len(hits))
		for _, h := range hits {
			names = append(names, h.name)
		}
		sort.Strings(names)
		return nil, "", usageErr(fmt.Errorf("%s %q matches several teams: %s; use the full name or team id", label, query, strings.Join(names, ", ")))
	}
	h := hits[onlyKey]
	return resolvedTeamMatcher(h.id, h.name), h.name, nil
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
			team := strings.TrimSpace(args[0])
			if team == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("team name or id is required"))
			}
			vsQuery := strings.TrimSpace(vs)
			leagueQuery := strings.TrimSpace(league)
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
			matchFn, resolvedTeam, err := resolveTeamFilter(rows, team, "team")
			if err != nil {
				return err
			}
			var vsMatchFn func(name string, id int64) bool
			resolvedOpp := ""
			if vsQuery != "" {
				vsMatchFn, resolvedOpp, err = resolveTeamFilter(rows, vsQuery, "opponent")
				if err != nil {
					return err
				}
			}
			view := teamFormView{Team: resolvedTeam, Opponent: resolvedOpp, League: leagueQuery, Matches: make([]teamFormMatch, 0), ScannedMatches: len(rows)}
			var minT, maxT int64
			type cand struct {
				start int64
				m     teamFormMatch
			}
			var cands []cand
			leagueLower := strings.ToLower(leagueQuery)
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
				if vsMatchFn != nil {
					oppID := dID
					if side == "dire" {
						oppID = rID
					}
					if !vsMatchFn(them, oppID) {
						continue
					}
				}
				leagueName := strField(r, "league_name")
				if leagueLower != "" && !strings.Contains(strings.ToLower(leagueName), leagueLower) {
					continue
				}
				result := "unknown"
				if radiantWin, ok := boolField(r, "radiant_win"); ok {
					if (side == "radiant") == radiantWin {
						result = "win"
					} else {
						result = "loss"
					}
				}
				rs, ds := int(numField(r, "radiant_score")), int(numField(r, "dire_score"))
				score := fmt.Sprintf("%d-%d", rs, ds)
				if side == "dire" {
					score = fmt.Sprintf("%d-%d", ds, rs)
				}
				if us != "" {
					view.Team = us
				}
				cands = append(cands, cand{start, teamFormMatch{
					MatchID: int64(numField(r, "match_id")), StartTime: time.Unix(start, 0).UTC().Format(time.RFC3339),
					League: leagueName, Opponent: them, Side: side, Result: result, Score: score,
				}})
			}
			sort.Slice(cands, func(i, j int) bool {
				if cands[i].start != cands[j].start {
					return cands[i].start > cands[j].start
				}
				return cands[i].m.MatchID > cands[j].m.MatchID
			})
			for i, c := range cands {
				if last > 0 && i >= last {
					break
				}
				view.Matches = append(view.Matches, c.m)
				switch c.m.Result {
				case "win":
					view.Wins++
				case "loss":
					view.Losses++
				default:
					view.Unknown++
				}
			}
			first := ""
			streakLen := 0
			for _, m := range view.Matches {
				if m.Result != "win" && m.Result != "loss" {
					continue
				}
				if first == "" {
					first = m.Result
				}
				if m.Result != first {
					break
				}
				streakLen++
			}
			if streakLen > 0 {
				view.Streak = fmt.Sprintf("%d %s", streakLen, map[string]string{"win": "W", "loss": "L"}[first])
			}
			if minT > 0 {
				view.WindowFrom = time.Unix(minT, 0).UTC().Format(time.RFC3339)
				view.WindowTo = time.Unix(maxT, 0).UTC().Format(time.RFC3339)
			}
			if len(view.Matches) == 0 {
				view.Note = fmt.Sprintf("no matches for %q in the %d synced pro matches; this is not proof the team has none. Page back with 'opendota-pp-cli pro-matches --less-than-match-id <oldest match id>' to store older matches", view.Team, len(rows))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				record := fmt.Sprintf("%d-%d", view.Wins, view.Losses)
				if view.Unknown > 0 {
					record = fmt.Sprintf("%s (%d unknown)", record, view.Unknown)
				}
				streakLabel := view.Streak
				if streakLabel == "" {
					streakLabel = "none"
				}
				fmt.Fprintf(out, "%s: %s, streak %s (window %s to %s)\n", view.Team, record, streakLabel, view.WindowFrom, view.WindowTo)
				w := newTabWriter(out)
				fmt.Fprintf(w, "DATE\tRESULT\tSCORE\tOPPONENT\tLEAGUE\tMATCH\n")
				for _, m := range view.Matches {
					date := m.StartTime
					if len(date) >= 10 {
						date = date[:10]
					}
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%d\n", date, m.Result, m.Score, m.Opponent, m.League, m.MatchID)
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
