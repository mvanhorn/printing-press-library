// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/lichess/internal/cliutil"

	"github.com/spf13/cobra"
)

type arenaRecapRow struct {
	Rank           int     `json:"rank"`
	Username       string  `json:"username"`
	Title          string  `json:"title,omitempty"`
	Score          int     `json:"score"`
	Rating         int     `json:"rating"`
	Performance    int     `json:"performance"`
	Games          int     `json:"games"`
	Berserks       int     `json:"berserks"`
	BerserkRate    float64 `json:"berserk_rate_pct"`
	BerserkWins    int     `json:"berserk_wins"`
	BerserkWinRate float64 `json:"berserk_win_rate_pct"`
	Error          string  `json:"error,omitempty"`
}

func newNovelArenaRecapCmd(flags *rootFlags) *cobra.Command {
	var flagTop int

	cmd := &cobra.Command{
		Use:   "arena-recap [tournament-id]",
		Short: "Top finishers of an arena plus berserk rate and berserk win rate per player.",
		Long: `Summarize an arena tournament: name, player count and game stats, then the
top N finishers with score, rating and performance, plus how often each one
berserked and how often those berserk games were won. Each top player's games
are fetched one at a time, so larger --top values take longer.`,
		Example: `  lichess-pp-cli arena-recap 7Dh4UC56 --top 3 --agent
  lichess-pp-cli arena-recap 7Dh4UC56 --top 3`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "tournament-id=7Dh4UC56;--top=2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "arena-recap")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("tournament id is required"))
			}
			if flagTop < 1 || flagTop > 50 {
				return usageErr(fmt.Errorf("--top must be between 1 and 50"))
			}
			top := flagTop
			if cliutil.IsDogfoodEnv() && top > 2 {
				top = 2
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			id := args[0]
			base := "/api/tournament/" + url.PathEscape(id)
			raw, err := c.Get(ctx, base, nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var info struct {
				ID         string         `json:"id"`
				FullName   string         `json:"fullName"`
				NbPlayers  int            `json:"nbPlayers"`
				IsFinished bool           `json:"isFinished"`
				Stats      map[string]any `json:"stats"`
			}
			if err := json.Unmarshal(raw, &info); err != nil {
				return fmt.Errorf("parsing tournament %s: %w", id, err)
			}
			raw, err = c.GetWithHeaders(ctx, base+"/results", map[string]string{"nb": strconv.Itoa(top)}, ndjsonHeaders)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var rows []arenaRecapRow
			if err := json.Unmarshal(raw, &rows); err != nil {
				return fmt.Errorf("parsing results for %s: %w", id, err)
			}
			failed := 0
			for i := range rows {
				r := &rows[i]
				graw, err := c.GetWithHeaders(ctx, base+"/games", map[string]string{"player": r.Username}, ndjsonHeaders)
				if err != nil {
					r.Error = err.Error()
					failed++
					continue
				}
				var games []lichessGame
				if err := json.Unmarshal(graw, &games); err != nil {
					r.Error = err.Error()
					failed++
					continue
				}
				for _, g := range games {
					color := g.side(r.Username)
					if color == "" {
						continue
					}
					r.Games++
					if g.player(color).Berserk {
						r.Berserks++
						if g.result(color) == "win" {
							r.BerserkWins++
						}
					}
				}
				if r.Games > 0 {
					r.BerserkRate = round1(100 * float64(r.Berserks) / float64(r.Games))
				}
				if r.Berserks > 0 {
					r.BerserkWinRate = round1(100 * float64(r.BerserkWins) / float64(r.Berserks))
				}
			}
			if failed > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d player game fetches failed; their berserk stats are omitted\n", failed, len(rows))
			}
			out := map[string]any{
				"id":       info.ID,
				"name":     info.FullName,
				"players":  info.NbPlayers,
				"finished": info.IsFinished,
				"stats":    info.Stats,
				"top":      rows,
				"url":      "https://lichess.org/tournament/" + info.ID,
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s (%d players)\n", info.FullName, info.NbPlayers)
				for _, r := range rows {
					fmt.Fprintf(w, "  %2d. %-20s %4d pts  perf %4d  berserk %d/%d (%.0f%%), won %d\n", r.Rank, r.Username, r.Score, r.Performance, r.Berserks, r.Games, r.BerserkRate, r.BerserkWins)
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		},
	}
	cmd.Flags().IntVar(&flagTop, "top", 10, "How many top finishers to include (1-50)")
	return cmd
}
