// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/internal/cliutil"

	"github.com/spf13/cobra"
)

type packMember struct {
	DID            string `json:"did"`
	Handle         string `json:"handle"`
	DisplayName    string `json:"display_name,omitempty"`
	FollowersCount int    `json:"followers_count"`
	PostsCount     int    `json:"posts_count"`
	CreatedAt      string `json:"created_at,omitempty"`
}

type packMembersView struct {
	StarterPack   string         `json:"starter_pack"`
	Name          string         `json:"name"`
	Creator       string         `json:"creator"`
	List          string         `json:"list"`
	ListItemCount int            `json:"list_item_count"`
	JoinedAllTime int            `json:"joined_all_time"`
	JoinedWeek    int            `json:"joined_week"`
	ScannedPages  int            `json:"scanned_pages"`
	Complete      bool           `json:"complete"`
	Note          string         `json:"note,omitempty"`
	Members       []packMember   `json:"members"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
}

func newNovelStarterpackMembersCmd(flags *rootFlags) *cobra.Command {
	var limit, maxPages int

	cmd := &cobra.Command{
		Use:   "members [starter-pack-url-or-at-uri]",
		Short: "Get the full member roster of a starter pack, enriched with follower and post counts.",
		Long: "Use this command for an enriched member roster of a starter pack. " +
			"Do NOT use it for starter pack metadata; use 'starterpack get' instead.\n\n" +
			"Accepts a bsky.app/starter-pack URL or an AT-URI. Reads the pack's member list, looks up every " +
			"member's follower and post counts, and sorts by followers.",
		Example: strings.Trim(`
  bluesky-pp-cli starterpack members at://did:plc:z72i7hdynmk6r22z27h6tvur/app.bsky.graph.starterpack/3mzdvli2fkq23 --agent
  bluesky-pp-cli starterpack members https://bsky.app/starter-pack/bsky.app/3mzdvli2fkq23 --limit 10`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "pack=at://did:plc:z72i7hdynmk6r22z27h6tvur/app.bsky.graph.starterpack/3mzdvli2fkq23;--limit=10;--max-pages=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "starterpack members")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one starter pack URL or AT-URI"))
			}
			uri, err := normalizeStarterPackURI(args[0])
			if err != nil {
				return usageErr(err)
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 or more"))
			}
			maxPages = capPages(maxPages)
			if cliutil.IsDogfoodEnv() {
				maxPages = 1
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// No whole-command deadline: paging can take many requests, and
			// the client already applies --timeout to each one.
			ctx := cmd.Context()

			raw, err := xrpcGet(ctx, c, "app.bsky.graph.getStarterPack", map[string]string{"starterPack": uri})
			if err != nil {
				return fmt.Errorf("fetching starter pack %s: %w", uri, err)
			}
			var sp struct {
				StarterPack struct {
					URI     string      `json:"uri"`
					Creator bskyProfile `json:"creator"`
					Record  struct {
						Name string `json:"name"`
					} `json:"record"`
					JoinedAllTimeCount int `json:"joinedAllTimeCount"`
					JoinedWeekCount    int `json:"joinedWeekCount"`
					List               *struct {
						URI           string `json:"uri"`
						ListItemCount int    `json:"listItemCount"`
					} `json:"list"`
				} `json:"starterPack"`
			}
			if err := json.Unmarshal(raw, &sp); err != nil {
				return fmt.Errorf("decoding starter pack: %w", err)
			}
			if sp.StarterPack.List == nil || sp.StarterPack.List.URI == "" {
				return fmt.Errorf("starter pack %s has no member list", uri)
			}
			view := packMembersView{
				StarterPack: sp.StarterPack.URI, Name: sp.StarterPack.Record.Name, Creator: sp.StarterPack.Creator.Handle,
				List: sp.StarterPack.List.URI, ListItemCount: sp.StarterPack.List.ListItemCount,
				JoinedAllTime: sp.StarterPack.JoinedAllTimeCount, JoinedWeek: sp.StarterPack.JoinedWeekCount,
				Members: make([]packMember, 0),
			}

			dids := make([]string, 0)
			seen := map[string]bool{}
			cursor := ""
			for view.ScannedPages < maxPages {
				params := map[string]string{"list": view.List, "limit": "100"}
				if cursor != "" {
					params["cursor"] = cursor
				}
				raw, err := xrpcGet(ctx, c, "app.bsky.graph.getList", params)
				if err != nil {
					return fmt.Errorf("fetching list %s: %w", view.List, err)
				}
				view.ScannedPages++
				var env struct {
					Items []struct {
						Subject bskyProfile `json:"subject"`
					} `json:"items"`
					Cursor string `json:"cursor"`
				}
				if err := json.Unmarshal(raw, &env); err != nil {
					return fmt.Errorf("decoding list: %w", err)
				}
				for _, it := range env.Items {
					if it.Subject.DID != "" && !seen[it.Subject.DID] {
						seen[it.Subject.DID] = true
						dids = append(dids, it.Subject.DID)
					}
				}
				if env.Cursor == "" {
					view.Complete = true
					break
				}
				cursor = env.Cursor
			}

			profiles, err := fetchProfiles(ctx, c, dids)
			if err != nil {
				view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "profiles", Error: err.Error()})
				view.Complete = false
				view.Note = fmt.Sprintf("profile lookup failed for some members, so %d of %d listed members are shown; run again to retry", len(profiles), len(dids))
			} else if !view.Complete {
				view.Note = fmt.Sprintf("read %d list pages without reaching the end; raise --max-pages for the full roster", view.ScannedPages)
			}
			for _, did := range dids {
				p, ok := profiles[did]
				if !ok {
					continue
				}
				view.Members = append(view.Members, packMember{
					DID: p.DID, Handle: p.Handle, DisplayName: p.DisplayName,
					FollowersCount: p.FollowersCount, PostsCount: p.PostsCount, CreatedAt: p.CreatedAt,
				})
			}
			sort.SliceStable(view.Members, func(i, j int) bool {
				return view.Members[i].FollowersCount > view.Members[j].FollowersCount
			})
			if limit > 0 && len(view.Members) > limit {
				view.Members = view.Members[:limit]
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s by @%s: %d members, %d joined all time (%d this week)\n", terminalText(w, view.Name), terminalText(w, view.Creator), view.ListItemCount, view.JoinedAllTime, view.JoinedWeek)
			if view.Note != "" {
				fmt.Fprintln(w, view.Note)
			}
			for i, m := range view.Members {
				fmt.Fprintf(w, "%3d. @%-32s %8d followers %7d posts\n", i+1, terminalText(w, m.Handle), m.FollowersCount, m.PostsCount)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum members to return (0 for all)")
	cmd.Flags().IntVar(&maxPages, "max-pages", 2, "Maximum list pages (100 members each) to read")
	return cmd
}
