// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// ratingBand classifies the opponent relative to the player in that game.
func ratingBand(my, opp int) string {
	switch d := opp - my; {
	case d > 100:
		return "higher"
	case d < -100:
		return "lower"
	default:
		return "similar"
	}
}

func newNovelFormCmd(flags *rootFlags) *cobra.Command {
	var flagPerf string
	var flagMax int

	cmd := &cobra.Command{
		Use:   "form [username]",
		Short: "Wins, draws and losses split by color, speed, how games ended, and opponent strength.",
		Long: `Scan a player's recent games and split wins, draws and losses by color, speed,
termination (mate, resign, outoftime, draw, ...) and opponent-rating band
(lower, similar or higher than the player by more than 100 points).

Use this command for results by color, termination, time control or
opponent-rating band. Do NOT use this command for per-opening results; use
'openings' instead.`,
		Example: `  lichess-pp-cli form DrNykterstein --perf blitz --max 100 --agent
  lichess-pp-cli form penguingim1 --max 50`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "username=DrNykterstein;--max=30"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "form")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("username is required"))
			}
			if flagMax < 1 || flagMax > 1000 {
				return usageErr(fmt.Errorf("--max must be between 1 and 1000"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			user := args[0]
			games, err := fetchUserGames(ctx, c, user, gameParams(flagMax, flagPerf, ""))
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			overall := &wdl{}
			byColor := map[string]*wdl{}
			bySpeed := map[string]*wdl{}
			byEnd := map[string]*wdl{}
			byBand := map[string]*wdl{}
			for _, g := range games {
				color := g.side(user)
				if color == "" {
					continue
				}
				res := g.result(color)
				if res == "" {
					continue
				}
				overall.add(res)
				tally(byColor, color, res)
				tally(bySpeed, g.Speed, res)
				tally(byEnd, res+":"+g.Status, res)
				tally(byBand, ratingBand(g.player(color).Rating, g.player(opposite(color)).Rating), res)
			}
			out := map[string]any{
				"username":       user,
				"games_scanned":  len(games),
				"perf":           flagPerf,
				"overall":        overall,
				"by_color":       sortedWDL(byColor),
				"by_speed":       sortedWDL(bySpeed),
				"by_termination": sortedWDL(byEnd),
				"by_opponent":    sortedWDL(byBand),
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s: %d decided games, +%d =%d -%d (%.1f%%)\n", user, overall.Games, overall.Wins, overall.Draws, overall.Losses, overall.ScorePct)
				for _, sec := range []struct {
					name string
					rows []wdlRow
				}{{"color", sortedWDL(byColor)}, {"speed", sortedWDL(bySpeed)}, {"termination", sortedWDL(byEnd)}, {"opponent", sortedWDL(byBand)}} {
					fmt.Fprintf(w, "\nby %s\n", sec.name)
					for _, r := range sec.rows {
						fmt.Fprintf(w, "  %-22s %4d games  +%d =%d -%d  %.1f%%\n", r.Key, r.Games, r.Wins, r.Draws, r.Losses, r.ScorePct)
					}
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		},
	}
	cmd.Flags().StringVar(&flagPerf, "perf", "", "Only this perf type, e.g. bullet, blitz, rapid, classical, correspondence, chess960")
	cmd.Flags().IntVar(&flagMax, "max", 100, "How many recent games to scan (1-1000)")
	return cmd
}
