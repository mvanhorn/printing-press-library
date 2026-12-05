// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/lobsters"
)

type unseenView struct {
	Feed      string           `json:"feed"`
	Fetched   int              `json:"fetched"`
	Unseen    []lobsters.Story `json:"unseen"`
	Marked    int              `json:"marked"`
	SeenTotal int              `json:"seen_total"`
	Note      string           `json:"note,omitempty"`
}

func newNovelUnseenCmd(flags *rootFlags) *cobra.Command {
	var feed string
	var tags string
	var pages int
	var mark bool
	var dbPath string

	cmd := &cobra.Command{
		Use:   "unseen",
		Short: "Show only the stories in a feed you have not seen yet, and optionally mark them seen",
		Long: "Use this command to list only stories you haven't seen since your last check. " +
			"Do NOT use it to download stories into the local store; use 'sync' instead.\n\n" +
			"unseen fetches a live feed (hottest, newest, active, or --tags), drops every story already in the " +
			"local seen ledger, and with --mark records the returned stories as seen so the next run skips them. " +
			"Fetched stories are also cached locally for search and trends.",
		Example: strings.Trim(`
  lobsters-pp-cli unseen --feed hottest --mark
  lobsters-pp-cli unseen --tags go,rust --agent
  lobsters-pp-cli unseen --feed newest --pages 2 --mark --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "unseen")
			}
			if err := requireLocalData("unseen"); err != nil {
				return err
			}
			if pages < 1 {
				return usageErr(fmt.Errorf("--pages must be at least 1"))
			}
			paths := make([]string, 0, pages)
			label := feed
			if tags != "" {
				tagList := splitCSV(tags)
				if len(tagList) == 0 {
					return usageErr(fmt.Errorf("--tags needs at least one tag name"))
				}
				label = "tags:" + strings.Join(tagList, ",")
				for p := 1; p <= pages; p++ {
					paths = append(paths, fmt.Sprintf("/t/%s/page/%d.json", joinEscapedTags(tagList), p))
				}
			} else {
				for p := 1; p <= pages; p++ {
					path, err := lobstersFeedPath(feed, p)
					if err != nil {
						return usageErr(err)
					}
					paths = append(paths, path)
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			fetched := make([]lobsters.Story, 0)
			seenIDs := map[string]bool{}
			for _, path := range paths {
				stories, err := fetchLobstersStories(cmd.Context(), c, path)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				for _, s := range stories {
					if !seenIDs[s.ShortID] {
						seenIDs[s.ShortID] = true
						fetched = append(fetched, s)
					}
				}
			}
			db, err := openLobstersStore(cmd.Context(), dbPath)
			if err != nil {
				return err
			}
			defer db.Close()
			if err := cacheLobstersStories(db, fetched); err != nil {
				return err
			}
			if err := recordLobstersSnapshots(cmd.Context(), db, fetched, time.Now()); err != nil {
				return err
			}
			ledger := map[string]bool{}
			rows, err := db.DB().QueryContext(cmd.Context(), `SELECT short_id FROM lobsters_seen`)
			if err != nil {
				return fmt.Errorf("reading seen ledger: %w", err)
			}
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					_ = rows.Close()
					return err
				}
				ledger[id] = true
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return err
			}
			_ = rows.Close()

			view := unseenView{Feed: label, Fetched: len(fetched), Unseen: make([]lobsters.Story, 0)}
			for _, s := range fetched {
				if !ledger[s.ShortID] {
					view.Unseen = append(view.Unseen, s)
				}
			}
			if mark && len(view.Unseen) > 0 {
				stamp := time.Now().UTC().Format(time.RFC3339)
				tx, err := db.DB().BeginTx(cmd.Context(), nil)
				if err != nil {
					return err
				}
				for _, s := range view.Unseen {
					if _, err := tx.ExecContext(cmd.Context(), `INSERT OR IGNORE INTO lobsters_seen (short_id, seen_at) VALUES (?, ?)`, s.ShortID, stamp); err != nil {
						_ = tx.Rollback()
						return fmt.Errorf("marking seen: %w", err)
					}
				}
				if err := tx.Commit(); err != nil {
					return err
				}
				view.Marked = len(view.Unseen)
			}
			view.SeenTotal = len(ledger) + view.Marked
			if len(view.Unseen) == 0 {
				view.Note = "every story in this feed is already in the seen ledger"
			} else if !mark {
				view.Note = "pass --mark to record these stories as seen"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			if len(view.Unseen) == 0 {
				fmt.Fprintf(w, "Nothing new in %s (%d fetched, all seen).\n", label, len(fetched))
				return nil
			}
			for _, s := range view.Unseen {
				fmt.Fprintf(w, "%-7s %+4d %3dc  %s  [%s]\n", s.ShortID, s.Score, s.CommentCount, s.Title, strings.Join(s.Tags, ","))
			}
			fmt.Fprintf(w, "\n%d unseen of %d fetched from %s", len(view.Unseen), len(fetched), label)
			if mark {
				fmt.Fprintf(w, "; marked %d seen", view.Marked)
			}
			fmt.Fprintln(w)
			return nil
		},
	}
	cmd.Flags().StringVar(&feed, "feed", "hottest", "Feed to check: hottest, newest, or active (ignored when --tags is set)")
	cmd.Flags().StringVar(&tags, "tags", "", "Comma-separated tags to check instead of a feed, e.g. go,rust")
	cmd.Flags().IntVar(&pages, "pages", 1, "Number of 25-story pages to fetch")
	cmd.Flags().BoolVar(&mark, "mark", false, "Record the returned stories in the local seen ledger")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newNovelUnseenCmd(flags))
	})
}
