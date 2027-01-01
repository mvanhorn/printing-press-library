// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type ratingHistory struct {
	Name   string  `json:"name"`
	Points [][]int `json:"points"`
}

type trendPoint struct {
	Days   int  `json:"days"`
	Rating *int `json:"rating_then"`
	Delta  *int `json:"delta"`
}

type scoutTrend struct {
	Perf    string       `json:"perf"`
	Current int          `json:"current"`
	Peak    int          `json:"peak"`
	PeakOn  string       `json:"peak_on"`
	Changes []trendPoint `json:"changes"`
}

// pointDate converts a Lichess rating-history point [year, month0, day, rating].
// The month is 0-based in the API.
func pointDate(p []int) time.Time {
	return time.Date(p[0], time.Month(p[1]+1), p[2], 0, 0, 0, 0, time.UTC)
}

// buildTrend computes current, peak and rating changes over windows from a
// rating history series. now is injected for tests.
func buildTrend(h ratingHistory, now time.Time, windows []int) *scoutTrend {
	pts := make([][]int, 0, len(h.Points))
	for _, p := range h.Points {
		if len(p) == 4 {
			pts = append(pts, p)
		}
	}
	if len(pts) == 0 {
		return nil
	}
	last := pts[len(pts)-1]
	t := &scoutTrend{Perf: h.Name, Current: last[3]}
	for _, p := range pts {
		if p[3] >= t.Peak {
			t.Peak = p[3]
			t.PeakOn = pointDate(p).Format("2006-01-02")
		}
	}
	for _, d := range windows {
		cutoff := now.AddDate(0, 0, -d)
		tp := trendPoint{Days: d}
		// Rating as of the cutoff is the last point on or before it.
		for i := len(pts) - 1; i >= 0; i-- {
			if !pointDate(pts[i]).After(cutoff) {
				r := pts[i][3]
				delta := t.Current - r
				tp.Rating, tp.Delta = &r, &delta
				break
			}
		}
		t.Changes = append(t.Changes, tp)
	}
	return t
}

func newNovelScoutCmd(flags *rootFlags) *cobra.Command {
	var flagPerf string
	var flagGames int

	cmd := &cobra.Command{
		Use:   "scout [username]",
		Short: "One answer with a player's ratings, 7/30/90-day rating change, peak, recent W/D/L form and online status.",
		Long: `Build a scouting report for one player from four public reads: profile,
rating history, recent games and online status. Reports every perf rating, the
chosen perf's peak and 7/30/90-day rating change, and the W/D/L form over the
last N games. Without --perf the player's most-played perf is used.`,
		Example: `  lichess-pp-cli scout DrNykterstein --perf blitz --agent
  lichess-pp-cli scout penguingim1 --games 50`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "username=DrNykterstein;--games=20"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "scout")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("username is required"))
			}
			if flagGames < 0 || flagGames > 300 {
				return usageErr(fmt.Errorf("--games must be between 0 and 300"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			name := args[0]
			raw, err := c.Get(ctx, "/api/user/"+url.PathEscape(name), nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var u lichessUser
			if err := json.Unmarshal(raw, &u); err != nil {
				return fmt.Errorf("parsing profile for %s: %w", name, err)
			}
			perf := flagPerf
			if perf == "" {
				best := 0
				for k, p := range u.Perfs {
					if p.Games > best && k != "puzzle" && k != "storm" && k != "racer" && k != "streak" {
						best, perf = p.Games, k
					}
				}
			}
			out := map[string]any{
				"username": u.Username,
				"title":    u.Title,
				"perf":     perf,
				"ratings":  u.Perfs,
				"games":    u.Count,
				"url":      "https://lichess.org/@/" + u.Username,
			}
			failures := map[string]string{}

			if raw, err := c.Get(ctx, "/api/users/status", map[string]string{"ids": u.ID}); err != nil {
				failures["status"] = err.Error()
			} else {
				var st []map[string]any
				if json.Unmarshal(raw, &st) == nil && len(st) > 0 {
					out["online"] = st[0]["online"] == true
					out["playing"] = st[0]["playing"] == true
				}
			}

			if perf != "" {
				if raw, err := c.Get(ctx, "/api/user/"+url.PathEscape(name)+"/rating-history", nil); err != nil {
					failures["rating_history"] = err.Error()
				} else {
					var hist []ratingHistory
					if err := json.Unmarshal(raw, &hist); err != nil {
						failures["rating_history"] = err.Error()
					} else if len(hist) == 0 {
						failures["rating_history"] = "Lichess returned an empty rating history (it may be throttling this endpoint; retry later)"
					} else {
						for _, h := range hist {
							if strings.EqualFold(strings.ReplaceAll(h.Name, " ", ""), perf) {
								out["trend"] = buildTrend(h, time.Now().UTC(), []int{7, 30, 90})
							}
						}
					}
				}
			}

			if flagGames > 0 {
				games, err := fetchUserGames(ctx, c, name, gameParams(flagGames, perf, ""))
				if err != nil {
					failures["recent_games"] = err.Error()
				} else {
					form := &wdl{}
					streak := ""
					for _, g := range games {
						color := g.side(u.ID)
						res := g.result(color)
						if color == "" || res == "" {
							continue
						}
						form.add(res)
						if len(streak) < 10 {
							streak += strings.ToUpper(res[:1])
						}
					}
					out["recent_form"] = form
					out["last_results"] = streak
				}
			}
			if len(failures) > 0 {
				out["fetch_failures"] = failures
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of 4 reads failed; report is partial\n", len(failures))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s %s  (%s)\n", u.Title, u.Username, out["url"])
				if p, ok := u.Perfs[perf]; ok {
					fmt.Fprintf(w, "%s: %d over %d games\n", perf, p.Rating, p.Games)
				}
				if t, ok := out["trend"].(*scoutTrend); ok && t != nil {
					fmt.Fprintf(w, "peak %d on %s\n", t.Peak, t.PeakOn)
					for _, ch := range t.Changes {
						if ch.Delta != nil {
							fmt.Fprintf(w, "  %3dd change: %+d\n", ch.Days, *ch.Delta)
						}
					}
				}
				if f, ok := out["recent_form"].(*wdl); ok {
					fmt.Fprintf(w, "last %d decided: +%d =%d -%d (%.1f%%)  %s\n", f.Games, f.Wins, f.Draws, f.Losses, f.ScorePct, out["last_results"])
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		},
	}
	cmd.Flags().StringVar(&flagPerf, "perf", "", "Perf to analyze, e.g. bullet, blitz, rapid, classical (default: most-played)")
	cmd.Flags().IntVar(&flagGames, "games", 30, "Recent games to use for form (0-300; 0 skips the game export)")
	return cmd
}
