// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command: time-windowed footprint of your own activity from the mirror.

package cli

// pp:data-source local

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/cliutil"
)

type footprintItem struct {
	Fullname  string  `json:"fullname"`
	Kind      string  `json:"kind"`
	Subreddit string  `json:"subreddit"`
	Title     string  `json:"title"`
	Score     float64 `json:"score"`
	AgeHours  float64 `json:"age_hours"`
}

type sinceView struct {
	Window   string          `json:"window"`
	Posts    int             `json:"posts"`
	Comments int             `json:"comments"`
	Karma    float64         `json:"score_in_window"`
	Items    []footprintItem `json:"items"`
	Note     string          `json:"note,omitempty"`
}

func newNovelSinceCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "since <duration>",
		Short:       "Time-windowed diff of your own posts, comments, and karma from local snapshots.",
		Long:        "Use this command to see what changed on your own account recently (accepts 24h, 7d, 2w). Do NOT use it for others; use 'user overview'. Reads the local mirror; run 'mod-sync --resources me' first.",
		Example:     "  reddit-pp-cli since 24h --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:happy-args": "duration=24h"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "since")
			}
			if len(args) < 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a duration is required (e.g. 24h, 7d, 2w)"))
			}
			dur, err := cliutil.ParseDurationLoose(args[0])
			if err != nil {
				return usageErr(fmt.Errorf("invalid duration %q: %w", args[0], err))
			}
			maxHours := dur.Hours()

			db, ok := openMirror(cmd, flags, "mod-sync --resources me")
			if !ok {
				return nil
			}
			defer db.Close()

			view := sinceView{Window: args[0]}
			for _, m := range mirrorThings(db, "user", 0) {
				ah := ageHours(m)
				if ah < 0 || ah > maxHours {
					continue
				}
				kind := thingKind(m)
				score := fVal(m, "score")
				view.Karma += score
				if kind == "t1" {
					view.Comments++
				} else {
					view.Posts++
				}
				view.Items = append(view.Items, footprintItem{
					Fullname:  sVal(m, "name"),
					Kind:      kind,
					Subreddit: sVal(m, "subreddit"),
					Title:     sVal(m, "title"),
					Score:     score,
					AgeHours:  round1(ah),
				})
			}
			sort.SliceStable(view.Items, func(i, j int) bool { return view.Items[i].AgeHours < view.Items[j].AgeHours })
			if len(view.Items) == 0 {
				view.Note = "no synced activity in window; run 'reddit-pp-cli mod-sync --resources me' first"
			}
			return emitMirror(cmd, flags, view)
		},
	}
	return cmd
}
