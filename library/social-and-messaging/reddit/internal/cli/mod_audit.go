// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command: per-moderator activity rollup from the local modlog mirror.

package cli

// pp:data-source local

import (
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type modStat struct {
	Mod      string `json:"mod"`
	Removes  int    `json:"removes"`
	Approves int    `json:"approves"`
	Bans     int    `json:"bans"`
	Other    int    `json:"other"`
	Total    int    `json:"total"`
}

type modAuditView struct {
	Subreddit  string    `json:"subreddit,omitempty"`
	WindowDays int       `json:"window_days"`
	Moderators []modStat `json:"moderators"`
	Actions    int       `json:"actions_considered"`
	Note       string    `json:"note,omitempty"`
}

func newNovelModAuditCmd(flags *rootFlags) *cobra.Command {
	var sub string
	var weeks int
	cmd := &cobra.Command{
		Use:         "mod-audit",
		Short:       "Aggregate each moderator's removes, approves, and bans over a window to review workload and consistency.",
		Long:        "Use this command to review co-moderator activity and spot uneven workload from the local modlog. Do NOT use it to action items; use 'modqueue'/'moderate'. Run 'mod-sync --resources modlog' first.",
		Example:     "  reddit-pp-cli mod-audit --sub mysubreddit --weeks 4 --agent",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "mod-audit")
			}
			db, ok := openMirror(cmd, flags, "mod-sync --resources modlog --sub <sub>")
			if !ok {
				return nil
			}
			defer db.Close()

			windowDays := weeks * 7
			stats := map[string]*modStat{}
			considered := 0
			for _, m := range mirrorThings(db, "modlog", 0) {
				if sub != "" && !strings.EqualFold(sVal(m, "subreddit"), sub) {
					continue
				}
				if windowDays > 0 {
					if ah := ageHours(m); ah >= 0 && ah > float64(windowDays*24) {
						continue
					}
				}
				mod := sVal(m, "mod")
				if mod == "" {
					continue
				}
				considered++
				st := stats[mod]
				if st == nil {
					st = &modStat{Mod: mod}
					stats[mod] = st
				}
				action := sVal(m, "action")
				switch {
				case strings.Contains(action, "approve"):
					st.Approves++
				case strings.Contains(action, "remove") || strings.Contains(action, "spam"):
					st.Removes++
				case strings.Contains(action, "ban"):
					st.Bans++
				default:
					st.Other++
				}
				st.Total++
			}
			mods := make([]modStat, 0, len(stats))
			for _, st := range stats {
				mods = append(mods, *st)
			}
			sort.SliceStable(mods, func(i, j int) bool { return mods[i].Total > mods[j].Total })
			view := modAuditView{Subreddit: sub, WindowDays: windowDays, Moderators: mods, Actions: considered}
			if considered == 0 {
				view.Note = "no modlog rows in window; run 'reddit-pp-cli mod-sync --resources modlog' first"
			}
			return emitMirror(cmd, flags, view)
		},
	}
	cmd.Flags().StringVar(&sub, "sub", "", "Restrict to one subreddit (default: all synced subs)")
	cmd.Flags().IntVar(&weeks, "weeks", 4, "Window size in weeks (0 = all synced history)")
	return cmd
}
