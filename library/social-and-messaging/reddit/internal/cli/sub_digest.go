// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command: subreddit health digest from the local mirror.

package cli

// pp:data-source local

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

var subredditName = regexp.MustCompile(`^[A-Za-z0-9_]{1,21}$`)

type authorCount struct {
	Author string `json:"author"`
	Posts  int    `json:"posts"`
}

type subDigestView struct {
	Subreddit     string        `json:"subreddit"`
	Posts         int           `json:"posts"`
	PostsPerDay   float64       `json:"posts_per_day"`
	SpanDays      float64       `json:"span_days"`
	TopAuthors    []authorCount `json:"top_authors"`
	ModqueueDepth int           `json:"modqueue_depth"`
	RemovalRate   float64       `json:"removal_rate"`
	Removed       int           `json:"removed_in_modlog"`
	Note          string        `json:"note,omitempty"`
}

func newNovelSubDigestCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "sub-digest <subreddit>",
		Short:       "Posts per day, top authors, removal rate, and modqueue depth for a subreddit from the local mirror.",
		Long:        "Use this command for a quick health read on a subreddit you moderate, joined from synced posts, modqueue, and modlog. Run 'mod-sync --resources posts,modqueue,modlog --sub <sub>' first.",
		Example:     "  reddit-pp-cli sub-digest mysubreddit --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:happy-args": "subreddit=test"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "sub-digest")
			}
			if len(args) < 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a subreddit name is required"))
			}
			sub := strings.TrimPrefix(args[0], "r/")

			if !subredditName.MatchString(sub) {
				return usageErr(fmt.Errorf("invalid subreddit name %q", args[0]))
			}

			db, ok := openMirror(cmd, flags, "mod-sync --resources posts,modqueue,modlog --sub "+sub)
			if !ok {
				return nil
			}
			defer db.Close()

			view := subDigestView{Subreddit: sub}
			authors := map[string]int{}
			var minH, maxH float64 = -1, -1
			for _, m := range mirrorThings(db, "subreddit", 0) {
				if !strings.EqualFold(sVal(m, "subreddit"), sub) {
					continue
				}
				view.Posts++
				if a := sVal(m, "author"); a != "" {
					authors[a]++
				}
				if ah := ageHours(m); ah >= 0 {
					if minH < 0 || ah < minH {
						minH = ah
					}
					if maxH < 0 || ah > maxH {
						maxH = ah
					}
				}
			}
			for _, m := range mirrorThings(db, "modqueue", 0) {
				if strings.EqualFold(sVal(m, "subreddit"), sub) {
					view.ModqueueDepth++
				}
			}
			for _, m := range mirrorThings(db, "modlog", 0) {
				if !strings.EqualFold(sVal(m, "subreddit"), sub) {
					continue
				}
				action := sVal(m, "action")
				if strings.Contains(action, "remove") || strings.Contains(action, "spam") {
					view.Removed++
				}
			}
			if maxH > minH && minH >= 0 {
				view.SpanDays = round1((maxH - minH) / 24)
			}
			if view.SpanDays > 0 {
				view.PostsPerDay = round1(float64(view.Posts) / view.SpanDays)
			}
			if view.Posts > 0 {
				view.RemovalRate = round1(float64(view.Removed) / float64(view.Posts))
			}
			top := make([]authorCount, 0, len(authors))
			for a, c := range authors {
				top = append(top, authorCount{Author: a, Posts: c})
			}
			sort.SliceStable(top, func(i, j int) bool { return top[i].Posts > top[j].Posts })
			if len(top) > 10 {
				top = top[:10]
			}
			view.TopAuthors = top
			if view.Posts == 0 && view.ModqueueDepth == 0 && view.Removed == 0 {
				view.Note = "no synced data for this subreddit; run 'reddit-pp-cli mod-sync --resources posts,modqueue,modlog --sub " + sub + "' first"
			}
			return emitMirror(cmd, flags, view)
		},
	}
	return cmd
}
