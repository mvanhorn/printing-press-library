// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: a player's heroes compared with the bracket meta.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type poolRow struct {
	HeroID         int     `json:"hero_id"`
	Hero           string  `json:"hero"`
	Games          int     `json:"games"`
	Wins           int     `json:"wins"`
	PlayerWinRate  float64 `json:"player_win_rate"`
	BracketWinRate float64 `json:"bracket_win_rate"`
	Delta          float64 `json:"delta"`
}

type poolView struct {
	AccountID  int64     `json:"account_id"`
	Scope      string    `json:"scope"`
	MinGames   int       `json:"min_games"`
	MetaSource string    `json:"meta_source"`
	Heroes     []poolRow `json:"heroes"`
	Note       string    `json:"note,omitempty"`
}

func newNovelPoolCmd(flags *rootFlags) *cobra.Command {
	var bracket, minGames, limit int
	var sortBy string

	cmd := &cobra.Command{
		Use:   "pool [name|account_id]",
		Short: "Compare a player's win rate on each hero against the bracket average.",
		Long: strings.Trim(`
Compare a player's win rate on each hero they have played at least --min-games times
against the average win rate for that hero in a rank bracket. Positive delta means
the player beats the bracket average on that hero. Uses synced hero-stats when
available, otherwise one live /heroStats call.

Use this command to compare a player's heroes against the bracket meta.
Do NOT use it for a general player overview; use 'whois' instead.`, "\n"),
		Example: strings.Trim(`
  opendota-pp-cli pool 87278757 --bracket 7 --agent
  opendota-pp-cli pool 87278757 --min-games 50 --sort delta`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "player=87278757;--bracket=7"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("player name or account id is required"))
			}
			if bracket < 0 || bracket > 8 {
				return usageErr(fmt.Errorf("--bracket must be 1-8 (or 0 for all), got %d", bracket))
			}
			if minGames < 0 {
				return usageErr(fmt.Errorf("--min-games must be 0 or more, got %d", minGames))
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 or more, got %d", limit))
			}
			switch sortBy {
			case "games", "delta":
			default:
				return usageErr(fmt.Errorf("--sort must be games or delta, got %q", sortBy))
			}
			// Validate inputs before the dry-run preview so bad calls fail here too.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pool")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			id, _, err := resolvePlayer(ctx, c, args[0])
			if errors.Is(err, errNoPlayer) {
				return notFoundErr(err)
			}
			if err != nil {
				return err
			}
			db := openStoreForLiveFallback(ctx, flags)
			if db != nil {
				defer db.Close()
			}
			statRows, src, err := loadHeroRows(ctx, db, c, "hero-stats", "/heroStats")
			if err != nil {
				return err
			}
			idx := heroIndex(statRows)
			meta := map[int]float64{}
			for _, r := range statRows {
				if p, w := bracketRate(r, bracket); p > 0 {
					meta[int(numField(r, "id"))] = w / p
				}
			}
			played, err := liveArray(ctx, c, "/players/"+strconv.FormatInt(id, 10)+"/heroes", nil)
			if err != nil {
				return err
			}
			view := poolView{AccountID: id, Scope: "all brackets", MinGames: minGames, MetaSource: src, Heroes: make([]poolRow, 0)}
			if bracket > 0 {
				view.Scope = fmt.Sprintf("bracket %d", bracket)
			}
			for _, h := range played {
				games := numField(h, "games")
				if int(games) < minGames || games == 0 {
					continue
				}
				hid := int(numField(h, "hero_id"))
				mwr, ok := meta[hid]
				if !ok {
					continue
				}
				wins := numField(h, "win")
				pwr := wins / games
				view.Heroes = append(view.Heroes, poolRow{HeroID: hid, Hero: heroName(idx, hid), Games: int(games), Wins: int(wins),
					PlayerWinRate: ratio(pwr, 1), BracketWinRate: ratio(mwr, 1), Delta: ratio(pwr-mwr, 1)})
			}
			sort.SliceStable(view.Heroes, func(i, j int) bool {
				if sortBy == "delta" {
					return view.Heroes[i].Delta > view.Heroes[j].Delta
				}
				return view.Heroes[i].Games > view.Heroes[j].Games
			})
			if limit > 0 && len(view.Heroes) > limit {
				view.Heroes = view.Heroes[:limit]
			}
			if len(meta) == 0 {
				view.Note = fmt.Sprintf("OpenDota reports no hero picks for %s; try another --bracket", view.Scope)
			} else if len(view.Heroes) == 0 {
				view.Note = fmt.Sprintf("account %d has no hero with at least %d games (or the profile is private); lower --min-games", id, minGames)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := newTabWriter(cmd.OutOrStdout())
				fmt.Fprintf(w, "HERO\tGAMES\tPLAYER%%\t%s%%\tDELTA\n", strings.ToUpper(strings.ReplaceAll(view.Scope, " ", "_")))
				for _, h := range view.Heroes {
					fmt.Fprintf(w, "%s\t%d\t%.1f\t%.1f\t%+.1f\n", h.Hero, h.Games, h.PlayerWinRate*100, h.BracketWinRate*100, h.Delta*100)
				}
				if view.Note != "" {
					fmt.Fprintln(cmd.ErrOrStderr(), view.Note)
				}
				return w.Flush()
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().IntVar(&bracket, "bracket", 0, "Rank bracket 1-8 to compare against (1 Herald ... 8 Immortal); 0 sums all brackets")
	cmd.Flags().IntVar(&minGames, "min-games", 10, "Only heroes the player has played at least this many times")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum heroes to return (0 for all)")
	cmd.Flags().StringVar(&sortBy, "sort", "games", "Sort by games or delta")
	wrapNovelAPIErrors(cmd)
	return cmd
}
