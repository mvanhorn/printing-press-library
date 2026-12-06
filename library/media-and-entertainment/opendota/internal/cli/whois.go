// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: one-shot player overview.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type whoisHero struct {
	Hero    string  `json:"hero"`
	HeroID  int     `json:"hero_id"`
	Games   int     `json:"games"`
	Wins    int     `json:"wins"`
	WinRate float64 `json:"win_rate"`
}

type whoisMatch struct {
	MatchID   int64  `json:"match_id"`
	Hero      string `json:"hero"`
	Result    string `json:"result"`
	KDA       string `json:"kda"`
	Duration  string `json:"duration"`
	StartTime string `json:"start_time"`
	GameMode  string `json:"game_mode"`
}

// gameModeNames labels OpenDota game_mode ids so event/custom games
// (which often have odd stat lines) are visibly distinct from normal play.
var gameModeNames = map[int]string{
	1: "All Pick", 2: "Captains Mode", 3: "Random Draft", 4: "Single Draft", 5: "All Random",
	12: "Least Played", 16: "Captains Draft", 18: "Ability Draft", 19: "Event", 20: "All Random Deathmatch",
	21: "1v1 Mid", 22: "All Draft", 23: "Turbo",
}

func gameModeName(id int) string {
	if n, ok := gameModeNames[id]; ok {
		return n
	}
	return fmt.Sprintf("mode %d", id)
}

type whoisView struct {
	AccountID     int64        `json:"account_id"`
	Name          string       `json:"name"`
	RankTier      int          `json:"rank_tier,omitempty"`
	Rank          string       `json:"rank,omitempty"`
	ComputedMMR   int          `json:"computed_mmr,omitempty"`
	Wins          int          `json:"wins"`
	Losses        int          `json:"losses"`
	WinRate       float64      `json:"win_rate"`
	TopHeroes     []whoisHero  `json:"top_heroes"`
	RecentMatches []whoisMatch `json:"recent_matches"`
	ProfileURL    string       `json:"profile_url"`
}

func fmtDuration(sec int) string {
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// matchWon reports whether the player on playerSlot won (slots < 128 are Radiant).
func matchWon(playerSlot int, radiantWin bool) bool {
	return (playerSlot < 128) == radiantWin
}

func newNovelWhoisCmd(flags *rootFlags) *cobra.Command {
	var heroesN, matchesN int

	cmd := &cobra.Command{
		Use:   "whois [name|account_id]",
		Short: "One view of a player: profile, rank, win/loss, most-played heroes and last matches, by name or account ID.",
		Long: strings.Trim(`
One view of a Dota 2 player: profile, medal, win/loss, most-played heroes and the
last matches, with hero names resolved. Accepts a numeric account id (Steam32) or a
persona name; a name is resolved through player search and the top hit is used.
Costs 4-5 API calls for an account id (4 when heroes are synced locally, 5
otherwise), or 5-6 with a name search.`, "\n"),
		Example: strings.Trim(`
  opendota-pp-cli whois 87278757 --agent
  opendota-pp-cli whois miracle --heroes 3 --matches 5`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "player=87278757"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("player name or account id is required"))
			}
			if heroesN < 0 {
				return usageErr(fmt.Errorf("--heroes must be 0 or more, got %d", heroesN))
			}
			if matchesN < 0 {
				return usageErr(fmt.Errorf("--matches must be 0 or more, got %d", matchesN))
			}
			// Validate inputs before the dry-run preview so bad calls fail here too.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "whois")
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
			base := "/players/" + strconv.FormatInt(id, 10)
			profile, err := liveObject(ctx, c, base, nil)
			if err != nil {
				return err
			}
			p, _ := profile["profile"].(map[string]any)
			if p == nil {
				return notFoundErr(fmt.Errorf("account %d has no public OpenDota profile", id))
			}
			view := whoisView{AccountID: id, Name: strField(p, "personaname"), TopHeroes: make([]whoisHero, 0), RecentMatches: make([]whoisMatch, 0),
				ProfileURL: fmt.Sprintf("https://www.opendota.com/players/%d", id)}
			view.RankTier = int(numField(profile, "rank_tier"))
			view.Rank = rankTierLabel(view.RankTier)
			view.ComputedMMR = int(numField(profile, "computed_mmr"))
			wl, err := liveObject(ctx, c, base+"/wl", nil)
			if err != nil {
				return err
			}
			view.Wins, view.Losses = int(numField(wl, "win")), int(numField(wl, "lose"))
			view.WinRate = ratio(float64(view.Wins), float64(view.Wins+view.Losses))

			db := openStoreForLiveFallback(ctx, flags)
			if db != nil {
				defer db.Close()
			}
			heroRows, _, err := loadHeroRows(ctx, db, c, "heroes", "/heroes")
			if err != nil {
				return err
			}
			idx := heroIndex(heroRows)
			heroes, err := liveArray(ctx, c, base+"/heroes", nil)
			if err != nil {
				return err
			}
			// Rank by games played ourselves rather than trusting upstream order.
			sort.SliceStable(heroes, func(i, j int) bool { return numField(heroes[i], "games") > numField(heroes[j], "games") })
			for _, h := range heroes {
				if len(view.TopHeroes) >= heroesN {
					break
				}
				games := int(numField(h, "games"))
				if games == 0 {
					continue
				}
				hid := int(numField(h, "hero_id"))
				wins := int(numField(h, "win"))
				view.TopHeroes = append(view.TopHeroes, whoisHero{Hero: heroName(idx, hid), HeroID: hid, Games: games, Wins: wins, WinRate: ratio(float64(wins), float64(games))})
			}
			recent, err := liveArray(ctx, c, base+"/recentMatches", nil)
			if err != nil {
				return err
			}
			for _, m := range recent {
				if len(view.RecentMatches) >= matchesN {
					break
				}
				res := "unknown"
				if radiantWin, ok := boolField(m, "radiant_win"); ok {
					if slot, ok := numFieldOK(m, "player_slot"); ok {
						if matchWon(int(slot), radiantWin) {
							res = "win"
						} else {
							res = "loss"
						}
					}
				}
				view.RecentMatches = append(view.RecentMatches, whoisMatch{
					MatchID: int64(numField(m, "match_id")), Hero: heroName(idx, int(numField(m, "hero_id"))), Result: res,
					KDA:       fmt.Sprintf("%d/%d/%d", int(numField(m, "kills")), int(numField(m, "deaths")), int(numField(m, "assists"))),
					Duration:  fmtDuration(int(numField(m, "duration"))),
					StartTime: time.Unix(int64(numField(m, "start_time")), 0).UTC().Format(time.RFC3339),
					GameMode:  gameModeName(int(numField(m, "game_mode"))),
				})
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "%s (account %d)  %s  MMR~%d\n", view.Name, view.AccountID, view.Rank, view.ComputedMMR)
				fmt.Fprintf(out, "Record: %d W / %d L (%.1f%%)\n\nTop heroes:\n", view.Wins, view.Losses, view.WinRate*100)
				w := newTabWriter(out)
				for _, h := range view.TopHeroes {
					fmt.Fprintf(w, "  %s\t%d games\t%.1f%%\n", h.Hero, h.Games, h.WinRate*100)
				}
				_ = w.Flush()
				fmt.Fprintln(out, "\nRecent matches:")
				w = newTabWriter(out)
				for _, m := range view.RecentMatches {
					fmt.Fprintf(w, "  %d\t%s\t%s\t%s\t%s\t%s\n", m.MatchID, m.Result, m.Hero, m.KDA, m.Duration, m.GameMode)
				}
				return w.Flush()
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().IntVar(&heroesN, "heroes", 5, "Number of most-played heroes to include")
	cmd.Flags().IntVar(&matchesN, "matches", 10, "Number of recent matches to include (max 20 from the API)")
	wrapNovelAPIErrors(cmd)
	return cmd
}
