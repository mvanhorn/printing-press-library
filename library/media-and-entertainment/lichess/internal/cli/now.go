// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/spf13/cobra"
)

type nowTV struct {
	Channel string `json:"channel"`
	Player  string `json:"player"`
	Rating  int    `json:"rating"`
	GameID  string `json:"game_id"`
	URL     string `json:"url"`
}

type nowStreamer struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Service string `json:"service,omitempty"`
	Status  string `json:"status,omitempty"`
}

type nowArena struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Players    int    `json:"players"`
	Speed      string `json:"speed,omitempty"`
	StartsAt   string `json:"starts_at"`
	FinishesAt string `json:"finishes_at,omitempty"`
}

type nowBroadcast struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

func msToRFC3339(ms int64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func newNovelNowCmd(flags *rootFlags) *cobra.Command {
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "now",
		Short: "Featured TV games, live streamers, running arenas and top broadcasts in one payload.",
		Long: `Snapshot of what is live on Lichess: the featured game on each TV channel,
streamers who are live, arena tournaments in progress and starting soon, and
active top broadcasts. Four public reads, made one at a time.`,
		Example: `  lichess-pp-cli now --agent
  lichess-pp-cli now --limit 5`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "now")
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			failures := map[string]string{}
			out := map[string]any{}

			tv := make([]nowTV, 0)
			if raw, err := c.Get(ctx, "/api/tv/channels", nil); err != nil {
				failures["tv"] = err.Error()
			} else {
				var ch map[string]struct {
					User struct {
						Name string `json:"name"`
					} `json:"user"`
					Rating int    `json:"rating"`
					GameID string `json:"gameId"`
				}
				if err := json.Unmarshal(raw, &ch); err != nil {
					failures["tv"] = err.Error()
				}
				for name, v := range ch {
					tv = append(tv, nowTV{Channel: name, Player: v.User.Name, Rating: v.Rating, GameID: v.GameID, URL: "https://lichess.org/" + v.GameID})
				}
				sort.Slice(tv, func(i, j int) bool { return tv[i].Rating > tv[j].Rating })
			}
			out["tv"] = tv

			streamers := make([]nowStreamer, 0)
			if raw, err := c.Get(ctx, "/api/streamer/live", nil); err != nil {
				failures["streamers"] = err.Error()
			} else {
				var ss []struct {
					Name   string `json:"name"`
					Title  string `json:"title"`
					Stream struct {
						Service string `json:"service"`
						Status  string `json:"status"`
					} `json:"stream"`
				}
				if err := json.Unmarshal(raw, &ss); err != nil {
					failures["streamers"] = err.Error()
				}
				seen := map[string]bool{}
				for _, s := range ss {
					// /api/streamer/live can repeat a streamer once per stream
					// service; keep one row per name.
					if seen[s.Name] {
						continue
					}
					seen[s.Name] = true
					streamers = append(streamers, nowStreamer{Name: s.Name, Title: s.Title, Service: s.Stream.Service, Status: s.Stream.Status})
				}
			}
			if len(streamers) > flagLimit {
				streamers = streamers[:flagLimit]
			}
			out["streamers"] = streamers

			started, soon := make([]nowArena, 0), make([]nowArena, 0)
			if raw, err := c.Get(ctx, "/api/tournament", nil); err != nil {
				failures["arenas"] = err.Error()
			} else {
				type arena struct {
					ID         string `json:"id"`
					FullName   string `json:"fullName"`
					NbPlayers  int    `json:"nbPlayers"`
					StartsAt   int64  `json:"startsAt"`
					FinishesAt int64  `json:"finishesAt"`
					Perf       struct {
						Key string `json:"key"`
					} `json:"perf"`
				}
				var t struct {
					Created []arena `json:"created"`
					Started []arena `json:"started"`
				}
				if err := json.Unmarshal(raw, &t); err != nil {
					failures["arenas"] = err.Error()
				}
				conv := func(as []arena) []nowArena {
					res := make([]nowArena, 0, len(as))
					for _, a := range as {
						res = append(res, nowArena{ID: a.ID, Name: a.FullName, Players: a.NbPlayers, Speed: a.Perf.Key, StartsAt: msToRFC3339(a.StartsAt), FinishesAt: msToRFC3339(a.FinishesAt)})
					}
					return res
				}
				started, soon = conv(t.Started), conv(t.Created)
				sort.SliceStable(started, func(i, j int) bool { return started[i].Players > started[j].Players })
				sort.SliceStable(soon, func(i, j int) bool { return soon[i].StartsAt < soon[j].StartsAt })
			}
			if len(started) > flagLimit {
				started = started[:flagLimit]
			}
			if len(soon) > flagLimit {
				soon = soon[:flagLimit]
			}
			out["arenas_running"] = started
			out["arenas_starting_soon"] = soon

			bcs := make([]nowBroadcast, 0)
			if raw, err := c.Get(ctx, "/api/broadcast/top", nil); err != nil {
				failures["broadcasts"] = err.Error()
			} else {
				var top struct {
					Active []struct {
						Tour struct {
							ID   string `json:"id"`
							Name string `json:"name"`
							URL  string `json:"url"`
						} `json:"tour"`
					} `json:"active"`
				}
				if err := json.Unmarshal(raw, &top); err != nil {
					failures["broadcasts"] = err.Error()
				}
				for _, b := range top.Active {
					bcs = append(bcs, nowBroadcast{ID: b.Tour.ID, Name: b.Tour.Name, URL: b.Tour.URL})
				}
			}
			if len(bcs) > flagLimit {
				bcs = bcs[:flagLimit]
			}
			out["broadcasts"] = bcs

			if len(failures) > 0 {
				out["fetch_failures"] = failures
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of 4 reads failed; snapshot is partial\n", len(failures))
				if len(failures) == 4 {
					return apiErr(fmt.Errorf("all Lichess reads failed: %v", failures))
				}
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintln(w, "TV")
				for _, t := range tv {
					fmt.Fprintf(w, "  %-16s %-20s %4d  %s\n", t.Channel, t.Player, t.Rating, t.URL)
				}
				fmt.Fprintln(w, "Streamers")
				for _, s := range streamers {
					fmt.Fprintf(w, "  %s %s (%s)\n", s.Title, s.Name, s.Service)
				}
				fmt.Fprintln(w, "Arenas running")
				for _, a := range started {
					fmt.Fprintf(w, "  %s  %s  %d players\n", a.ID, a.Name, a.Players)
				}
				fmt.Fprintln(w, "Broadcasts")
				for _, b := range bcs {
					fmt.Fprintf(w, "  %s\n", b.Name)
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), out, flags)
		},
	}
	cmd.Flags().IntVar(&flagLimit, "limit", 10, "Maximum streamers, arenas and broadcasts per section")
	return cmd
}
