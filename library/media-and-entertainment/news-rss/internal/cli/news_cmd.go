// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/spf13/cobra"
)

func newNewsCmd(flags *rootFlags) *cobra.Command {
	var (
		days               int
		site               string
		lang               string
		country            string
		edition            string
		limit              int
		maxPerDomain       int
		sourcesCSV         string
		includeSyndicators bool
		dbPathFlag         string
	)

	cmd := &cobra.Command{
		Use:   "news [query]",
		Short: "Search mainstream news across Google News RSS, Bing News RSS, and local synced feeds",
		Long: strings.TrimSpace(`
Search mainstream news across Google News RSS (primary), Bing News RSS (summaries, direct URLs, and failover), and optional synced local OPML feeds.
Applies strict client-side date filtering, cross-source deduplication, evergreen domain blocking, syndication demotion, and per-publisher domain caps.
Do NOT use this command for offline-only full-text search across synced newsletters (use 'search' instead) or multi-query batch sweeps (use 'sweep' instead).
`),
		Example: strings.Trim(`
  news-rss-pp-cli news "Anthropic" --days 7 --limit 10
  news-rss-pp-cli news "AI chips" --site reuters.com --days 30 --json
  news-rss-pp-cli news "OpenClaw" --days 14 --max-per-domain 2 --agent --select items.title,items.publisher,items.published_date
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "query=Anthropic;--days=7;--limit=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "news")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("search query is required"))
			}
			if isVerifyOffline() {
				res := &rss.SearchResult{
					Query:       query,
					Days:        days,
					Items:       make([]rss.Article, 0),
					SourcesUsed: []string{"verify-offline"},
				}
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			sources := splitCSV(sourcesCSV)
			if len(sources) == 0 {
				sources = []string{"google", "bing", "local"}
			}
			var localHits []rss.Article
			for _, s := range sources {
				if strings.EqualFold(s, "local") {
					localHits = localSearchIfPresent(ctx, resolveNewsDBPath(dbPathFlag), query, "", site, days, limit)
					break
				}
			}

			client := newRSSClient(flags)
			opts := rss.SearchOptions{
				Query:              query,
				Days:               days,
				Site:               site,
				Lang:               lang,
				Country:            country,
				Edition:            edition,
				Limit:              limit,
				MaxPerDomain:       maxPerDomain,
				Sources:            sources,
				IncludeSyndicators: includeSyndicators,
			}
			res, err := client.SearchMultiSource(ctx, opts, localHits)
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}
			warnFetchFailures(cmd, res.FetchFailures, len(res.SourcesUsed)+len(res.FetchFailures))

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			if len(res.Items) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No news articles found for %q in the last %d days.\n", query, days)
				return nil
			}
			return printAutoTable(cmd.OutOrStdout(), articleRowsForTable(res.Items))
		},
	}

	cmd.Flags().IntVar(&days, "days", 30, "Recency window in days enforced across all sources")
	cmd.Flags().StringVar(&site, "site", "", "Restrict results to a publisher domain (for example substack.com or reuters.com)")
	cmd.Flags().StringVar(&lang, "lang", "en-US", "Language edition for Google News RSS (for example en-US, en-GB)")
	cmd.Flags().StringVar(&country, "country", "US", "Two-letter country code for Google News RSS (for example US, GB)")
	cmd.Flags().StringVar(&edition, "edition", "", "Google News edition identifier (defaults to COUNTRY:lang)")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum articles to return after deduplication and domain caps")
	cmd.Flags().IntVar(&maxPerDomain, "max-per-domain", 3, "Maximum articles allowed from any single publisher domain")
	cmd.Flags().StringVar(&sourcesCSV, "sources", "google,bing,local", "Comma-separated sources to query (google,bing,local)")
	cmd.Flags().BoolVar(&includeSyndicators, "include-syndicators", false, "Keep syndication aggregators such as msn.com without extra trimming")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store for optional local feed matches")
	return cmd
}
