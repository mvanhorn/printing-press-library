// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/spf13/cobra"
)

type sweepQueryStat struct {
	Query        string `json:"query"`
	RawHits      int    `json:"raw_hits"`
	KeptArticles int    `json:"kept_articles"`
}

type sweepResponse struct {
	Queries       []string           `json:"queries"`
	Days          int                `json:"days"`
	TotalItems    int                `json:"total_items"`
	FilteredOut   int                `json:"filtered_out"`
	QueryStats    []sweepQueryStat   `json:"query_stats"`
	Items         []rss.Article      `json:"items"`
	FetchFailures []rss.FetchFailure `json:"fetch_failures,omitempty"`
}

func newNovelSweepCmd(flags *rootFlags) *cobra.Command {
	var (
		filePath     string
		days         int
		maxPerQuery  int
		maxPerDomain int
		lang         string
		country      string
		sourcesCSV   string
		dbPathFlag   string
	)

	cmd := &cobra.Command{
		Use:   "sweep [query1] [query2...]",
		Short: "Run multiple news queries in one globally deduplicated, domain-capped batch",
		Long: strings.TrimSpace(`
Use this command to run 2 or more news queries in one globally deduplicated, domain-capped batch for research pipelines.
Do NOT use this command for a single-query search (use 'news' instead) or verifying independent outlet count on one claim (use 'corroborate' instead).
`),
		Example: strings.Trim(`
  news-rss-pp-cli sweep "Anthropic" "OpenAI" --days 14 --agent
  news-rss-pp-cli sweep "NVIDIA" "AMD" "Broadcom" --days 30 --max-per-domain 2 --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "query1=Anthropic;query2=OpenAI;--days=7;--max-per-query=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "sweep")
			}

			queries := make([]string, 0, len(args))
			for _, a := range args {
				if q := strings.TrimSpace(a); q != "" {
					queries = append(queries, q)
				}
			}
			if strings.TrimSpace(filePath) != "" {
				if os.Getenv("NEWS_RSS_MCP_READ_ONLY") == "1" {
					return usageErr(fmt.Errorf("--file is disabled under NEWS_RSS_MCP_READ_ONLY=1; pass query arguments directly"))
				}
				raw, err := readRegularFileLimited(strings.TrimSpace(filePath), 64*1024)
				if err != nil {
					return fmt.Errorf("reading --file %q: %w", filePath, err)
				}
				for _, line := range strings.Split(string(raw), "\n") {
					line = strings.TrimSpace(line)
					if line == "" || strings.HasPrefix(line, "#") {
						continue
					}
					queries = append(queries, line)
					if len(queries) >= 50 {
						break
					}
				}
			}
			if len(queries) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("sweep requires at least 2 queries (or --file with 2+ queries); use 'news' for a single query"))
			}

			if cliutil.IsDogfoodEnv() && len(queries) > 3 {
				queries = queries[:3]
			}
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), sweepResponse{
					Queries:    queries,
					Days:       days,
					QueryStats: make([]sweepQueryStat, 0),
					Items:      make([]rss.Article, 0),
				}, flags)
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			sources := splitCSV(sourcesCSV)
			if len(sources) == 0 {
				sources = []string{"google", "bing", "local"}
			}
			wantLocal := false
			for _, s := range sources {
				if strings.EqualFold(s, "local") {
					wantLocal = true
					break
				}
			}

			client := newRSSClient(flags)
			dbPath := resolveNewsDBPath(dbPathFlag)

			type oneResult struct {
				idx int
				q   string
				res *rss.SearchResult
				err error
			}
			sem := make(chan struct{}, 4)
			ch := make(chan oneResult, len(queries))
			var wg sync.WaitGroup
			for i, q := range queries {
				wg.Add(1)
				go func(idx int, query string) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					var localHits []rss.Article
					if wantLocal {
						localHits = localSearchIfPresent(ctx, dbPath, query, "", "", days, maxPerQuery)
					}
					res, err := client.SearchMultiSource(ctx, rss.SearchOptions{
						Query:        query,
						Days:         days,
						Lang:         lang,
						Country:      country,
						Limit:        maxPerQuery,
						MaxPerDomain: maxPerDomain,
						Sources:      sources,
					}, localHits)
					ch <- oneResult{idx: idx, q: query, res: res, err: err}
				}(i, q)
			}
			wg.Wait()
			close(ch)

			results := make([]oneResult, len(queries))
			for r := range ch {
				results[r.idx] = r
			}

			var rateErr *cliutil.RateLimitError
			allRaw := make([]rss.Article, 0)
			failures := make([]rss.FetchFailure, 0)
			stats := make([]sweepQueryStat, 0, len(queries))
			failedQueries := 0
			totalAttempted := 0
			for _, r := range results {
				if r.err != nil {
					if errors.As(r.err, &rateErr) {
						return classifyNewsError(cmd, flags, r.err)
					}
					failedQueries++
					totalAttempted++
					failures = append(failures, rss.FetchFailure{Source: "sweep", Target: r.q, Error: r.err.Error()})
					stats = append(stats, sweepQueryStat{Query: r.q})
					continue
				}
				totalAttempted += len(r.res.SourcesUsed) + len(r.res.FetchFailures)
				failures = append(failures, r.res.FetchFailures...)
				for _, a := range r.res.Items {
					a.MatchedQueries = []string{r.q}
					allRaw = append(allRaw, a)
				}
				stats = append(stats, sweepQueryStat{Query: r.q, RawHits: r.res.TotalRaw})
			}

			if len(allRaw) == 0 && failedQueries == len(queries) && len(failures) > 0 {
				return classifyNewsError(cmd, flags, fmt.Errorf("all sweep queries failed: %s", failures[0].Error))
			}

			globalLimit := maxPerQuery * len(queries)
			merged, dropped := rss.ApplyGuardrails(allRaw, rss.SearchOptions{
				Days:         days,
				MaxPerDomain: maxPerDomain,
				Limit:        globalLimit,
			})

			keptByQuery := make(map[string]int)
			for _, a := range merged {
				for _, mq := range a.MatchedQueries {
					keptByQuery[mq]++
				}
			}
			for i := range stats {
				stats[i].KeptArticles = keptByQuery[stats[i].Query]
			}

			warnFetchFailures(cmd, failures, totalAttempted)

			resp := sweepResponse{
				Queries:       queries,
				Days:          days,
				TotalItems:    len(merged),
				FilteredOut:   dropped,
				QueryStats:    stats,
				Items:         merged,
				FetchFailures: failures,
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			if len(merged) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No articles returned across sweep queries.")
				return nil
			}
			rows := make([]map[string]any, 0, len(merged))
			for _, a := range merged {
				rows = append(rows, map[string]any{
					"date":      a.PublishedDate,
					"queries":   strings.Join(a.MatchedQueries, ","),
					"publisher": a.Publisher,
					"title":     a.CleanTitle,
				})
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}

	cmd.Flags().StringVar(&filePath, "file", "", "Optional newline-delimited file of queries to sweep")
	cmd.Flags().IntVar(&days, "days", 14, "Recency window in days enforced across all queries")
	cmd.Flags().IntVar(&maxPerQuery, "max-per-query", 15, "Maximum articles pulled per query before global deduplication")
	cmd.Flags().IntVar(&maxPerDomain, "max-per-domain", 3, "Shared global cap per publisher domain across the entire sweep")
	cmd.Flags().StringVar(&lang, "lang", "en-US", "Language edition for Google News RSS")
	cmd.Flags().StringVar(&country, "country", "US", "Country code for Google News RSS")
	cmd.Flags().StringVar(&sourcesCSV, "sources", "google,bing,local", "Comma-separated sources (google,bing,local)")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store for optional local matches")
	return cmd
}
