// Copyright 2026 Mini and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command: temp bans nearing expiry across subs, from the local mirror.

package cli

// pp:data-source local

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type expiringBan struct {
	User      string  `json:"user"`
	Subreddit string  `json:"subreddit"`
	DaysLeft  float64 `json:"days_left"`
	Note      string  `json:"note,omitempty"`
}

type bansExpiringView struct {
	WithinDays int           `json:"within_days"`
	Bans       []expiringBan `json:"bans"`
	Count      int           `json:"count"`
	Scanned    int           `json:"scanned"`
	Note       string        `json:"note,omitempty"`
}

func newNovelBansExpiringCmd(flags *rootFlags) *cobra.Command {
	var days int
	cmd := &cobra.Command{
		Use:         "expiring",
		Short:       "List temporary bans nearing expiry across the subreddits you moderate.",
		Long:        "Use this command to catch temp bans about to lift across every sub you moderate so you can decide whether to re-ban. Reads the local ban roster mirror; run 'mod-sync --resources roster' first. Permanent bans (no days_left) are excluded.",
		Example:     "  reddit-pp-cli bans expiring --days 3 --agent",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "bans expiring")
			}
			db, ok := openMirror(cmd, flags, "mod-sync --resources roster --sub <sub>")
			if !ok {
				return nil
			}
			defer db.Close()

			view := bansExpiringView{WithinDays: days}
			for _, m := range mirrorThings(db, "roster", 0) {
				view.Scanned++
				// Reddit's banned roster carries days_left only for temp bans;
				// permanent bans omit it (null). Skip anything without it.
				if _, hasDL := m["days_left"]; !hasDL {
					continue
				}
				dl := banDaysLeft(m, time.Now())
				if dl <= 0 || dl > float64(days) {
					continue
				}
				view.Bans = append(view.Bans, expiringBan{
					User:      sVal(m, "name"),
					Subreddit: sVal(m, "subreddit"),
					DaysLeft:  math.Round(dl*10) / 10,
					Note:      strings.TrimSpace(sVal(m, "note")),
				})
			}
			sort.SliceStable(view.Bans, func(i, j int) bool { return view.Bans[i].DaysLeft < view.Bans[j].DaysLeft })
			view.Count = len(view.Bans)
			if view.Scanned == 0 {
				view.Note = "ban roster mirror is empty; run 'reddit-pp-cli mod-sync --resources roster' for the subs you moderate"
			} else if view.Count == 0 {
				view.Note = "no temp bans expiring within the window"
			}
			return emitMirror(cmd, flags, view)
		},
	}
	cmd.Flags().IntVar(&days, "days", 3, "Show temp bans expiring within this many days")
	return cmd
}

// banDaysLeft counts down from the absolute expiry mod-sync stores; days_left
// alone is relative to the sync time. Rows synced before expires_utc existed
// fall back to days_left.
func banDaysLeft(m map[string]any, now time.Time) float64 {
	if exp, ok := m["expires_utc"].(float64); ok {
		// Unrounded: rounding before the dl <= 0 filter would hide bans with minutes left.
		return (exp - float64(now.Unix())) / 86400
	}
	return fVal(m, "days_left")
}
