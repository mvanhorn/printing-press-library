// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command: cross-subreddit rap sheet for one user from the local mirror.

package cli

// pp:data-source local

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// Reddit usernames: 3-20 of letters, digits, _ or - (some old ones are shorter).
var redditUsername = regexp.MustCompile(`^[A-Za-z0-9_-]{1,20}$`)

type rapsheetAction struct {
	Subreddit string  `json:"subreddit"`
	Action    string  `json:"action"`
	Mod       string  `json:"mod"`
	Target    string  `json:"target"`
	AgeHours  float64 `json:"age_hours"`
}

type rapsheetView struct {
	User         string           `json:"user"`
	ModActions   []rapsheetAction `json:"mod_actions"`
	RemovedItems int              `json:"removed_items"`
	BannedIn     []string         `json:"banned_in"`
	Subreddits   []string         `json:"subreddits"`
	TotalActions int              `json:"total_actions"`
	Note         string           `json:"note,omitempty"`
}

func newNovelRapsheetCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "rapsheet <user>",
		Short:       "See a user's full moderation history across every subreddit you moderate before deciding to ban.",
		Long:        "Use this command when weighing a ban and you need one user's cross-sub mod history, joined locally from mod_actions and bans across every sub you moderate. Do NOT use it for public karma; use 'user about' for that. Run 'mod-sync' first.",
		Example:     "  reddit-pp-cli rapsheet spammer_account --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:happy-args": "user=example_user"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rapsheet")
			}
			if len(args) < 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a username is required"))
			}
			user := strings.TrimPrefix(strings.ToLower(args[0]), "u/")

			if !redditUsername.MatchString(user) {
				return usageErr(fmt.Errorf("invalid username %q", args[0]))
			}

			db, ok := openMirror(cmd, flags, "mod-sync --sub <sub>")
			if !ok {
				return nil
			}
			defer db.Close()

			view := rapsheetView{User: args[0]}
			subs := map[string]bool{}
			removed := 0
			for _, m := range mirrorThings(db, "modlog", 0) {
				target := strings.ToLower(sVal(m, "target_author"))
				if target != user {
					continue
				}
				sub := sVal(m, "subreddit")
				action := sVal(m, "action")
				subs[sub] = true
				if strings.Contains(action, "remove") || strings.Contains(action, "spam") {
					removed++
				}
				view.ModActions = append(view.ModActions, rapsheetAction{
					Subreddit: sub,
					Action:    action,
					Mod:       sVal(m, "mod"),
					Target:    sVal(m, "target_fullname"),
					AgeHours:  round1(ageHours(m)),
				})
			}
			for _, m := range mirrorThings(db, "roster", 0) {
				if strings.ToLower(sVal(m, "name")) == user {
					if sub := sVal(m, "subreddit"); sub != "" {
						view.BannedIn = append(view.BannedIn, sub)
						subs[sub] = true
					}
				}
			}
			sort.SliceStable(view.ModActions, func(i, j int) bool {
				return view.ModActions[i].AgeHours < view.ModActions[j].AgeHours
			})
			view.RemovedItems = removed
			view.TotalActions = len(view.ModActions)
			for s := range subs {
				if s != "" {
					view.Subreddits = append(view.Subreddits, s)
				}
			}
			sort.Strings(view.Subreddits)
			sort.Strings(view.BannedIn)
			if view.TotalActions == 0 && len(view.BannedIn) == 0 {
				view.Note = "no local mod history for this user; sync modlog/roster for the subs you moderate, or the user is clean"
			}
			return emitMirror(cmd, flags, view)
		},
	}
	return cmd
}
