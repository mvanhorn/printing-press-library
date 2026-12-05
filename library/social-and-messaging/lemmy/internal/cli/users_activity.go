// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/internal/cliutil"

	"github.com/spf13/cobra"
)

type activityCommunity struct {
	Community  string `json:"community"`
	Posts      int    `json:"posts"`
	Comments   int    `json:"comments"`
	PostScore  int64  `json:"post_score"`
	CommScore  int64  `json:"comment_score"`
	LastActive string `json:"last_active"`
}

type activityItem struct {
	Kind      string `json:"kind"`
	ID        int64  `json:"id"`
	Score     int64  `json:"score"`
	Community string `json:"community"`
	Text      string `json:"text"`
	Published string `json:"published"`
	APID      string `json:"ap_id,omitempty"`
}

type userActivityView struct {
	User          string              `json:"user"`
	DisplayName   string              `json:"display_name,omitempty"`
	AccountSince  string              `json:"account_since"`
	Banned        bool                `json:"banned"`
	Bot           bool                `json:"bot_account"`
	TotalPosts    int64               `json:"total_posts"`
	TotalComments int64               `json:"total_comments"`
	SampledPosts  int                 `json:"sampled_posts"`
	SampledComms  int                 `json:"sampled_comments"`
	FirstSeen     string              `json:"first_in_sample"`
	LastSeen      string              `json:"last_in_sample"`
	Moderates     []string            `json:"moderates"`
	Communities   []activityCommunity `json:"communities"`
	TopItems      []activityItem      `json:"top_items"`
}

func newNovelUsersActivityCmd(flags *rootFlags) *cobra.Command {
	var flagPages int
	var flagTop int

	cmd := &cobra.Command{
		Use:   "activity <username>",
		Short: "Summarize where a user posts and comments, with counts, score totals and top-scored items overall.",
		Long: strings.Trim(`
Page through a user's newest posts and comments and group them by community:
how many posts and comments, score totals, and when they were last active
there. Also lists their top-scored items, lifetime totals, account age and the
communities they moderate. Remote users use name@instance.

Use this command for a digest of where and how much a user posts.
Do NOT use it to fetch the raw profile; use 'users' instead.`, "\n"),
		Example: strings.Trim(`
  lemmy-pp-cli users activity lwCET --agent
  lemmy-pp-cli users activity dessalines@lemmy.ml --pages 5`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "username=lwCET;--pages=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "users activity")
			}
			if len(args) != 1 {
				return usageErr(fmt.Errorf("activity takes exactly one username, e.g. 'users activity lwCET'"))
			}
			if flagPages <= 0 || flagTop < 0 {
				return usageErr(fmt.Errorf("--pages must be >= 1 and --top >= 0"))
			}
			if cliutil.IsDogfoodEnv() && flagPages > 1 {
				flagPages = 1
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			username := strings.TrimPrefix(args[0], "@")
			view := userActivityView{Moderates: []string{}, Communities: []activityCommunity{}, TopItems: []activityItem{}}
			byComm := map[string]*activityCommunity{}
			var items []activityItem
			const pageSize = 50
			for page := 1; page <= flagPages; page++ {
				resp, err := lemmyGet(ctx, c, "/user", map[string]string{
					"username": username, "sort": "New", "limit": strconv.Itoa(pageSize), "page": strconv.Itoa(page),
				})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if page == 1 {
					pv := jmap(resp, "person_view")
					if pv == nil {
						return notFoundErr(fmt.Errorf("user %q not found", username))
					}
					view.User = qualifiedName(jmap(pv, "person"))
					view.DisplayName = jstr(pv, "person/display_name")
					view.AccountSince = jstr(pv, "person/published")
					view.Banned = jbool(pv, "person/banned")
					view.Bot = jbool(pv, "person/bot_account")
					view.TotalPosts = jnum(pv, "counts/post_count")
					view.TotalComments = jnum(pv, "counts/comment_count")
					for _, m := range jarr(resp, "moderates") {
						if n := qualifiedName(jmap(m, "community")); n != "" {
							view.Moderates = append(view.Moderates, n)
						}
					}
				}
				posts, comments := jarr(resp, "posts"), jarr(resp, "comments")
				for _, p := range posts {
					it := activityItem{Kind: "post", ID: jnum(p, "post/id"), Score: jnum(p, "counts/score"), Community: qualifiedName(jmap(p, "community")), Text: jstr(p, "post/name"), Published: jstr(p, "post/published"), APID: jstr(p, "post/ap_id")}
					items = append(items, it)
					ac := activityBucket(byComm, it.Community)
					ac.Posts++
					ac.PostScore += it.Score
					ac.LastActive = maxStr(ac.LastActive, it.Published)
					view.SampledPosts++
				}
				for _, cm := range comments {
					it := activityItem{Kind: "comment", ID: jnum(cm, "comment/id"), Score: jnum(cm, "counts/score"), Community: qualifiedName(jmap(cm, "community")), Text: truncateText(jstr(cm, "comment/content"), 200), Published: jstr(cm, "comment/published"), APID: jstr(cm, "comment/ap_id")}
					items = append(items, it)
					ac := activityBucket(byComm, it.Community)
					ac.Comments++
					ac.CommScore += it.Score
					ac.LastActive = maxStr(ac.LastActive, it.Published)
					view.SampledComms++
				}
				if len(posts) < pageSize && len(comments) < pageSize {
					break
				}
			}
			for _, it := range items {
				if view.FirstSeen == "" || it.Published < view.FirstSeen {
					view.FirstSeen = it.Published
				}
				view.LastSeen = maxStr(view.LastSeen, it.Published)
			}
			for _, ac := range byComm {
				view.Communities = append(view.Communities, *ac)
			}
			sort.Slice(view.Communities, func(i, j int) bool {
				a, b := view.Communities[i], view.Communities[j]
				if a.Posts+a.Comments != b.Posts+b.Comments {
					return a.Posts+a.Comments > b.Posts+b.Comments
				}
				return a.Community < b.Community
			})
			sort.SliceStable(items, func(i, j int) bool { return items[i].Score > items[j].Score })
			if flagTop > 0 && len(items) > flagTop {
				items = items[:flagTop]
			}
			view.TopItems = append(view.TopItems, items...)

			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s: %d posts, %d comments lifetime (sampled %d posts, %d comments)\n", view.User, view.TotalPosts, view.TotalComments, view.SampledPosts, view.SampledComms)
				if len(view.Moderates) > 0 {
					fmt.Fprintf(w, "Moderates: %s\n", strings.Join(view.Moderates, ", "))
				}
				fmt.Fprintln(w)
				table := make([]map[string]any, 0, len(view.Communities))
				for _, ac := range view.Communities {
					table = append(table, map[string]any{"community": ac.Community, "posts": ac.Posts, "comments": ac.Comments, "score": ac.PostScore + ac.CommScore, "last_active": firstN(ac.LastActive, 10)})
				}
				if len(table) == 0 {
					fmt.Fprintln(w, "no recent posts or comments")
					return nil
				}
				return printAutoTable(w, table)
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().IntVar(&flagPages, "pages", 3, "Pages of history to sample (50 posts and 50 comments per page)")
	cmd.Flags().IntVar(&flagTop, "top", 5, "Top-scored items to list (0 for all sampled)")
	return cmd
}

func activityBucket(m map[string]*activityCommunity, name string) *activityCommunity {
	if name == "" {
		name = "(unknown)"
	}
	if m[name] == nil {
		m[name] = &activityCommunity{Community: name}
	}
	return m[name]
}

func maxStr(a, b string) string {
	if b > a {
		return b
	}
	return a
}
