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

type risingView struct {
	Feed             string               `json:"feed"`
	Observed         int                  `json:"observed"`
	WithBaseline     int                  `json:"with_baseline"`
	Rows             []lobsters.RisingRow `json:"rows"`
	BaselineRecorded bool                 `json:"baseline_recorded"`
	Note             string               `json:"note,omitempty"`
}

func newNovelRisingCmd(flags *rootFlags) *cobra.Command {
	var feed string
	var minDelta int
	var limit int
	var minInterval string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "rising",
		Short: "Rank stories by score and comment gain per hour since your last observation",
		Long: "rising fetches a live feed, compares each story with the last score/comment snapshot stored locally " +
			"(from an earlier rising or unseen run), ranks stories by score gain per hour, and then records a new " +
			"snapshot. The first run records the baseline; run it again later to see what is taking off.",
		Example: strings.Trim(`
  lobsters-pp-cli rising --feed newest
  lobsters-pp-cli rising --feed hottest --min-delta 3 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rising")
			}
			if err := requireLocalData("rising"); err != nil {
				return err
			}
			gap, err := cliutil.ParseDurationLoose(minInterval)
			if err != nil || gap < 0 {
				return usageErr(fmt.Errorf("invalid --min-interval %q (use e.g. 10m, 1h)", minInterval))
			}
			path, err := lobstersFeedPath(feed, 1)
			if err != nil {
				return usageErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			stories, err := fetchLobstersStories(cmd.Context(), c, path)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			now := time.Now()
			db, err := openLobstersStore(cmd.Context(), dbPath)
			if err != nil {
				return err
			}
			defer db.Close()
			previous, err := loadLatestSnapshots(cmd.Context(), db, now.Add(-gap))
			if err != nil {
				return err
			}
			view := risingView{Feed: feed, Observed: len(stories), Rows: lobsters.Rising(stories, previous, now, minDelta)}
			for _, s := range stories {
				if _, ok := previous[s.ShortID]; ok {
					view.WithBaseline++
				}
			}
			if err := cacheLobstersStories(db, stories); err != nil {
				return err
			}
			if err := recordLobstersSnapshots(cmd.Context(), db, stories, now); err != nil {
				return err
			}
			view.BaselineRecorded = true
			if limit > 0 && len(view.Rows) > limit {
				view.Rows = view.Rows[:limit]
			}
			if view.WithBaseline == 0 {
				view.Note = "no snapshot of these stories older than --min-interval; baseline recorded, run rising again later"
			} else if len(view.Rows) == 0 {
				view.Note = fmt.Sprintf("no story gained at least %d points since the last snapshot", minDelta)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			if len(view.Rows) == 0 {
				fmt.Fprintln(w, view.Note)
				return nil
			}
			for _, r := range view.Rows {
				fmt.Fprintf(w, "%-7s %+4d pts (%5.1f/h) %+3d comments over %.1fh  %s\n", r.ShortID, r.ScoreDelta, r.ScorePerHour, r.CommentDelta, r.HoursBetween, r.Title)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&feed, "feed", "newest", "Feed to observe: hottest, newest, or active")
	cmd.Flags().IntVar(&minDelta, "min-delta", 1, "Minimum score gain since the last snapshot to list a story")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum stories to return (0 = all)")
	cmd.Flags().StringVar(&minInterval, "min-interval", "10m", "Ignore snapshots newer than this, so tiny gaps do not inflate per-hour rates")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newNovelRisingCmd(flags))
	})
}
