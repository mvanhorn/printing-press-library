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

// rankArticleRows sorts rows by the chosen metric and assigns ranks.
func rankArticleRows(rows []articleRow, rank string) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		switch rank {
		case "velocity":
			if a.Velocity != b.Velocity {
				return a.Velocity > b.Velocity
			}
		case "comments":
			if a.Comments != b.Comments {
				return a.Comments > b.Comments
			}
		}
		if a.Reactions != b.Reactions {
			return a.Reactions > b.Reactions
		}
		return a.PublishedAt > b.PublishedAt
	})
	for i := range rows {
		rows[i].Rank = i + 1
	}
}

// buildDigest filters, dedupes (already deduped by the loader) and ranks articles.
func buildDigest(articles []devArticle, tags []string, days int, maxReading, minReactions int, rank string, limit int, now time.Time) []articleRow {
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
	rows := make([]articleRow, 0)
	for _, a := range articles {
		t, ok := a.published()
		if !ok || (days > 0 && t.Before(cutoff)) {
			continue
		}
		matched, ok := matchTags(a.tagSet(), tags)
		if !ok {
			continue
		}
		if maxReading > 0 && a.ReadingTime > maxReading {
			continue
		}
		if a.Reactions < minReactions {
			continue
		}
		rows = append(rows, newArticleRow(a, now, matched))
	}
	rankArticleRows(rows, rank)
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

func newNovelDigestCmd(flags *rootFlags) *cobra.Command {
	var tags []string
	var days int
	var rank string
	var limit int
	var maxReading int
	var minReactions int
	var dbPath string

	cmd := &cobra.Command{
		Use:   "digest",
		Short: "Ranked, deduplicated list of the best recent posts across several tags",
		Long: `Merge every article you have synced, keep the ones published in the last
--days that carry any of --tags, drop duplicates (an article in three tag feeds
appears once), and rank by reactions, reactions per hour (velocity), or
comments. Reads the local store; fill it first with sync, for example:
  devto-pp-cli sync --resources articles --resource-param articles:tag=go

Use this command for a ranked, deduped feed across several tags from synced
data. Do NOT use it for a single live tag query; use 'articles get' with --top
instead.`,
		Example: strings.Trim(`
  devto-pp-cli digest --tags go,devops --days 7 --rank velocity --agent
  devto-pp-cli digest --tags kubernetes --max-reading-time 8 --limit 5`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "digest")
			}
			switch rank {
			case "reactions", "velocity", "comments":
			default:
				return usageErr(fmt.Errorf("--rank must be reactions, velocity, or comments (got %q)", rank))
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
			rows := buildDigest(articles, parseTagsFlag(tags), days, maxReading, minReactions, rank, limit, time.Now().UTC())
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No synced articles match. Sync more with: devto-pp-cli sync --resources articles")
				return nil
			}
			hw := humanWriter(cmd.OutOrStdout())
			for _, r := range rows {
				fmt.Fprintf(hw, "%2d. %s\n    @%s · %d reactions · %d comments · %.2f/h · %d min · #%s\n    %s\n",
					r.Rank, r.Title, r.Author, r.Reactions, r.Comments, r.Velocity, r.ReadingTime, strings.Join(r.Tags, " #"), r.URL)
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&tags, "tags", nil, "Tags to include, comma-separated (default: all synced tags)")
	cmd.Flags().IntVar(&days, "days", 7, "Only posts published in the last N days (0 = no window)")
	cmd.Flags().StringVar(&rank, "rank", "reactions", "Ranking: reactions, velocity (reactions per hour since publish), or comments")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum posts to return (0 = all)")
	cmd.Flags().IntVar(&maxReading, "max-reading-time", 0, "Skip posts longer than N minutes (0 = no limit)")
	cmd.Flags().IntVar(&minReactions, "min-reactions", 0, "Skip posts with fewer reactions")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path (default: the CLI's local store)")
	return cmd
}
