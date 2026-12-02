// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/spf13/cobra"
)

func newNovelTimelineCmd(flags *rootFlags) *cobra.Command {
	var (
		days       int
		bucket     string
		lang       string
		country    string
		dbPathFlag string
	)

	cmd := &cobra.Command{
		Use:   "timeline [query]",
		Short: "Reconstruct a chronological story arc with daily/weekly volume and spike flags",
		Long: strings.TrimSpace(`
Use this command to see how coverage of a topic unfolded chronologically over days or weeks with daily volume and spike flags.
Do NOT use this command for a flat relevance-ranked search (use 'news' instead) or independent-outlet verification (use 'corroborate' instead).
`),
		Example: strings.Trim(`
  news-rss-pp-cli timeline "NVIDIA" --days 14 --bucket day --agent
  news-rss-pp-cli timeline "Anthropic" --days 30 --bucket week --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "query=NVIDIA;--days=7;--bucket=day",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "timeline")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("query is required (for example: news-rss-pp-cli timeline \"NVIDIA\")"))
			}
			if bucket != "day" && bucket != "week" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("invalid --bucket %q; expected 'day' or 'week'", bucket))
			}
			if isVerifyOffline() {
				report := rss.BuildTimeline(query, days, bucket, time.Now().UTC(), nil, nil)
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			client := newRSSClient(flags)
			localHits := localSearchIfPresent(ctx, resolveNewsDBPath(dbPathFlag), query, "", "", days, 50)
			res, err := client.SearchMultiSource(ctx, rss.SearchOptions{
				Query:        query,
				Days:         days,
				Lang:         lang,
				Country:      country,
				Limit:        100,
				MaxPerDomain: 5,
				Sources:      []string{"google", "bing", "local"},
			}, localHits)
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}
			warnFetchFailures(cmd, res.FetchFailures, len(res.SourcesUsed)+len(res.FetchFailures))

			report := rss.BuildTimeline(query, days, bucket, time.Now().UTC(), res.Items, res.FetchFailures)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}
			if len(report.Buckets) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No timeline articles found for %q in the last %d days.\n", query, days)
				return nil
			}
			rows := make([]map[string]any, 0, len(report.Buckets))
			for _, b := range report.Buckets {
				flag := ""
				if b.Spike {
					flag = "SPIKE"
				}
				rows = append(rows, map[string]any{
					"period":     b.Period,
					"articles":   b.ArticleCount,
					"publishers": b.UniquePublishers,
					"spike":      flag,
					"lead":       b.LeadHeadline,
				})
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}

	cmd.Flags().IntVar(&days, "days", 14, "Recency window in days")
	cmd.Flags().StringVar(&bucket, "bucket", "day", "Time bucket granularity: day or week")
	cmd.Flags().StringVar(&lang, "lang", "en-US", "Language edition for Google News RSS")
	cmd.Flags().StringVar(&country, "country", "US", "Country code for Google News RSS")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store for optional local matches")
	return cmd
}
