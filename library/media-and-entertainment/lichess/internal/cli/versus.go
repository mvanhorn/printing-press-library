// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/spf13/cobra"
)

type lichessPerf struct {
	Games  int  `json:"games"`
	Rating int  `json:"rating"`
	Prov   bool `json:"prov,omitempty"`
}

type lichessUser struct {
	ID       string                 `json:"id"`
	Username string                 `json:"username"`
	Title    string                 `json:"title,omitempty"`
	Perfs    map[string]lichessPerf `json:"perfs"`
	Disabled bool                   `json:"disabled,omitempty"`
	Count    struct {
		All  int `json:"all"`
		Win  int `json:"win"`
		Draw int `json:"draw"`
		Loss int `json:"loss"`
	} `json:"count"`
}

type versusGame struct {
	ID      string `json:"id"`
	Date    string `json:"date"`
	Speed   string `json:"speed"`
	AColor  string `json:"a_color"`
	AResult string `json:"a_result"`
	ARating int    `json:"a_rating"`
	BRating int    `json:"b_rating"`
	Opening string `json:"opening,omitempty"`
	Status  string `json:"status"`
	URL     string `json:"url"`
}

type perfCompare struct {
	Perf    string `json:"perf"`
	ARating int    `json:"a_rating"`
	BRating int    `json:"b_rating"`
	AGames  int    `json:"a_games"`
	BGames  int    `json:"b_games"`
}

func newNovelVersusCmd(flags *rootFlags) *cobra.Command {
	var flagMax int

	cmd := &cobra.Command{
		Use:   "versus [player-a] [player-b]",
		Short: "Lifetime score between two players, their current ratings side by side, and their recent games.",
		Long: `Answer "does A beat B?" in one call: the lifetime crosstable score, both
players' ratings for every perf they both play, and their most recent games
against each other with the result from player A's side.`,
		Example: `  lichess-pp-cli versus DrNykterstein penguingim1 --max 10 --agent
  lichess-pp-cli versus DrNykterstein penguingim1`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "player-a=DrNykterstein;player-b=penguingim1;--max=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "versus")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("two usernames are required"))
			}
			if flagMax < 0 || flagMax > 300 {
				return usageErr(fmt.Errorf("--max must be between 0 and 300"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			a, b := args[0], args[1]
			var ua, ub lichessUser
			for _, p := range []struct {
				name string
				dst  *lichessUser
			}{{a, &ua}, {b, &ub}} {
				raw, err := c.Get(ctx, "/api/user/"+url.PathEscape(p.name), nil)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if err := json.Unmarshal(raw, p.dst); err != nil {
					return fmt.Errorf("parsing profile for %s: %w", p.name, err)
				}
			}
			raw, err := c.Get(ctx, "/api/crosstable/"+url.PathEscape(a)+"/"+url.PathEscape(b), nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var ct struct {
				Users   map[string]float64 `json:"users"`
				NbGames int                `json:"nbGames"`
			}
			if err := json.Unmarshal(raw, &ct); err != nil {
				return fmt.Errorf("parsing crosstable: %w", err)
			}
			perfs := make([]perfCompare, 0)
			for name, pa := range ua.Perfs {
				pb, ok := ub.Perfs[name]
				if !ok || pa.Games == 0 || pb.Games == 0 {
					continue
				}
				perfs = append(perfs, perfCompare{Perf: name, ARating: pa.Rating, BRating: pb.Rating, AGames: pa.Games, BGames: pb.Games})
			}
			sort.Slice(perfs, func(i, j int) bool { return perfs[i].AGames+perfs[i].BGames > perfs[j].AGames+perfs[j].BGames })

			recent := make([]versusGame, 0)
			if flagMax > 0 && ct.NbGames > 0 {
				games, err := fetchUserGames(ctx, c, a, map[string]string{"vs": b, "max": strconv.Itoa(flagMax), "opening": "true"})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				for _, g := range games {
					color := g.side(ua.ID)
					if color == "" {
						continue
					}
					recent = append(recent, versusGame{
						ID: g.ID, Date: time.UnixMilli(g.CreatedAt).UTC().Format("2006-01-02"), Speed: g.Speed,
						AColor: color, AResult: g.result(color), ARating: g.player(color).Rating, BRating: g.player(opposite(color)).Rating,
						Opening: g.Opening.Name, Status: g.Status, URL: "https://lichess.org/" + g.ID,
					})
				}
			}
			out := map[string]any{
				"player_a":    ua.Username,
				"player_b":    ub.Username,
				"total_games": ct.NbGames,
				"score_a":     ct.Users[ua.ID],
				"score_b":     ct.Users[ub.ID],
				"ratings":     perfs,
				"recent":      recent,
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s %g - %g %s over %d games\n", ua.Username, ct.Users[ua.ID], ct.Users[ub.ID], ub.Username, ct.NbGames)
				for _, p := range perfs {
					fmt.Fprintf(w, "  %-14s %5d vs %d\n", p.Perf, p.ARating, p.BRating)
				}
				for _, g := range recent {
					fmt.Fprintf(w, "  %s %-9s %-5s %-4s %s\n", g.Date, g.Speed, g.AColor, g.AResult, g.Opening)
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		},
	}
	cmd.Flags().IntVar(&flagMax, "max", 20, "How many recent mutual games to list (0-300; 0 skips the game export)")
	return cmd
}
