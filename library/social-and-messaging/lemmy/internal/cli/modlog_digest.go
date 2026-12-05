// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/internal/cliutil"

	"github.com/spf13/cobra"
)

type modlogDigestView struct {
	Instance    string       `json:"instance"`
	Community   string       `json:"community,omitempty"`
	Since       string       `json:"since"`
	Window      string       `json:"window"`
	Total       int          `json:"total_actions"`
	ByAction    []countEntry `json:"by_action"`
	ByModerator []countEntry `json:"by_moderator"`
	ByCommunity []countEntry `json:"by_community"`
	TopTargets  []countEntry `json:"top_targets"`
	PagesRead   int          `json:"pages_read"`
	Truncated   bool         `json:"truncated"`
}

// modlogTargetKeys names the person an action was taken against, per entry shape.
var modlogTargetKeys = []string{"banned_person", "modded_person", "commenter"}

func newNovelModlogDigestCmd(flags *rootFlags) *cobra.Command {
	var flagCommunityID int64
	var flagCommunity string
	var flagModID int64
	var flagSince string
	var flagPages int
	var flagTop int

	cmd := &cobra.Command{
		Use:   "digest",
		Short: "Count moderation actions over a window, grouped by action type and moderator.",
		Long: strings.Trim(`
Page through the public modlog, newest first, and count every action inside
the --since window: post and comment removals, locks, features, bans,
moderator changes and admin purges. Results are grouped by action type,
moderator, community and the people actions were taken against.

Use this command for counts of moderation actions grouped by type and moderator.
Do NOT use it to read individual modlog entries; use 'modlog' instead.`, "\n"),
		Example: strings.Trim(`
  lemmy-pp-cli modlog digest --since 24h
  lemmy-pp-cli modlog digest --community technology --since 7d --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--since=24h;--pages=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "modlog digest")
			}
			window, err := parseWindow(flagSince)
			if err != nil {
				return usageErr(err)
			}
			if window == 0 {
				return usageErr(fmt.Errorf("--since is required, e.g. --since 7d"))
			}
			if flagPages <= 0 {
				return usageErr(fmt.Errorf("--pages must be >= 1"))
			}
			if flagTop < 0 {
				return usageErr(fmt.Errorf("--top must be >= 0"))
			}
			if flagCommunity != "" && flagCommunityID != 0 {
				return usageErr(fmt.Errorf("pass only one of --community or --community-id"))
			}
			if cliutil.IsDogfoodEnv() && flagPages > 2 {
				flagPages = 2
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			view := modlogDigestView{Instance: c.RequestBaseURL(), Window: flagSince}
			if flagCommunity != "" {
				resp, err := lemmyGet(ctx, c, "/community", map[string]string{"name": flagCommunity})
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				flagCommunityID = jnum(resp, "community_view/community/id")
				if flagCommunityID == 0 {
					return notFoundErr(fmt.Errorf("community %q not found", flagCommunity))
				}
				view.Community = qualifiedName(jmap(resp, "community_view", "community"))
			}
			cutoff := time.Now().UTC().Add(-window)
			view.Since = cutoff.Format(time.RFC3339)

			actions, mods, comms, targets := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
			seen := map[string]bool{}
			const pageSize = 50
			for page := 1; page <= flagPages; page++ {
				params := map[string]string{"limit": strconv.Itoa(pageSize), "page": strconv.Itoa(page)}
				if flagCommunityID != 0 {
					params["community_id"] = strconv.FormatInt(flagCommunityID, 10)
				}
				if flagModID != 0 {
					params["mod_person_id"] = strconv.FormatInt(flagModID, 10)
				}
				resp, err := lemmyGet(ctx, c, "/modlog", params)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				view.PagesRead = page
				more := false
				keys := make([]string, 0, len(resp))
				for k := range resp {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, kind := range keys {
					entries := jarr(resp, kind)
					inWindow := 0
					for _, entry := range entries {
						action, when := modlogAction(entry)
						t, ok := parseLemmyTime(when)
						if !ok || t.Before(cutoff) {
							continue
						}
						inWindow++
						key := kind + ":" + jstr(action, "id")
						if seen[key] {
							continue
						}
						seen[key] = true
						actions[kind]++
						mod := qualifiedName(jmap(entry, "moderator"))
						if mod == "" {
							mod = qualifiedName(jmap(entry, "admin"))
						}
						if mod == "" {
							mod = "(hidden)"
						}
						mods[mod]++
						if comm := qualifiedName(jmap(entry, "community")); comm != "" {
							comms[comm]++
						}
						for _, tk := range modlogTargetKeys {
							if t := qualifiedName(jmap(entry, tk)); t != "" {
								targets[t]++
								break
							}
						}
					}
					// A full page whose entries are all inside the window means
					// older in-window entries may sit on the next page.
					if len(entries) == pageSize && inWindow == len(entries) {
						more = true
					}
				}
				if !more {
					break
				}
				if page == flagPages {
					view.Truncated = true
				}
			}
			for _, n := range actions {
				view.Total += n
			}
			view.ByAction = sortedCounts(actions)
			view.ByModerator = topN(sortedCounts(mods), flagTop)
			view.ByCommunity = topN(sortedCounts(comms), flagTop)
			view.TopTargets = topN(sortedCounts(targets), flagTop)

			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				scope := view.Instance
				if view.Community != "" {
					scope = view.Community
				}
				fmt.Fprintf(w, "%d moderation actions in %s since %s\n", view.Total, scope, view.Since)
				for _, sec := range []struct {
					title string
					list  []countEntry
				}{{"By action", view.ByAction}, {"By moderator", view.ByModerator}, {"By community", view.ByCommunity}, {"Most actioned people", view.TopTargets}} {
					if len(sec.list) == 0 {
						continue
					}
					fmt.Fprintf(w, "\n%s:\n", sec.title)
					for _, e := range sec.list {
						fmt.Fprintf(w, "  %-40s %d\n", e.Name, e.Count)
					}
				}
				if view.Truncated {
					fmt.Fprintf(w, "\n(stopped after %d pages; raise --pages for a complete count)\n", view.PagesRead)
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().Int64Var(&flagCommunityID, "community-id", 0, "Only actions in this community id")
	cmd.Flags().StringVar(&flagCommunity, "community", "", "Only actions in this community name, e.g. technology or linux@lemmy.ml")
	cmd.Flags().Int64Var(&flagModID, "mod-person-id", 0, "Only actions by this moderator (person id)")
	cmd.Flags().StringVar(&flagSince, "since", "7d", "Time window to count, e.g. 24h, 7d, 2w")
	cmd.Flags().IntVar(&flagPages, "pages", 5, "Maximum modlog pages to read (50 entries per action type per page)")
	cmd.Flags().IntVar(&flagTop, "top", 10, "Rows to keep in the moderator, community and target breakdowns (0 for all)")
	return cmd
}

// modlogAction finds the action record (mod_* or admin_purge_*) inside a
// modlog entry and returns it with its when_ timestamp.
func modlogAction(entry map[string]any) (map[string]any, string) {
	for k, v := range entry {
		obj, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "mod_") || strings.HasPrefix(k, "admin_") {
			if when, ok := obj["when_"].(string); ok {
				return obj, when
			}
		}
	}
	return map[string]any{}, ""
}
