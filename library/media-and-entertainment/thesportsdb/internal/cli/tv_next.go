// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/internal/sportsdb"
)

// tvChannel is one TV listing for an event.
type tvChannel struct {
	Channel string `json:"channel"`
	Country string `json:"country,omitempty"`
}

// tvNextView is the output of the tv-next command.
type tvNextView struct {
	TeamID     string      `json:"id_team"`
	Next       *eventView  `json:"next"`
	Channels   []tvChannel `json:"channels"`
	Last       *eventView  `json:"last"`
	Highlights []string    `json:"highlights"`
	Note       string      `json:"note,omitempty"`
}

func newNovelTvNextCmd(flags *rootFlags) *cobra.Command {
	var flagTeam string

	cmd := &cobra.Command{
		Use:   "tv-next",
		Short: "Where to watch a team's next game and the highlights of its last game.",
		Long: "Where to watch a team's next game and the highlights of its last game.\n\n" +
			"It looks up the team's next game and that game's TV channels, then the team's last game and its " +
			"YouTube highlight links. That is four API calls. With the free key TheSportsDB lists only home games " +
			"for a team and few TV channels, so empty channels often mean 'not listed', not 'not shown'.",
		Example: strings.Trim(`
  thesportsdb-pp-cli tv-next --team 133604
  thesportsdb-pp-cli tv-next --team 133604 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--team=133604",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tv-next")
			}
			if flagTeam == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--team is required"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			now := time.Now()
			view := tvNextView{TeamID: flagTeam, Channels: make([]tvChannel, 0), Highlights: make([]string, 0)}

			next, err := fetchEvents(ctx, c, "/eventsnext.php", map[string]string{"id": flagTeam})
			if err != nil {
				return err
			}
			if len(next) > 0 {
				v := toEventView(next[0].Event, now, flagTeam)
				view.Next = &v
				data, err := c.Get(ctx, "/lookuptv.php", map[string]string{"id": next[0].Event.IDEvent})
				if err != nil {
					return fmt.Errorf("looking up TV channels: %w", err)
				}
				chans, err := parseTVChannels(data)
				if err != nil {
					return err
				}
				view.Channels = chans
			}

			last, err := fetchEvents(ctx, c, "/eventslast.php", map[string]string{"id": flagTeam})
			if err != nil {
				return err
			}
			if len(last) > 0 {
				e := last[0].Event
				v := toEventView(e, now, flagTeam)
				view.Last = &v
				seen := map[string]bool{}
				if e.StrVideo != "" {
					view.Highlights = append(view.Highlights, e.StrVideo)
					seen[e.StrVideo] = true
				}
				if e.DateEvent != "" {
					data, err := c.Get(ctx, "/eventshighlights.php", map[string]string{"d": e.DateEvent})
					if err != nil {
						return fmt.Errorf("looking up highlights: %w", err)
					}
					links, err := parseHighlights(data, e.IDEvent)
					if err != nil {
						return err
					}
					for _, l := range links {
						if !seen[l] {
							view.Highlights = append(view.Highlights, l)
							seen[l] = true
						}
					}
				}
			}
			if view.Next == nil && view.Last == nil {
				view.Note = "TheSportsDB returned no games for this team; check the ID with 'resolve' or 'teams search'"
			}

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			out := cmd.OutOrStdout()
			if view.Next != nil {
				fmt.Fprintf(out, "Next: %s, %s\n", view.Next.Event, view.Next.KickoffLocal)
				if len(view.Channels) == 0 {
					fmt.Fprintln(out, "  TV: none listed")
				}
				for _, ch := range view.Channels {
					fmt.Fprintf(out, "  TV: %s (%s)\n", ch.Channel, ch.Country)
				}
			}
			if view.Last != nil {
				fmt.Fprintf(out, "Last: %s %s-%s\n", view.Last.Event, view.Last.HomeScore, view.Last.AwayScore)
				if len(view.Highlights) == 0 {
					fmt.Fprintln(out, "  Highlights: none listed")
				}
				for _, h := range view.Highlights {
					fmt.Fprintf(out, "  Highlights: %s\n", h)
				}
			}
			if view.Note != "" {
				fmt.Fprintln(out, view.Note)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagTeam, "team", "", "TheSportsDB team ID, for example 133604 (Arsenal); find it with 'resolve'")
	return cmd
}

// parseTVChannels reads the "tvevent" list of a lookuptv response.
func parseTVChannels(data json.RawMessage) ([]tvChannel, error) {
	var body struct {
		TV json.RawMessage `json:"tvevent"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, fmt.Errorf("decoding TV response: %w", err)
	}
	out := make([]tvChannel, 0)
	var items []struct {
		StrChannel string `json:"strChannel"`
		StrCountry string `json:"strCountry"`
	}
	if len(body.TV) == 0 || json.Unmarshal(body.TV, &items) != nil {
		return out, nil
	}
	for _, it := range items {
		if it.StrChannel != "" {
			out = append(out, tvChannel{Channel: it.StrChannel, Country: it.StrCountry})
		}
	}
	return out, nil
}

// parseHighlights returns the video links for one event from an
// eventshighlights response.
func parseHighlights(data json.RawMessage, eventID string) ([]string, error) {
	var body struct {
		Items json.RawMessage `json:"tvhighlights"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, fmt.Errorf("decoding highlights response: %w", err)
	}
	out := make([]string, 0)
	var items []sportsdb.Event
	if len(body.Items) == 0 || json.Unmarshal(body.Items, &items) != nil {
		return out, nil
	}
	for _, it := range items {
		if it.IDEvent == eventID && it.StrVideo != "" {
			out = append(out, it.StrVideo)
		}
	}
	return out, nil
}
