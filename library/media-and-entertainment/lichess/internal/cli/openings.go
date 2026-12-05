// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

type openingRow struct {
	Opening        string  `json:"opening"`
	ECO            string  `json:"eco"`
	Games          int     `json:"games"`
	Wins           int     `json:"wins"`
	Draws          int     `json:"draws"`
	Losses         int     `json:"losses"`
	ScorePct       float64 `json:"score_pct"`
	AvgOppRating   int     `json:"avg_opponent_rating"`
	oppRatingTotal int
}

func newNovelOpeningsCmd(flags *rootFlags) *cobra.Command {
	var flagColor, flagPerf string
	var flagMax, flagLimit int

	cmd := &cobra.Command{
		Use:   "openings [username]",
		Short: "See a player's score by opening and color across recent games.",
		Long: `Group a player's recent games by opening and report games, wins, draws,
losses, score percentage and average opponent rating, most-played first.

Use this command to break a player's results down by opening. Do NOT use this
command for results by color, time control, termination or opponent-rating band;
use 'form' instead.`,
		Example: `  lichess-pp-cli openings DrNykterstein --color black --perf blitz --max 100 --agent
  lichess-pp-cli openings penguingim1 --color white --limit 5`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "username=DrNykterstein;--max=30"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "openings")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("username is required"))
			}
			if !validColor(flagColor) {
				return usageErr(fmt.Errorf("invalid --color %q: must be white or black", flagColor))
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
			games, err := fetchUserGames(ctx, c, user, gameParams(flagMax, flagPerf, flagColor))
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			byOpening := map[string]*openingRow{}
			for _, g := range games {
				color := g.side(user)
				if color == "" || g.Opening.Name == "" {
					continue
				}
				res := g.result(color)
				if res == "" {
					continue
				}
				row := byOpening[g.Opening.Name]
				if row == nil {
					row = &openingRow{Opening: g.Opening.Name, ECO: g.Opening.ECO}
					byOpening[g.Opening.Name] = row
				}
				row.Games++
				switch res {
				case "win":
					row.Wins++
				case "draw":
					row.Draws++
				case "loss":
					row.Losses++
				}
				row.oppRatingTotal += g.player(opposite(color)).Rating
			}
			rows := make([]openingRow, 0, len(byOpening))
			for _, r := range byOpening {
				r.ScorePct = round1(100 * (float64(r.Wins) + 0.5*float64(r.Draws)) / float64(r.Games))
				r.AvgOppRating = r.oppRatingTotal / r.Games
				rows = append(rows, *r)
			}
			sort.Slice(rows, func(i, j int) bool {
				if rows[i].Games != rows[j].Games {
					return rows[i].Games > rows[j].Games
				}
				return rows[i].Opening < rows[j].Opening
			})
			if flagLimit > 0 && len(rows) > flagLimit {
				rows = rows[:flagLimit]
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: %d games scanned\n", user, len(games))
				tbl := make([][]string, 0, len(rows))
				for _, r := range rows {
					tbl = append(tbl, []string{r.ECO, r.Opening, fmt.Sprint(r.Games), fmt.Sprintf("+%d =%d -%d", r.Wins, r.Draws, r.Losses), fmt.Sprintf("%.1f%%", r.ScorePct), fmt.Sprint(r.AvgOppRating)})
				}
				return flags.printTable(cmd, []string{"ECO", "OPENING", "GAMES", "W/D/L", "SCORE", "AVG OPP"}, tbl)
			}
			return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
				"username":      user,
				"games_scanned": len(games),
				"color":         flagColor,
				"perf":          flagPerf,
				"openings":      rows,
			}, flags)
		},
	}
	cmd.Flags().StringVar(&flagColor, "color", "", "Only games played as this color (white or black)")
	cmd.Flags().StringVar(&flagPerf, "perf", "", "Only this perf type, e.g. bullet, blitz, rapid, classical, correspondence, chess960")
	cmd.Flags().IntVar(&flagMax, "max", 100, "How many recent games to scan (1-1000)")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "Show only the N most-played openings (0 = all)")
	return cmd
}
