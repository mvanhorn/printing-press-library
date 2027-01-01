// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: compact digest of one match.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type summaryPlayer struct {
	Side      string `json:"side"`
	Name      string `json:"name"`
	AccountID int64  `json:"account_id,omitempty"`
	Hero      string `json:"hero"`
	Kills     int    `json:"kills"`
	Deaths    int    `json:"deaths"`
	Assists   int    `json:"assists"`
	NetWorth  int    `json:"net_worth"`
	GPM       int    `json:"gpm"`
	XPM       int    `json:"xpm"`
	LastHits  int    `json:"last_hits"`
	Level     int    `json:"level"`
}

type matchSummaryView struct {
	MatchID      int64           `json:"match_id"`
	Winner       string          `json:"winner"`
	RadiantName  string          `json:"radiant_name"`
	DireName     string          `json:"dire_name"`
	RadiantScore int             `json:"radiant_score"`
	DireScore    int             `json:"dire_score"`
	Duration     string          `json:"duration"`
	StartTime    string          `json:"start_time"`
	League       string          `json:"league,omitempty"`
	Patch        int             `json:"patch,omitempty"`
	Players      []summaryPlayer `json:"players"`
	URL          string          `json:"url"`
}

func newNovelMatchesSummaryCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "summary [match_id]",
		Short: "Compact digest of one match: winner, score, duration and each player's hero, K/D/A, net worth, GPM/XPM.",
		Long: strings.Trim(`
Compact digest of one match with hero names resolved: winner, score, duration,
league, and per player the hero, K/D/A, net worth, GPM/XPM, last hits and level.

Use this command for a compact, readable digest of one match.
Do NOT use it when you need raw fields such as the full payload or timelines;
use 'matches <match_id>' with --select instead.`, "\n"),
		Example: strings.Trim(`
  opendota-pp-cli matches summary 9119576104 --agent
  opendota-pp-cli matches summary 9119576104`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "match_id=9119576104"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("match_id is required"))
			}
			matchID, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 64)
			if err != nil || matchID <= 0 {
				return usageErr(fmt.Errorf("match_id must be a positive number, got %q", args[0]))
			}
			// Validate inputs before the dry-run preview so bad calls fail here too.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "matches summary")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			m, err := liveObject(ctx, c, "/matches/"+strconv.FormatInt(matchID, 10), nil)
			if err != nil {
				return err
			}
			if numField(m, "match_id") == 0 {
				return notFoundErr(fmt.Errorf("match %d not found", matchID))
			}
			db := openStoreForLiveFallback(ctx, flags)
			if db != nil {
				defer db.Close()
			}
			heroRows, _, err := loadHeroRows(ctx, db, c, "heroes", "/heroes")
			if err != nil {
				return err
			}
			idx := heroIndex(heroRows)
			winnerVal := "unknown"
			if radiantWin, ok := boolField(m, "radiant_win"); ok {
				if radiantWin {
					winnerVal = "radiant"
				} else {
					winnerVal = "dire"
				}
			}
			view := matchSummaryView{
				MatchID: matchID, Winner: winnerVal, RadiantName: "Radiant", DireName: "Dire",
				RadiantScore: int(numField(m, "radiant_score")), DireScore: int(numField(m, "dire_score")),
				Duration:  fmtDuration(int(numField(m, "duration"))),
				StartTime: time.Unix(int64(numField(m, "start_time")), 0).UTC().Format(time.RFC3339),
				Patch:     int(numField(m, "patch")), Players: make([]summaryPlayer, 0, 10),
				URL: fmt.Sprintf("https://www.opendota.com/matches/%d", matchID),
			}
			if t, ok := m["radiant_team"].(map[string]any); ok && strField(t, "name") != "" {
				view.RadiantName = strField(t, "name")
			}
			if t, ok := m["dire_team"].(map[string]any); ok && strField(t, "name") != "" {
				view.DireName = strField(t, "name")
			}
			if l, ok := m["league"].(map[string]any); ok {
				view.League = strField(l, "name")
			}
			players, _ := m["players"].([]any)
			for _, raw := range players {
				p, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				side := "unknown"
				if slot, ok := numFieldOK(p, "player_slot"); ok {
					if int(slot) < 128 {
						side = "radiant"
					} else {
						side = "dire"
					}
				}
				name := strField(p, "personaname")
				if name == "" {
					name = strField(p, "name")
				}
				if name == "" {
					name = "anonymous"
				}
				view.Players = append(view.Players, summaryPlayer{
					Side: side, Name: name, AccountID: int64(numField(p, "account_id")), Hero: heroName(idx, int(numField(p, "hero_id"))),
					Kills: int(numField(p, "kills")), Deaths: int(numField(p, "deaths")), Assists: int(numField(p, "assists")),
					NetWorth: int(numField(p, "net_worth")), GPM: int(numField(p, "gold_per_min")), XPM: int(numField(p, "xp_per_min")),
					LastHits: int(numField(p, "last_hits")), Level: int(numField(p, "level")),
				})
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				switch view.Winner {
				case "radiant":
					fmt.Fprintf(out, "Match %d: %s %d - %d %s, %s won in %s\n", matchID, view.RadiantName, view.RadiantScore, view.DireScore, view.DireName, view.RadiantName, view.Duration)
				case "dire":
					fmt.Fprintf(out, "Match %d: %s %d - %d %s, %s won in %s\n", matchID, view.RadiantName, view.RadiantScore, view.DireScore, view.DireName, view.DireName, view.Duration)
				default:
					fmt.Fprintf(out, "Match %d: %s %d - %d %s, winner unknown in %s\n", matchID, view.RadiantName, view.RadiantScore, view.DireScore, view.DireName, view.Duration)
				}
				if view.League != "" {
					fmt.Fprintf(out, "League: %s\n", view.League)
				}
				w := newTabWriter(out)
				fmt.Fprintf(w, "SIDE\tPLAYER\tHERO\tK/D/A\tNET\tGPM\tXPM\tLH\n")
				for _, p := range view.Players {
					fmt.Fprintf(w, "%s\t%s\t%s\t%d/%d/%d\t%d\t%d\t%d\t%d\n", p.Side, p.Name, p.Hero, p.Kills, p.Deaths, p.Assists, p.NetWorth, p.GPM, p.XPM, p.LastHits)
				}
				return w.Flush()
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	wrapNovelAPIErrors(cmd)
	return cmd
}
