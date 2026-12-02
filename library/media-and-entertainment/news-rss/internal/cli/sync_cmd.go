// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
	"github.com/spf13/cobra"
)

type syncSummary struct {
	FeedsChecked     int                `json:"feeds_checked"`
	FeedsUpdated     int                `json:"feeds_updated"`
	NotModified      int                `json:"not_modified"`
	ArticlesUpserted int                `json:"articles_upserted"`
	ClustersUpserted int                `json:"clusters_upserted"`
	Curtailed        bool               `json:"curtailed,omitempty"`
	FetchFailures    []rss.FetchFailure `json:"fetch_failures,omitempty"`
}

// defaultSyncResources declares the local resources supported by sync --resources.
func defaultSyncResources() []string {
	return []string{"feeds", "articles", "clusters"}
}

func newSyncCmd(flags *rootFlags) *cobra.Command {
	var (
		pack         string
		resourcesCSV string
		maxPages     int
		limitFeeds   int
		skipClusters bool
		dbPathFlag   string
	)

	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync enabled curated packs, custom OPML feeds, and top clusters into local SQLite FTS5",
		Long: strings.TrimSpace(`
Fetch enabled RSS and Atom feeds into local SQLite using conditional GETs (ETag and If-Modified-Since) and a 4 MiB streaming XML parser.
Seeds the bundled curated packs automatically on first run and indexes full-text bodies into SQLite FTS5 for offline search, inbox, read, overlap, and audit.
`),
		Example: strings.Trim(`
  news-rss-pp-cli sync
  news-rss-pp-cli sync --pack tech-ai --json
  news-rss-pp-cli sync --limit-feeds 5 --agent
`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "live",
			"pp:happy-args":  "--limit-feeds=3",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "sync")
			}
			if isVerifyOffline() {
				// Seed schema in verify mock mode so data-pipeline probes see a valid SQLite store without dialing live hosts.
				if st, serr := store.OpenWithContext(cmd.Context(), resolveNewsDBPath(dbPathFlag)); serr == nil {
					_, _ = seedCuratedFeedsIfEmpty(cmd.Context(), st)
					_ = st.Close()
				}
				return printJSONFiltered(cmd.OutOrStdout(), syncSummary{}, flags)
			}

			skipFeeds := false
			selectedResources := splitCSV(resourcesCSV)
			if len(selectedResources) > 0 {
				wantClusters := false
				wantFeeds := false
				for _, r := range selectedResources {
					switch strings.ToLower(r) {
					case "clusters":
						wantClusters = true
					case "feeds", "articles":
						wantFeeds = true
					default:
						return usageErr(fmt.Errorf("unknown resource %q for --resources; valid: %s", r, strings.Join(defaultSyncResources(), ", ")))
					}
				}
				if !wantClusters {
					skipClusters = true
				}
				if !wantFeeds {
					skipFeeds = true
				}
			}
			if maxPages > 0 && (limitFeeds == 0 || maxPages < limitFeeds) {
				limitFeeds = maxPages
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			st, err := store.OpenWithContext(ctx, resolveNewsDBPath(dbPathFlag))
			if err != nil {
				return err
			}
			defer st.Close()

			if _, err := seedCuratedFeedsIfEmpty(ctx, st); err != nil {
				return err
			}

			var feeds []store.NewsFeed
			curtailed := false
			if !skipFeeds {
				feeds, err = st.ListFeeds(ctx, pack, true)
				if err != nil {
					return err
				}
				if cliutil.IsDogfoodEnv() && (limitFeeds <= 0 || limitFeeds > 3) {
					limitFeeds = 3
					curtailed = true
				}
				if limitFeeds > 0 && len(feeds) > limitFeeds {
					feeds = feeds[:limitFeeds]
				}
			}

			client := newRSSClient(flags)

			type feedResult struct {
				feed store.NewsFeed
				res  *rss.FeedFetchResult
				err  error
			}
			sem := make(chan struct{}, 6)
			ch := make(chan feedResult, len(feeds))
			var wg sync.WaitGroup
			for _, f := range feeds {
				wg.Add(1)
				go func(feed store.NewsFeed) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					res, ferr := client.FetchFeed(ctx, feed.URL, "rss-pack", feed.ID, feed.Pack, feed.Category, feed.ETag, feed.LastModified, feed.UserAgent)
					ch <- feedResult{feed: feed, res: res, err: ferr}
				}(f)
			}
			wg.Wait()
			close(ch)

			// Drain results and propagate any HTTP 429 rate limit BEFORE writing ETags or articles.
			collected := make([]feedResult, 0, len(feeds))
			var rateErr *cliutil.RateLimitError
			for r := range ch {
				if r.err != nil && errors.As(r.err, &rateErr) {
					return classifyNewsError(cmd, flags, r.err)
				}
				collected = append(collected, r)
			}

			summary := syncSummary{
				FeedsChecked:  len(feeds),
				Curtailed:     curtailed,
				FetchFailures: make([]rss.FetchFailure, 0),
			}
			var toUpsert []store.NewsArticle
			for _, r := range collected {
				if r.err != nil || r.res == nil || r.res.NotModified {
					continue
				}
				for _, a := range r.res.Articles {
					toUpsert = append(toUpsert, rssArticleToStore(a))
				}
			}

			// Upsert articles BEFORE advancing feed ETags so a failed upsert never drops articles behind 304.
			if len(toUpsert) > 0 {
				n, uerr := st.UpsertNewsArticles(ctx, toUpsert)
				if uerr != nil {
					return uerr
				}
				summary.ArticlesUpserted = n
			}

			for _, r := range collected {
				if r.err != nil {
					if uerr := st.UpdateFeedSyncState(ctx, r.feed.ID, 0, "", "", r.err.Error(), r.feed.ItemCount); uerr != nil {
						return uerr
					}
					summary.FetchFailures = append(summary.FetchFailures, rss.FetchFailure{
						Source: r.feed.Name,
						Target: rss.RedactURL(r.feed.URL),
						Error:  r.err.Error(),
					})
					continue
				}
				if r.res.NotModified {
					summary.NotModified++
					if uerr := st.UpdateFeedSyncState(ctx, r.feed.ID, 304, r.res.ETag, r.res.LastModified, "", r.feed.ItemCount); uerr != nil {
						return uerr
					}
					continue
				}
				summary.FeedsUpdated++
				if uerr := st.UpdateFeedSyncState(ctx, r.feed.ID, r.res.StatusCode, r.res.ETag, r.res.LastModified, "", len(r.res.Articles)); uerr != nil {
					return uerr
				}
			}

			totalAttempted := summary.FeedsChecked
			if !skipClusters {
				totalAttempted++
				_, clusters, cerr := client.FetchGoogleTop(ctx, "", "en-US", "US", "US:en")
				if cerr != nil {
					if errors.As(cerr, &rateErr) {
						return classifyNewsError(cmd, flags, cerr)
					}
					summary.FetchFailures = append(summary.FetchFailures, rss.FetchFailure{
						Source: "google-top",
						Target: "https://news.google.com/rss",
						Error:  cerr.Error(),
					})
				} else if len(clusters) > 0 {
					storeClusters := make([]store.NewsCluster, 0, len(clusters))
					for _, cl := range clusters {
						storeClusters = append(storeClusters, rssClusterToStore(cl))
					}
					cn, uerr := st.UpsertNewsClusters(ctx, storeClusters)
					if uerr != nil {
						return uerr
					}
					summary.ClustersUpserted = cn
				}
			}

			warnFetchFailures(cmd, summary.FetchFailures, totalAttempted)

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), summary, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Synced %d feed(s): %d updated, %d not modified (304), %d articles upserted, %d clusters saved, %d failed.\n",
				summary.FeedsChecked, summary.FeedsUpdated, summary.NotModified, summary.ArticlesUpserted, summary.ClustersUpserted, len(summary.FetchFailures))
			return nil
		},
	}

	cmd.Flags().StringVar(&pack, "pack", "", "Sync only feeds belonging to one pack (for example tech-ai, newsletters-substacks)")
	cmd.Flags().StringVar(&resourcesCSV, "resources", "", "Comma-separated local resources to sync (feeds, articles, clusters)")
	cmd.Flags().IntVar(&maxPages, "max-pages", 0, "Cap synced feed count per invocation (alias for --limit-feeds)")
	cmd.Flags().IntVar(&limitFeeds, "limit-feeds", 0, "Maximum number of feeds to sync in this run (0 = all enabled)")
	cmd.Flags().BoolVar(&skipClusters, "skip-clusters", false, "Skip refreshing Google News Top Stories clusters")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}
