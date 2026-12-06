// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

type teamNextView struct {
	Team           string         `json:"team"`
	Record         string         `json:"record,omitempty"`
	StandingsPos   string         `json:"division_rank,omitempty"`
	Streak         string         `json:"streak,omitempty"`
	LiveGame       *teamGameView  `json:"live_game,omitempty"`
	NextGame       *teamGameView  `json:"next_game"`
	OpponentRecord string         `json:"next_opponent_record,omitempty"`
	LastGames      []teamGameView `json:"last_games"`
	Note           string         `json:"note,omitempty"`
}

func newNovelTeamNextCmd(flags *rootFlags) *cobra.Command {
	var last int

	cmd := &cobra.Command{
		Use:   "next <team>",
		Short: "See a team's next game, start time, broadcasts, and its last few results with the current streak in one call.",
		Long: "Show one team's next game (opponent, start time, venue, TV) and its last N results with the current streak, joined with live standings.\n\n" +
			"Use this command for one team's upcoming game and recent results. Do NOT use this command for the season series between two specific teams; use 'h2h' instead.",
		Example:     "  nhl-pp-cli team next TOR --last 5 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "team=TOR;--last=3"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) < 1 {
				if !flags.asJSON {
					_ = cmd.Usage()
				}
				return novelValidationErr(cmd, flags, fmt.Errorf("team abbreviation is required (e.g. TOR)"))
			}
			if len(args) > 1 {
				if !flags.asJSON {
					_ = cmd.Usage()
				}
				return novelValidationErr(cmd, flags, fmt.Errorf("expected one team abbreviation (e.g. TOR)"))
			}
			team, err := normalizeTeam(args[0])
			if err != nil {
				return novelValidationErr(cmd, flags, err)
			}
			if last < 0 {
				return novelValidationErr(cmd, flags, fmt.Errorf("--last must be zero or more"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "team next")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.GetNoCache(ctx, "/club-schedule-season/"+team+"/now", nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			games, err := parseScheduleGames(data)
			if err != nil {
				return err
			}
			view := teamNextView{Team: team, LastGames: make([]teamGameView, 0)}
			var completed []teamGameView
			for _, g := range games {
				v, ok := viewForTeam(g, team)
				if !ok {
					continue
				}
				switch {
				case gameIsLive(g):
					vv := v
					view.LiveGame = &vv
				case gameIsUpcoming(g):
					if view.NextGame == nil {
						vv := v
						view.NextGame = &vv
					}
				case gameIsCompleted(g) && gameCounts(g):
					completed = append(completed, v)
				}
			}
			results := make([]string, 0, len(completed))
			for _, v := range completed {
				results = append(results, v.Result)
			}
			view.Streak = streakOf(results)
			start := len(completed) - last
			if start < 0 {
				start = 0
			}
			for i := len(completed) - 1; i >= start; i-- {
				view.LastGames = append(view.LastGames, completed[i])
			}
			if view.NextGame == nil {
				view.Note = "no upcoming game in the current season schedule"
			}
			// Standings are best-effort context; a failure here does not hide the schedule answer.
			if sdata, serr := c.GetNoCache(ctx, "/standings/now", nil); serr == nil {
				if rows, perr := parseStandings(sdata); perr == nil {
					for _, r := range rows {
						switch r.TeamAbbrev.Default {
						case team:
							view.Record = r.record()
							div := r.DivisionName
							if div == "" {
								div = r.DivisionAbbrev
							}
							view.StandingsPos = fmt.Sprintf("%s #%d", div, r.DivisionSequence)
						}
						if view.NextGame != nil && r.TeamAbbrev.Default == view.NextGame.Opponent {
							view.OpponentRecord = r.record()
						}
					}
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := termSafeWriter{cmd.OutOrStdout()}
			fmt.Fprintf(w, "%s %s  %s  streak %s\n", team, view.Record, view.StandingsPos, view.Streak)
			if view.LiveGame != nil {
				fmt.Fprintf(w, "LIVE now vs %s (%s)\n", view.LiveGame.Opponent, view.LiveGame.HomeAway)
			}
			if n := view.NextGame; n != nil {
				fmt.Fprintf(w, "Next: %s %s %s (%s) at %s  TV %v  opp record %s\n", n.Date, n.StartTimeUTC, n.Opponent, n.HomeAway, n.Venue, n.TV, view.OpponentRecord)
			} else {
				fmt.Fprintln(w, "Next: "+view.Note)
			}
			for _, g := range view.LastGames {
				gf, ga := 0, 0
				if g.GoalsFor != nil {
					gf = *g.GoalsFor
				}
				if g.GoalsAgainst != nil {
					ga = *g.GoalsAgainst
				}
				fmt.Fprintf(w, "  %s %-3s %s %d-%d %s %s\n", g.Date, g.Result, g.Opponent, gf, ga, g.HomeAway, g.EndedIn)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&last, "last", 5, "Number of recent completed games to show")
	return cmd
}
