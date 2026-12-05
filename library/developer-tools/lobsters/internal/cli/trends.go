// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/lobsters"
)

type trendsView struct {
	By            string              `json:"by"`
	Window        string              `json:"window"`
	Compare       bool                `json:"compare"`
	StoriesInData int                 `json:"stories_in_store"`
	Rows          []lobsters.TrendRow `json:"rows"`
	Note          string              `json:"note,omitempty"`
}

func newNovelTrendsCmd(flags *rootFlags) *cobra.Command {
	var by string
	var window string
	var compare bool
	var authoredOnly bool
	var limit int
	var dbPath string

	cmd := &cobra.Command{
		Use:   "trends",
		Short: "See which tags or domains gained stories, score and comments versus the previous window",
		Long: "Use this command for Lobsters-specific tag or domain momentum with a window comparison. " +
			"Do NOT use it to look up individual stories; use 'search' or 'stories get' instead.\n\n" +
			"trends reads stories already in the local store (from 'sync', 'unseen' or 'rising'), groups them by tag " +
			"or by link domain for the window ending now, and with --compare (default on) reports the change against " +
			"the equally long window before it.",
		Example: strings.Trim(`
  lobsters-pp-cli trends --by tag --window 7d
  lobsters-pp-cli trends --by domain --window 30d --agent
  lobsters-pp-cli trends --by domain --authored-only`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "trends")
			}
			if by != "tag" && by != "domain" {
				return usageErr(fmt.Errorf("--by must be tag or domain, got %q", by))
			}
			win, err := cliutil.ParseDurationLoose(window)
			if err != nil || win <= 0 {
				return usageErr(fmt.Errorf("invalid --window %q (use e.g. 24h, 7d, 4w)", window))
			}
			if dbPath == "" {
				dbPath = defaultDBPath("lobsters-pp-cli")
			}
			view := trendsView{By: by, Window: window, Compare: compare, Rows: make([]lobsters.TrendRow, 0)}
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: lobsters-pp-cli sync --resources stories --db %s\n", dbPath, dbPath)
				view.Note = "no local store yet; run 'lobsters-pp-cli sync' or 'lobsters-pp-cli unseen' first"
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), view, flags)
				}
				return nil
			}
			db, err := openLobstersStore(cmd.Context(), dbPath)
			if err != nil {
				return err
			}
			defer db.Close()
			rows, err := db.DB().QueryContext(cmd.Context(), `SELECT data FROM resources WHERE resource_type = 'stories'`)
			if err != nil {
				return fmt.Errorf("reading stored stories: %w", err)
			}
			stories := make([]lobsters.Story, 0)
			for rows.Next() {
				var raw string
				if err := rows.Scan(&raw); err != nil {
					_ = rows.Close()
					return fmt.Errorf("scanning story: %w", err)
				}
				var s lobsters.Story
				if json.Unmarshal([]byte(raw), &s) == nil && s.ShortID != "" {
					stories = append(stories, s)
				}
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return err
			}
			_ = rows.Close()
			// 'unseen' and 'rising' also write stories without recording a
			// sync_state row, so only call the store unsynced when it is empty.
			if len(stories) == 0 {
				hintIfUnsynced(cmd, db, "stories")
			} else {
				hintIfStale(cmd, db, "stories", flags.maxAge)
			}
			view.StoriesInData = len(stories)
			view.Rows = lobsters.Trends(stories, by, time.Now(), win, compare, authoredOnly)
			if limit > 0 && len(view.Rows) > limit {
				view.Rows = view.Rows[:limit]
			}
			if oldest, ok := lobsters.OldestCreated(stories); ok && compare && len(view.Rows) > 0 {
				if prevStart := time.Now().Add(-2 * win); oldest.After(prevStart) {
					view.Note = fmt.Sprintf("the local store only reaches back to %s, so the previous window is partly empty and deltas overstate growth; sync more pages for a fair comparison", oldest.UTC().Format("2006-01-02"))
					fmt.Fprintln(cmd.ErrOrStderr(), "note: "+view.Note)
				}
			}
			if len(view.Rows) == 0 {
				view.Note = fmt.Sprintf("no stored stories fall inside the last %s; run 'lobsters-pp-cli sync' to collect more", window)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			if len(view.Rows) == 0 {
				fmt.Fprintln(w, view.Note)
				return nil
			}
			fmt.Fprintf(w, "%-28s %8s %8s %8s %8s\n", strings.ToUpper(by), "STORIES", "DELTA", "SCORE", "COMMENTS")
			for _, r := range view.Rows {
				fmt.Fprintf(w, "%-28s %8d %+8d %8d %8d\n", r.Key, r.Stories, r.StoriesDelta, r.Score, r.Comments)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&by, "by", "tag", "Group by tag or domain")
	cmd.Flags().StringVar(&window, "window", "7d", "Window length ending now, e.g. 24h, 7d, 4w")
	cmd.Flags().BoolVar(&compare, "compare", true, "Compare against the previous window of the same length")
	cmd.Flags().BoolVar(&authoredOnly, "authored-only", false, "Only count stories the submitter also wrote (user_is_author)")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum rows to return (0 = all)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newNovelTrendsCmd(flags))
	})
}
