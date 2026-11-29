// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command: unified cross-subreddit modqueue triage from the local mirror.

package cli

// pp:data-source local

import (
	"sort"

	"github.com/spf13/cobra"
)

type triageItem struct {
	Fullname   string  `json:"fullname"`
	Kind       string  `json:"kind"`
	Subreddit  string  `json:"subreddit"`
	Author     string  `json:"author"`
	Title      string  `json:"title"`
	AgeHours   float64 `json:"age_hours"`
	NumReports float64 `json:"num_reports"`
}

type triageView struct {
	Items      []triageItem `json:"items"`
	Count      int          `json:"count"`
	Subreddits []string     `json:"subreddits"`
	Note       string       `json:"note,omitempty"`
}

func newNovelTriageCmd(flags *rootFlags) *cobra.Command {
	var limit int
	var allAccounts bool
	cmd := &cobra.Command{
		Use:         "triage",
		Short:       "Merge the modqueue across every subreddit you moderate into one aged, sortable view.",
		Long:        "Use this command for one-stop queue triage across every sub you moderate (and, with --all-accounts, across account profiles). Do NOT use it to browse a single sub; use 'modqueue' for that. Reads the local mirror, so run 'mod-sync' first.",
		Example:     "  reddit-pp-cli triage --agent --select items.subreddit,items.age_hours,items.title",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			db, ok := openMirror(cmd, flags, "mod-sync --sub <sub>")
			if !ok {
				return nil
			}
			defer db.Close()

			things := mirrorThings(db, "modqueue", 0)
			items := make([]triageItem, 0, len(things))
			subsSeen := map[string]bool{}
			for _, m := range things {
				sub := sVal(m, "subreddit")
				subsSeen[sub] = true
				items = append(items, triageItem{
					Fullname:   sVal(m, "name"),
					Kind:       thingKind(m),
					Subreddit:  sub,
					Author:     sVal(m, "author"),
					Title:      sVal(m, "title"),
					AgeHours:   round1(ageHours(m)),
					NumReports: fVal(m, "num_reports"),
				})
			}
			// Oldest first — the point of triage is to surface what is rotting.
			sort.SliceStable(items, func(i, j int) bool { return items[i].AgeHours > items[j].AgeHours })
			if limit > 0 && len(items) > limit {
				items = items[:limit]
			}
			subs := make([]string, 0, len(subsSeen))
			for s := range subsSeen {
				if s != "" {
					subs = append(subs, s)
				}
			}
			sort.Strings(subs)
			view := triageView{Items: items, Count: len(items), Subreddits: subs}
			if len(items) == 0 {
				view.Note = "modqueue mirror is empty; run 'reddit-pp-cli mod-sync' (or mod-sync --sub <sub>) for the subs you moderate"
			}
			if allAccounts {
				view.Note = appendNote(view.Note, "--all-accounts merges only profiles synced into this mirror")
			}
			return emitMirror(cmd, flags, view)
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum items to return (0 = all)")
	cmd.Flags().BoolVar(&allAccounts, "all-accounts", false, "Merge across account profiles synced into the mirror")
	return cmd
}
