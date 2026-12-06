// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/lobsters"
)

type radarFailure struct {
	Feed  string `json:"feed"`
	Error string `json:"error"`
}

type radarView struct {
	Feeds         []string                `json:"feeds"`
	Stories       []lobsters.MatchedStory `json:"stories"`
	FetchFailures []radarFailure          `json:"fetch_failures,omitempty"`
	EmptyFeeds    []string                `json:"empty_feeds,omitempty"`
}

func newNovelRadarCmd(flags *rootFlags) *cobra.Command {
	var tags, domains, users string
	var since string
	var sortBy string
	var limit int

	cmd := &cobra.Command{
		Use:   "radar",
		Short: "One deduplicated list across the tags, domains and users you follow",
		Long: "Use this command to merge several tag, domain and user feeds into one deduplicated list. " +
			"Do NOT use it for a single tag; use 'tags stories' instead.\n\n" +
			"radar fetches each followed tag, domain and user feed, removes duplicate stories by short_id, " +
			"records which feeds matched each story (matched_by), keeps stories from the last 30 days by default (--since; 'all' for no limit), and sorts by score or newest.",
		Example: strings.Trim(`
  lobsters-pp-cli radar --tags go,rust --users jcs
  lobsters-pp-cli radar --tags go,rust --users jcs --agent
  lobsters-pp-cli radar --tags security --since 3d --sort new`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--tags=go,rust;--users=jcs",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "radar")
			}
			tagList, domainList, userList := splitCSV(tags), splitCSV(domains), splitCSV(users)
			if len(tagList)+len(domainList)+len(userList) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass at least one of --tags, --domains or --users"))
			}
			if sortBy != "score" && sortBy != "new" {
				return usageErr(fmt.Errorf("--sort must be score or new, got %q", sortBy))
			}
			var cutoff time.Time
			if since != "" && since != "all" {
				d, err := cliutil.ParseDurationLoose(since)
				if err != nil || d <= 0 {
					return usageErr(fmt.Errorf("invalid --since %q (use a positive age like 24h, 3d, 1w)", since))
				}
				cutoff = time.Now().Add(-d)
			}
			type feedReq struct{ label, path string }
			reqs := make([]feedReq, 0)
			for _, t := range tagList {
				reqs = append(reqs, feedReq{"tag:" + t, "/t/" + cliutil.EscapePathParam(t) + "/page/1.json"})
			}
			for _, d := range domainList {
				reqs = append(reqs, feedReq{"domain:" + d, "/domains/" + cliutil.EscapePathParam(d) + "/page/1.json"})
			}
			for _, u := range userList {
				u = strings.TrimPrefix(u, "~")
				reqs = append(reqs, feedReq{"user:" + u, "/~" + cliutil.EscapePathParam(u) + "/stories/page/1.json"})
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := radarView{Feeds: make([]string, 0, len(reqs)), Stories: make([]lobsters.MatchedStory, 0)}
			results := make([]lobsters.FeedResult, 0, len(reqs))
			var firstErr error
			for _, r := range reqs {
				view.Feeds = append(view.Feeds, r.label)
				stories, err := fetchLobstersStories(cmd.Context(), c, r.path)
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					view.FetchFailures = append(view.FetchFailures, radarFailure{Feed: r.label, Error: err.Error()})
					continue
				}
				results = append(results, lobsters.FeedResult{Label: r.label, Stories: stories})
			}
			if len(results) == 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "all %d feeds failed\n", len(reqs))
				return classifyAPIError(cmd.OutOrStdout(), firstErr, flags)
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d feeds failed; results merge the remaining %d\n", len(view.FetchFailures), len(reqs), len(results))
			}
			view.Stories = lobsters.MergeFeeds(results, cutoff, sortBy)
			contributed := map[string]bool{}
			for _, st := range view.Stories {
				for _, label := range st.MatchedBy {
					contributed[label] = true
				}
			}
			for _, r := range results {
				if !contributed[r.Label] {
					view.EmptyFeeds = append(view.EmptyFeeds, r.Label)
				}
			}
			if len(view.EmptyFeeds) > 0 {
				window := "the --since window"
				if since != "" && since != "all" {
					window = "the last " + since
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "note: %s had no stories in %s; pass --since all to include older stories\n", strings.Join(view.EmptyFeeds, ", "), window)
			}
			if limit > 0 && len(view.Stories) > limit {
				view.Stories = view.Stories[:limit]
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			if len(view.Stories) == 0 {
				fmt.Fprintln(w, "No stories matched the followed feeds in this window.")
				return nil
			}
			for _, s := range view.Stories {
				fmt.Fprintf(w, "%-7s %+4d %3dc  %s\n        matched: %s\n", s.ShortID, s.Score, s.CommentCount, s.Title, strings.Join(s.MatchedBy, ", "))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&tags, "tags", "", "Comma-separated tags to follow, e.g. go,rust")
	cmd.Flags().StringVar(&domains, "domains", "", "Comma-separated link domains to follow, e.g. github.com")
	cmd.Flags().StringVar(&users, "users", "", "Comma-separated usernames whose submissions to follow")
	cmd.Flags().StringVar(&since, "since", "30d", "Only stories newer than this age, e.g. 24h, 3d, 1w; 'all' disables the age filter")
	cmd.Flags().StringVar(&sortBy, "sort", "score", "Sort order: score (highest first) or new (newest first)")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum stories to return (0 = all)")
	return cmd
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newNovelRadarCmd(flags))
	})
}
