// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newNovelH2hCmd(flags *rootFlags) *cobra.Command {
	var season string

	cmd := &cobra.Command{
		Use:   "h2h <team> <opponent>",
		Short: "Show two teams' head-to-head season series: completed meetings with scores, series record, and remaining games (team tricodes, e.g. TOR MTL).",
		Long: "Show the season series between two teams: completed meetings with scores, the series record, and remaining scheduled games.\n\n" +
			"Use this command for the season series between two named teams. Do NOT use it for a single team's next or last game; use 'team next' instead.",
		Example:     "  nhl-pp-cli h2h TOR MTL --agent\n  nhl-pp-cli h2h EDM CGY --season 20252026",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "team=TOR;opponent=MTL"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) < 2 {
				if !flags.asJSON {
					_ = cmd.Usage()
				}
				return novelValidationErr(cmd, flags, fmt.Errorf("two team abbreviations are required (e.g. TOR MTL)"))
			}
			if len(args) > 2 {
				if !flags.asJSON {
					_ = cmd.Usage()
				}
				return novelValidationErr(cmd, flags, fmt.Errorf("expected two team abbreviations (e.g. TOR MTL)"))
			}
			team, err := normalizeTeam(args[0])
			if err != nil {
				return novelValidationErr(cmd, flags, err)
			}
			opp, err := normalizeTeam(args[1])
			if err != nil {
				return novelValidationErr(cmd, flags, err)
			}
			if team == opp {
				return novelValidationErr(cmd, flags, fmt.Errorf("pick two different teams"))
			}
			seasonPath := "now"
			if season != "" {
				if !nhlSeasonRe.MatchString(season) {
					return novelValidationErr(cmd, flags, fmt.Errorf("--season must look like 20252026"))
				}
				seasonPath = season
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "h2h")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.GetNoCache(ctx, "/club-schedule-season/"+team+"/"+seasonPath, nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			games, err := parseScheduleGames(data)
			if err != nil {
				return err
			}
			label := season
			if label == "" {
				label = "current"
			}
			s := buildH2H(games, team, opp, label)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), s, flags)
			}
			w := termSafeWriter{cmd.OutOrStdout()}
			fmt.Fprintf(w, "%s vs %s (%s season): %s %d wins (%d OTL), %s %d wins (%d OTL); goals %d-%d\n",
				team, opp, label, team, s.TeamWins, s.TeamOTL, opp, s.OpponentWins, s.OpponentOTL, s.TeamGoals, s.OppGoals)
			for _, g := range s.Completed {
				fmt.Fprintf(w, "  %s %-3s %d-%d %s %s\n", g.Date, g.Result, deref(g.GoalsFor), deref(g.GoalsAgainst), g.HomeAway, g.EndedIn)
			}
			for _, g := range s.Live {
				fmt.Fprintf(w, "  %s LIVE %s\n", g.Date, g.HomeAway)
			}
			for _, g := range s.Remaining {
				fmt.Fprintf(w, "  %s upcoming %s\n", g.Date, g.HomeAway)
			}
			if len(s.Completed)+len(s.Live)+len(s.Remaining) == 0 {
				fmt.Fprintln(w, "  no meetings found this season")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&season, "season", "", "Season as YYYYYYYY (e.g. 20252026); default is the current season")
	return cmd
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
