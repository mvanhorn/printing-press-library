// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newNovelStandingsRaceCmd(flags *rootFlags) *cobra.Command {
	var conference string

	cmd := &cobra.Command{
		Use:   "race",
		Short: "Show the playoff race: each team's points above or below the cutline, games in hand, and 82-game points pace (filter with --conference).",
		Long: "Show the playoff race by conference: division and wildcard spots, points versus the cutline, games in hand, and 82-game points pace.\n\n" +
			"Division seeds are compared with their division's 4th-place team and wildcard teams with the first team out (positive = cushion). Teams out are compared with the second wildcard (negative = points back). " +
			"Games in hand is the comparison team's games played minus this team's.\n\n" +
			"Use this command for playoff-race math (points back, games in hand, pace). Do NOT use it for the raw standings table; use 'standings now' instead.",
		Example:     "  nhl-pp-cli standings race --conference E --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--conference=W"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return novelValidationErr(cmd, flags, fmt.Errorf("standings race takes no positional arguments"))
			}
			conf := strings.ToUpper(strings.TrimSpace(conference))
			if conf != "" && conf != "E" && conf != "W" {
				return novelValidationErr(cmd, flags, fmt.Errorf("--conference must be E or W"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "standings race")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.GetNoCache(ctx, "/standings/now", nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			rows, err := parseStandings(data)
			if err != nil {
				return err
			}
			race := buildRace(rows, conf)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), race, flags)
			}
			w := termSafeWriter{cmd.OutOrStdout()}
			if len(race) == 0 {
				fmt.Fprintln(w, "No standings available.")
				return nil
			}
			fmt.Fprintf(w, "%-4s %-3s %-12s %4s %3s %-9s %6s %5s %4s %4s\n", "CONF", "TM", "POSITION", "PTS", "GP", "RECORD", "PT%", "+/-CL", "GIH", "PACE")
			for _, r := range race {
				fmt.Fprintf(w, "%-4s %-3s %-12s %4d %3d %-9s %6.3f %+5d %+4d %4d\n", r.Conference, r.Team, r.Position, r.Points, r.GamesPlayed, r.Record, r.PointPct, r.PointsVsCutline, r.GamesInHandVsCutline, r.Pace82)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&conference, "conference", "", "Limit to one conference: E or W")
	return cmd
}
