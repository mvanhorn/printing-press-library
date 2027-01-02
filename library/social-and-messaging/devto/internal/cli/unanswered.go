// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func buildUnanswered(articles []devArticle, tags []string, days int, limit int, now time.Time) []articleRow {
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
	rows := make([]articleRow, 0)
	for _, a := range articles {
		if a.Comments != 0 {
			continue
		}
		t, ok := a.published()
		if !ok || (days > 0 && t.Before(cutoff)) {
			continue
		}
		matched, ok := matchTags(a.tagSet(), tags)
		if !ok {
			continue
		}
		rows = append(rows, newArticleRow(a, now, matched))
	}
	// Oldest first: the longer a post has waited, the more it needs an answer.
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].PublishedAt != rows[j].PublishedAt {
			return rows[i].PublishedAt < rows[j].PublishedAt
		}
		return rows[i].Reactions > rows[j].Reactions
	})
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

func newNovelUnansweredCmd(flags *rootFlags) *cobra.Command {
	var tags []string
	var days int
	var limit int
	var dbPath string

	cmd := &cobra.Command{
		Use:   "unanswered",
		Short: "Recent synced posts in chosen tags with no comments yet, oldest first",
		Long: `List synced articles that had zero comments when they were last synced,
within --days and any of --tags, oldest first so the longest-waiting posts
lead. Each row carries synced_at, because comment counts are a snapshot from
the last sync. Sync help-style tags first, for example:
  devto-pp-cli sync --resources articles --resource-param articles:tag=help

Use this command to find recent articles nobody has replied to. Do NOT use it
for popular content; use 'digest' instead.`,
		Example: strings.Trim(`
  devto-pp-cli unanswered --tags help,discuss --days 14 --agent
  devto-pp-cli unanswered --tags go --limit 5`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "unanswered")
			}
			if days < 0 {
				return usageErr(fmt.Errorf("--days must be 0 (no window) or positive"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, done, err := openArticleStore(ctx, cmd, flags, dbPath, make([]articleRow, 0))
			if done || err != nil {
				return err
			}
			defer db.Close()
			articles, err := loadLocalArticles(ctx, db)
			if err != nil {
				return err
			}
			warnUnsyncedTags(cmd.ErrOrStderr(), articles, parseTagsFlag(tags))
			rows := buildUnanswered(articles, parseTagsFlag(tags), days, limit, time.Now().UTC())
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No uncommented posts in the synced data for that window.")
				return nil
			}
			hw := humanWriter(cmd.OutOrStdout())
			for _, r := range rows {
				fmt.Fprintf(hw, "%.0fh old · %d comments · %d reactions · @%s · %s\n    %s\n", r.HoursOld, r.Comments, r.Reactions, r.Author, r.Title, r.URL)
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&tags, "tags", nil, "Tags to include, comma-separated (default: all synced tags)")
	cmd.Flags().IntVar(&days, "days", 14, "Only posts published in the last N days (0 = no window)")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum posts to return (0 = all)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path (default: the CLI's local store)")
	return cmd
}
