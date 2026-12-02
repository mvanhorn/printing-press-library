// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
	"github.com/spf13/cobra"
)

type auditFeedRow struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Pack            string  `json:"pack"`
	URL             string  `json:"url"`
	Enabled         bool    `json:"enabled"`
	Classification  string  `json:"classification"`
	LastStatus      int     `json:"last_status"`
	ErrorStreak     int     `json:"error_streak"`
	LastError       string  `json:"last_error,omitempty"`
	ArticleCount    int     `json:"article_count"`
	UnreadCount     int     `json:"unread_count"`
	UnreadRatio     float64 `json:"unread_ratio"`
	DailyCadence    float64 `json:"daily_cadence_7d"`
	LatestPublished string  `json:"latest_published,omitempty"`
	Recommendation  string  `json:"recommendation"`
}

type auditResponse struct {
	TotalFeeds    int            `json:"total_feeds"`
	BrokenCount   int            `json:"broken_count"`
	StaleCount    int            `json:"stale_count"`
	NoisyCount    int            `json:"noisy_count"`
	LowReadCount  int            `json:"low_read_count"`
	UnsyncedCount int            `json:"unsynced_count"`
	HealthyCount  int            `json:"healthy_count"`
	Feeds         []auditFeedRow `json:"feeds"`
}

func newNovelAuditCmd(flags *rootFlags) *cobra.Command {
	var (
		staleDays   int
		noisyPerDay float64
		pack        string
		onlyIssues  bool
		dbPathFlag  string
	)

	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Audit subscribed OPML and pack feeds for sync errors, staleness, and firehose noise",
		Long: strings.TrimSpace(`
Use this command to audit subscribed OPML and pack feeds for staleness, sync error streaks, firehose volume, and unread noise using local SQLite history.
Do NOT use this command for live source reachability checks; use 'doctor' instead.
`),
		Example: strings.Trim(`
  news-rss-pp-cli audit --stale-days 30 --agent
  news-rss-pp-cli audit --only-issues --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "audit")
			}
			dbPath := resolveNewsDBPath(dbPathFlag)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: news-rss-pp-cli sync --db %s\n", dbPath, dbPath)
				resp := auditResponse{Feeds: make([]auditFeedRow, 0)}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
				}
				return nil
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			st, err := store.OpenReadOnlyContext(ctx, dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			hintNewsSyncState(ctx, cmd, st, flags.maxAge)

			stats, err := st.FeedAuditStats(ctx, pack)
			if err != nil {
				return err
			}

			now := time.Now().UTC()
			staleCutoff := now.AddDate(0, 0, -staleDays)
			totalReadAcrossStore := 0
			for _, s := range stats {
				totalReadAcrossStore += s.ArticleCount - s.UnreadCount
			}
			resp := auditResponse{
				TotalFeeds: len(stats),
				Feeds:      make([]auditFeedRow, 0, len(stats)),
			}

			for _, s := range stats {
				f := s.Feed
				cadence := math.Round((float64(s.Recent7dCount)/7.0)*10) / 10
				unreadRatio := 0.0
				if s.ArticleCount > 0 {
					unreadRatio = math.Round((float64(s.UnreadCount)/float64(s.ArticleCount))*100) / 100
				}
				class := "healthy"
				rec := "keep"

				switch {
				case f.ErrorStreak > 0 || f.LastStatus >= 400:
					class = "broken"
					rec = fmt.Sprintf("preview or remove broken feed: news-rss-pp-cli feeds remove %s", f.ID)
					resp.BrokenCount++
				case f.LastSyncedAt == "":
					class = "unsynced"
					if f.Enabled {
						rec = "run: news-rss-pp-cli sync"
					} else {
						rec = "disabled pack (enable with feeds enable-pack " + f.Pack + ")"
					}
					resp.UnsyncedCount++
				case s.ArticleCount == 0 || isOlderThan(s.LatestPublished, staleCutoff):
					class = "stale"
					rec = fmt.Sprintf("no items in >=%dd; consider: news-rss-pp-cli feeds remove %s", staleDays, f.ID)
					resp.StaleCount++
				case cadence >= noisyPerDay:
					class = "noisy"
					rec = fmt.Sprintf("%.1f items/day firehose; consider disabling or splitting pack", cadence)
					resp.NoisyCount++
				case totalReadAcrossStore > 0 && s.ArticleCount >= 20 && unreadRatio >= 0.95:
					class = "low-read"
					rec = "high unread ratio; triage with inbox or unsubscribe"
					resp.LowReadCount++
				default:
					resp.HealthyCount++
				}

				if onlyIssues && (class == "healthy" || (!f.Enabled && class == "unsynced")) {
					continue
				}
				resp.Feeds = append(resp.Feeds, auditFeedRow{
					ID:              f.ID,
					Name:            f.Name,
					Pack:            f.Pack,
					URL:             f.URL,
					Enabled:         f.Enabled,
					Classification:  class,
					LastStatus:      f.LastStatus,
					ErrorStreak:     f.ErrorStreak,
					LastError:       f.LastError,
					ArticleCount:    s.ArticleCount,
					UnreadCount:     s.UnreadCount,
					UnreadRatio:     unreadRatio,
					DailyCadence:    cadence,
					LatestPublished: s.LatestPublished,
					Recommendation:  rec,
				})
			}

			priority := map[string]int{"broken": 0, "noisy": 1, "stale": 2, "low-read": 3, "unsynced": 4, "healthy": 5}
			sort.SliceStable(resp.Feeds, func(i, j int) bool {
				if priority[resp.Feeds[i].Classification] != priority[resp.Feeds[j].Classification] {
					return priority[resp.Feeds[i].Classification] < priority[resp.Feeds[j].Classification]
				}
				return resp.Feeds[i].Name < resp.Feeds[j].Name
			})

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			if len(resp.Feeds) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No feeds matched the audit criteria.")
				return nil
			}
			rows := make([]map[string]any, 0, len(resp.Feeds))
			for _, r := range resp.Feeds {
				rows = append(rows, map[string]any{
					"class":      r.Classification,
					"pack":       r.Pack,
					"name":       r.Name,
					"status":     r.LastStatus,
					"articles":   r.ArticleCount,
					"per_day_7d": r.DailyCadence,
					"action":     r.Recommendation,
				})
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}

	cmd.Flags().IntVar(&staleDays, "stale-days", 30, "Mark feeds stale if no article was published in the last N days")
	cmd.Flags().Float64Var(&noisyPerDay, "noisy-per-day", 15.0, "Mark feeds noisy when 7-day average is at least N articles per day")
	cmd.Flags().StringVar(&pack, "pack", "", "Audit only feeds in one pack")
	cmd.Flags().BoolVar(&onlyIssues, "only-issues", false, "Show only feeds flagged as broken, stale, noisy, low-read, or enabled unsynced")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func isOlderThan(tsStr string, cutoff time.Time) bool {
	if strings.TrimSpace(tsStr) == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, tsStr)
	if err != nil {
		return false
	}
	return t.Before(cutoff)
}
