// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type communityCompareRow struct {
	Query           string `json:"query"`
	Community       string `json:"community"`
	Title           string `json:"title"`
	Subscribers     int64  `json:"subscribers"`
	LocalSubs       int64  `json:"subscribers_local"`
	Posts           int64  `json:"posts"`
	Comments        int64  `json:"comments"`
	ActiveDay       int64  `json:"users_active_day"`
	ActiveWeek      int64  `json:"users_active_week"`
	ActiveMonth     int64  `json:"users_active_month"`
	Moderators      int    `json:"moderators"`
	Published       string `json:"published"`
	NSFW            bool   `json:"nsfw"`
	PostingModsOnly bool   `json:"posting_restricted_to_mods"`
	Error           string `json:"error,omitempty"`
}

func newNovelCommunitiesCompareCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compare <community> <community> [community...]",
		Short: "Compare subscribers, activity and moderator counts for several communities side by side, across instances.",
		Long: strings.Trim(`
Look up two or more communities and show their size and activity side by
side: subscribers, posts, comments, active users per day, week and month,
moderator count and age. Remote communities use name@instance and are read
through the configured instance.

Use this command to compare stats across two or more communities.
Do NOT use it for one community's full details; use 'communities get' instead.`, "\n"),
		Example: strings.Trim(`
  lemmy-pp-cli communities compare technology linux@lemmy.ml --agent
  lemmy-pp-cli communities compare worldnews news politics`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "first=technology;second=linux@lemmy.ml",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "communities compare")
			}
			if len(args) < 2 {
				return usageErr(fmt.Errorf("compare needs at least two community names, e.g. 'communities compare technology linux@lemmy.ml'"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			rows := make([]communityCompareRow, 0, len(args))
			found := 0
			for _, name := range args {
				row := communityCompareRow{Query: name}
				resp, err := lemmyGet(cmd.Context(), c, "/community", map[string]string{"name": strings.TrimPrefix(name, "!")})
				if err != nil {
					if apiErrorCode(err) == "" {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					row.Error = apiErrorCode(err)
					rows = append(rows, row)
					continue
				}
				cv := jmap(resp, "community_view")
				row.Community = qualifiedName(jmap(cv, "community"))
				row.Title = jstr(cv, "community/title")
				row.Subscribers = jnum(cv, "counts/subscribers")
				row.LocalSubs = jnum(cv, "counts/subscribers_local")
				row.Posts = jnum(cv, "counts/posts")
				row.Comments = jnum(cv, "counts/comments")
				row.ActiveDay = jnum(cv, "counts/users_active_day")
				row.ActiveWeek = jnum(cv, "counts/users_active_week")
				row.ActiveMonth = jnum(cv, "counts/users_active_month")
				row.Moderators = len(jarr(resp, "moderators"))
				row.Published = jstr(cv, "community/published")
				row.NSFW = jbool(cv, "community/nsfw")
				row.PostingModsOnly = jbool(cv, "community/posting_restricted_to_mods")
				rows = append(rows, row)
				found++
			}
			if found == 0 {
				return notFoundErr(fmt.Errorf("none of the communities were found on %s", c.RequestBaseURL()))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				table := make([]map[string]any, 0, len(rows))
				for _, r := range rows {
					if r.Error != "" {
						table = append(table, map[string]any{"community": r.Query, "subscribers": "-", "posts": "-", "comments": "-", "active_week": "-", "active_month": "-", "mods": "-", "note": r.Error})
						continue
					}
					table = append(table, map[string]any{"community": r.Community, "subscribers": r.Subscribers, "posts": r.Posts, "comments": r.Comments, "active_week": r.ActiveWeek, "active_month": r.ActiveMonth, "mods": r.Moderators, "note": ""})
				}
				return printAutoTable(cmd.OutOrStdout(), table)
			}
			return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
		},
	}
	return cmd
}
