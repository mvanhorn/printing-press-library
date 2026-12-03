// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command: modqueue aging / SLA view from the local mirror.

package cli

// pp:data-source local

import (
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type queueAgeBucket struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type queueAgeView struct {
	Subreddit   string           `json:"subreddit,omitempty"`
	Items       []triageItem     `json:"items"`
	Buckets     []queueAgeBucket `json:"buckets"`
	OldestHours float64          `json:"oldest_hours"`
	Count       int              `json:"count"`
	Note        string           `json:"note,omitempty"`
}

func newNovelQueueAgeCmd(flags *rootFlags) *cobra.Command {
	var sub string
	cmd := &cobra.Command{
		Use:         "queue-age",
		Short:       "Show how long each unactioned modqueue item has been waiting so nothing rots.",
		Long:        "Use this command to triage the oldest pending modqueue items first and enforce a review SLA. Reads the local mirror; run 'mod-sync --resources modqueue' first.",
		Example:     "  reddit-pp-cli queue-age --sub mysubreddit --agent",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "queue-age")
			}
			db, ok := openMirror(cmd, flags, "mod-sync --resources modqueue --sub <sub>")
			if !ok {
				return nil
			}
			defer db.Close()

			buckets := []struct {
				label string
				max   float64
			}{{"<1h", 1}, {"1-6h", 6}, {"6-24h", 24}, {"1-3d", 72}, {">3d", -1}}
			counts := make([]int, len(buckets))
			var items []triageItem
			var oldest float64
			for _, m := range mirrorThings(db, "modqueue", 0) {
				if sub != "" && !strings.EqualFold(sVal(m, "subreddit"), sub) {
					continue
				}
				ah := ageHours(m)
				if ah > oldest {
					oldest = ah
				}
				for i, b := range buckets {
					if b.max < 0 || ah < b.max {
						counts[i]++
						break
					}
				}
				items = append(items, triageItem{
					Fullname:  sVal(m, "name"),
					Kind:      thingKind(m),
					Subreddit: sVal(m, "subreddit"),
					Author:    sVal(m, "author"),
					Title:     sVal(m, "title"),
					AgeHours:  round1(ah),
				})
			}
			sort.SliceStable(items, func(i, j int) bool { return items[i].AgeHours > items[j].AgeHours })
			bkts := make([]queueAgeBucket, len(buckets))
			for i, b := range buckets {
				bkts[i] = queueAgeBucket{Label: b.label, Count: counts[i]}
			}
			view := queueAgeView{Subreddit: sub, Items: items, Buckets: bkts, OldestHours: round1(oldest), Count: len(items)}
			if len(items) == 0 {
				view.Note = "modqueue mirror is empty; run 'reddit-pp-cli mod-sync --resources modqueue' first"
			}
			return emitMirror(cmd, flags, view)
		},
	}
	cmd.Flags().StringVar(&sub, "sub", "", "Restrict to one subreddit (default: all synced subs)")
	return cmd
}
