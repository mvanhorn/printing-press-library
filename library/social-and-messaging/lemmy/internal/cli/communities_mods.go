// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/internal/cliutil"

	"github.com/spf13/cobra"
)

type communityModRow struct {
	Moderator     string   `json:"moderator"`
	DisplayName   string   `json:"display_name,omitempty"`
	PersonID      int64    `json:"person_id"`
	AccountSince  string   `json:"account_since"`
	Banned        bool     `json:"banned"`
	Bot           bool     `json:"bot_account"`
	PostCount     int64    `json:"post_count"`
	CommentCount  int64    `json:"comment_count"`
	ModeratesN    int      `json:"moderates_count"`
	AlsoModerates []string `json:"also_moderates"`
	Error         string   `json:"error,omitempty"`
}

type communityModsView struct {
	Community  string            `json:"community"`
	Moderators []communityModRow `json:"moderators"`
	Truncated  bool              `json:"truncated"`
}

func newNovelCommunitiesModsCmd(flags *rootFlags) *cobra.Command {
	var flagLimit int
	var flagAlso int

	cmd := &cobra.Command{
		Use:   "mods <community>",
		Short: "List a community's moderators with their activity, account age and the other communities they moderate.",
		Long: strings.Trim(`
List the moderators of a community, then look up each moderator's profile to
show their post and comment counts, account age, ban and bot flags, and the
other communities they moderate.`, "\n"),
		Example: strings.Trim(`
  lemmy-pp-cli communities mods technology --agent
  lemmy-pp-cli communities mods linux@lemmy.ml --limit 5`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "community=technology;--limit=3",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "communities mods")
			}
			if len(args) != 1 {
				return usageErr(fmt.Errorf("mods takes exactly one community name, e.g. 'communities mods technology'"))
			}
			if flagLimit < 0 || flagAlso < 0 {
				return usageErr(fmt.Errorf("--limit and --also must be >= 0"))
			}
			if cliutil.IsDogfoodEnv() && (flagLimit == 0 || flagLimit > 5) {
				flagLimit = 5
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			resp, err := lemmyGet(ctx, c, "/community", map[string]string{"name": strings.TrimPrefix(args[0], "!")})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			community := jmap(resp, "community_view", "community")
			if community == nil {
				return notFoundErr(fmt.Errorf("community %q not found", args[0]))
			}
			view := communityModsView{Community: qualifiedName(community), Moderators: []communityModRow{}}
			self := view.Community
			mods := jarr(resp, "moderators")
			if flagLimit > 0 && len(mods) > flagLimit {
				view.Truncated = true
				mods = mods[:flagLimit]
			}
			for _, m := range mods {
				person := jmap(m, "moderator")
				row := communityModRow{
					Moderator:     qualifiedName(person),
					DisplayName:   jstr(person, "display_name"),
					PersonID:      jnum(person, "id"),
					AccountSince:  jstr(person, "published"),
					Banned:        jbool(person, "banned"),
					Bot:           jbool(person, "bot_account"),
					AlsoModerates: []string{},
				}
				detail, err := lemmyGet(ctx, c, "/user", map[string]string{"person_id": strconv.FormatInt(row.PersonID, 10), "limit": "1"})
				if err != nil {
					if apiErrorCode(err) == "" {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					row.Error = apiErrorCode(err)
					view.Moderators = append(view.Moderators, row)
					continue
				}
				row.PostCount = jnum(detail, "person_view/counts/post_count")
				row.CommentCount = jnum(detail, "person_view/counts/comment_count")
				moderates := jarr(detail, "moderates")
				row.ModeratesN = len(moderates)
				for _, mm := range moderates {
					name := qualifiedName(jmap(mm, "community"))
					if name == "" || name == self {
						continue
					}
					if flagAlso > 0 && len(row.AlsoModerates) >= flagAlso {
						break
					}
					row.AlsoModerates = append(row.AlsoModerates, name)
				}
				view.Moderators = append(view.Moderators, row)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				table := make([]map[string]any, 0, len(view.Moderators))
				for _, r := range view.Moderators {
					table = append(table, map[string]any{
						"moderator": r.Moderator, "posts": r.PostCount, "comments": r.CommentCount,
						"moderates": r.ModeratesN, "since": firstN(r.AccountSince, 10), "banned": r.Banned,
					})
				}
				if len(table) == 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "%s lists no moderators\n", view.Community)
					return nil
				}
				return printAutoTable(cmd.OutOrStdout(), table)
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().IntVar(&flagLimit, "limit", 25, "Maximum moderators to look up (0 for all; each needs one profile request)")
	cmd.Flags().IntVar(&flagAlso, "also", 10, "Maximum other moderated communities to list per moderator (0 for all)")
	return cmd
}

// firstN keeps the first n runes of s without adding an ellipsis.
func firstN(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
