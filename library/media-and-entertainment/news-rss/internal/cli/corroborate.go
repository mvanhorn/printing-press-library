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
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
	"github.com/spf13/cobra"
)

func newNovelCorroborateCmd(flags *rootFlags) *cobra.Command {
	var (
		days       int
		minOutlets int
		lang       string
		country    string
		dbPathFlag string
	)

	cmd := &cobra.Command{
		Use:   "corroborate [query]",
		Short: "Count independent non-syndicated outlets covering a topic or claim",
		Long: strings.TrimSpace(`
Use this command to verify how many independent mainstream outlets corroborate a specific topic, claim, or rumor.
Do NOT use this command for general article discovery (use 'news' instead) or multi-query batch sweeps (use 'sweep' instead).
`),
		Example: strings.Trim(`
  news-rss-pp-cli corroborate "Anthropic" --days 7 --agent
  news-rss-pp-cli corroborate "OpenClaw" --days 14 --min-outlets 3 --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "query=Anthropic;--days=7",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "corroborate")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("query is required (for example: news-rss-pp-cli corroborate \"Anthropic\")"))
			}
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), rss.CorroborationVerdict{
					Query:       query,
					Days:        days,
					Verdict:     "uncorroborated",
					Outlets:     make([]string, 0),
					LeadStories: make([]rss.Article, 0),
				}, flags)
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			client := newRSSClient(flags)
			dbPath := resolveNewsDBPath(dbPathFlag)

			var (
				wg          sync.WaitGroup
				searchRes   *rss.SearchResult
				searchErr   error
				topClusters []rss.Cluster
				topErr      error
				aggArticles []rss.Article
				aggFailures []rss.FetchFailure
				aggRateErr  error
			)

			// 1. Live Google + Bing + local search
			wg.Add(1)
			go func() {
				defer wg.Done()
				localHits := localSearchIfPresent(ctx, dbPath, query, "", "", days, 30)
				searchRes, searchErr = client.SearchMultiSource(ctx, rss.SearchOptions{
					Query:              query,
					Days:               days,
					Lang:               lang,
					Country:            country,
					Limit:              60,
					MaxPerDomain:       3,
					Sources:            []string{"google", "bing", "local"},
					IncludeSyndicators: true, // ComputeCorroboration counts & strips syndicators explicitly
				}, localHits)
			}()

			// 2. Front-page clusters from Google Top Stories + deduplicated local clusters
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, topClusters, topErr = client.FetchGoogleTop(ctx, "", lang, country, "")
				seenClusterIDs := make(map[string]bool, len(topClusters))
				for _, tc := range topClusters {
					seenClusterIDs[tc.ID] = true
				}
				if _, err := os.Stat(dbPath); err == nil {
					if st, err := store.OpenReadOnlyContext(ctx, dbPath); err == nil {
						if stored, lerr := st.ListNewsClusters(ctx, days*24, 50); lerr == nil {
							for _, sc := range stored {
								if !seenClusterIDs[sc.ID] {
									seenClusterIDs[sc.ID] = true
									topClusters = append(topClusters, storeClusterToRSS(sc))
								}
							}
						}
						st.Close()
					}
				}
			}()

			// 3. Memeorandum / Mediagazer rivers (skip in dogfood if tight; fast ~300ms each)
			wg.Add(1)
			go func() {
				defer wg.Done()
				qToks := rss.TitleTokens(query)
				for _, agg := range []struct {
					name string
					url  string
				}{
					{"memeorandum", rss.MemeorandumFeedURL},
					{"mediagazer", rss.MediagazerFeedURL},
				} {
					res, ferr := client.FetchFeed(ctx, agg.url, agg.name, "", "aggregators", "", "", "", "")
					if ferr != nil {
						var rlErr *cliutil.RateLimitError
						if errors.As(ferr, &rlErr) {
							aggRateErr = ferr
							return
						}
						aggFailures = append(aggFailures, rss.FetchFailure{Source: agg.name, Target: agg.url, Error: ferr.Error()})
						continue
					}
					for _, a := range res.Articles {
						hay := strings.ToLower(a.CleanTitle + " " + a.Summary)
						matches := 0
						for _, tok := range qToks {
							if strings.Contains(hay, tok) {
								matches++
							}
						}
						if len(qToks) > 0 && matches == len(qToks) {
							aggArticles = append(aggArticles, a)
						}
					}
				}
			}()

			wg.Wait()

			var rateErr *cliutil.RateLimitError
			if errors.As(searchErr, &rateErr) {
				return classifyNewsError(cmd, flags, searchErr)
			}
			if errors.As(topErr, &rateErr) {
				return classifyNewsError(cmd, flags, topErr)
			}
			if aggRateErr != nil {
				return classifyNewsError(cmd, flags, aggRateErr)
			}

			failures := make([]rss.FetchFailure, 0)
			articles := make([]rss.Article, 0)
			totalAttempted := 3 // google-top + memeorandum + mediagazer
			if searchErr != nil {
				totalAttempted++
				failures = append(failures, rss.FetchFailure{Source: "search", Target: query, Error: searchErr.Error()})
			} else if searchRes != nil {
				totalAttempted += len(searchRes.SourcesUsed) + len(searchRes.FetchFailures)
				articles = append(articles, searchRes.Items...)
				failures = append(failures, searchRes.FetchFailures...)
			}
			if topErr != nil {
				failures = append(failures, rss.FetchFailure{Source: "google-top", Error: topErr.Error()})
			}
			articles = append(articles, aggArticles...)
			failures = append(failures, aggFailures...)

			if searchErr != nil && len(articles) == 0 && len(topClusters) == 0 {
				return classifyNewsError(cmd, flags, searchErr)
			}

			verdict := rss.ComputeCorroboration(query, days, minOutlets, articles, topClusters, failures)
			warnFetchFailures(cmd, failures, totalAttempted)

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), verdict, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Query: %s (%dd)\nVerdict: %s (%d independent outlets, %d front-page cluster matches, %d syndicators stripped)\n",
				verdict.Query, verdict.Days, verdict.Verdict, verdict.IndependentOutlets, verdict.FrontPageMatches, verdict.SyndicatorsStripped)
			if len(verdict.Outlets) > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "Outlets: %s\n", strings.Join(verdict.Outlets, ", "))
			}
			if len(verdict.LeadStories) > 0 {
				fmt.Fprintln(cmd.OutOrStdout())
				return printAutoTable(cmd.OutOrStdout(), articleRowsForTable(verdict.LeadStories))
			}
			return nil
		},
	}

	cmd.Flags().IntVar(&days, "days", 7, "Recency window in days to evaluate corroboration")
	cmd.Flags().IntVar(&minOutlets, "min-outlets", 2, "Minimum independent outlets required for multi-outlet verdict")
	cmd.Flags().StringVar(&lang, "lang", "en-US", "Language edition for Google News RSS")
	cmd.Flags().StringVar(&country, "country", "US", "Country code for Google News RSS")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store for optional synced packs/clusters")
	return cmd
}
