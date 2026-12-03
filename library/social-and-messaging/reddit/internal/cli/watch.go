// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command: offline regex/keyword scan over synced posts and comments.

package cli

// pp:data-source local

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type watchMatch struct {
	Fullname  string  `json:"fullname"`
	Kind      string  `json:"kind"`
	Subreddit string  `json:"subreddit"`
	Author    string  `json:"author"`
	Snippet   string  `json:"snippet"`
	AgeHours  float64 `json:"age_hours"`
}

type watchView struct {
	Pattern      string       `json:"pattern"`
	Matches      []watchMatch `json:"matches"`
	Count        int          `json:"count"`
	ScannedItems int          `json:"scanned_items"`
	Note         string       `json:"note,omitempty"`
}

func newNovelWatchCmd(flags *rootFlags) *cobra.Command {
	var caseSensitive bool
	var limit int
	cmd := &cobra.Command{
		Use:         "watch <pattern>",
		Short:       "Regex/keyword scan over synced new posts and comments to catch policy terms across subs.",
		Long:        "Use this command to catch policy or spam terms across synced content (the pattern is a Go regular expression). Do NOT use it for live streaming; sync first. Reads posts, subreddit listings, and comments from the local mirror.",
		Example:     "  reddit-pp-cli watch 'buy now|discord\\.gg' --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:happy-args": "pattern=buy now", "pp:no-error-path-probe": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "watch")
			}
			if len(args) < 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a keyword or regex pattern is required"))
			}
			pat := args[0]
			if !caseSensitive {
				pat = "(?i)" + pat
			}
			re, err := regexp.Compile(pat)
			if err != nil {
				return usageErr(fmt.Errorf("invalid pattern %q: %w", args[0], err))
			}

			db, ok := openMirror(cmd, flags, "mod-sync --resources posts --sub <sub>")
			if !ok {
				return nil
			}
			defer db.Close()

			view := watchView{Pattern: args[0]}
			for _, rt := range []string{"post", "subreddit", "comment"} {
				for _, m := range mirrorThings(db, rt, 0) {
					view.ScannedItems++
					hay := sVal(m, "title") + "\n" + sVal(m, "selftext") + "\n" + sVal(m, "body")
					loc := re.FindStringIndex(hay)
					if loc == nil {
						continue
					}
					view.Matches = append(view.Matches, watchMatch{
						Fullname:  sVal(m, "name"),
						Kind:      thingKind(m),
						Subreddit: sVal(m, "subreddit"),
						Author:    sVal(m, "author"),
						Snippet:   snippet(hay, loc[0], loc[1]),
						AgeHours:  round1(ageHours(m)),
					})
				}
			}
			sort.SliceStable(view.Matches, func(i, j int) bool { return view.Matches[i].AgeHours < view.Matches[j].AgeHours })
			if limit > 0 && len(view.Matches) > limit {
				view.Matches = view.Matches[:limit]
			}
			view.Count = len(view.Matches)
			if view.ScannedItems == 0 {
				view.Note = "nothing synced to scan; run 'reddit-pp-cli mod-sync --resources posts --sub <sub>' first"
			}
			return emitMirror(cmd, flags, view)
		},
	}
	cmd.Flags().BoolVar(&caseSensitive, "case-sensitive", false, "Match case-sensitively (default: case-insensitive)")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum matches to return (0 = all)")
	return cmd
}

// snippet returns up to ~80 chars of context around a match.
func snippet(s string, start, end int) string {
	lo := start - 30
	if lo < 0 {
		lo = 0
	}
	hi := end + 30
	if hi > len(s) {
		hi = len(s)
	}
	return strings.TrimSpace(strings.ReplaceAll(s[lo:hi], "\n", " "))
}
