// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/spf13/cobra"
)

type topResponse struct {
	Topic         string             `json:"topic"`
	Clusters      []rss.Cluster      `json:"clusters"`
	Items         []rss.Article      `json:"items"`
	Aggregators   []rss.Article      `json:"aggregators,omitempty"`
	FetchFailures []rss.FetchFailure `json:"fetch_failures,omitempty"`
}

func newTopCmd(flags *rootFlags) *cobra.Command {
	var (
		topic           string
		lang            string
		country         string
		edition         string
		limit           int
		withAggregators bool
	)

	cmd := &cobra.Command{
		Use:   "top",
		Short: "Fetch Google News Top Stories or section topic clusters ranked by independent outlets",
		Long: strings.TrimSpace(`
Fetch Google News Top Stories or section headlines (WORLD, BUSINESS, TECHNOLOGY, SPORTS, ENTERTAINMENT, SCIENCE),
parse multi-outlet <ol><li> story clusters, and optionally include Memeorandum and Mediagazer editorial picks.
`),
		Example: strings.Trim(`
  news-rss-pp-cli top --limit 10
  news-rss-pp-cli top --topic TECHNOLOGY --limit 10 --agent
  news-rss-pp-cli top --with-aggregators --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--topic=TECHNOLOGY;--limit=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "top")
			}
			canonicalTopic := "TOP"
			if strings.TrimSpace(topic) != "" {
				t, ok := rss.NormalizeTopic(topic)
				if !ok {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("invalid --topic %q; valid topics: %s", topic, strings.Join(rss.GoogleTopics, ", ")))
				}
				canonicalTopic = t
			}
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), topResponse{
					Topic:    canonicalTopic,
					Clusters: make([]rss.Cluster, 0),
					Items:    make([]rss.Article, 0),
				}, flags)
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			client := newRSSClient(flags)
			items, clusters, err := client.FetchGoogleTop(ctx, topic, lang, country, edition)
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}

			sort.SliceStable(clusters, func(i, j int) bool {
				if clusters[i].OutletCount != clusters[j].OutletCount {
					return clusters[i].OutletCount > clusters[j].OutletCount
				}
				return clusters[i].PublishedAt > clusters[j].PublishedAt
			})
			if limit > 0 && len(clusters) > limit {
				clusters = clusters[:limit]
			}
			if limit > 0 && len(items) > limit {
				items = items[:limit]
			}

			var aggItems []rss.Article
			var failures []rss.FetchFailure
			if withAggregators {
				for _, agg := range []struct {
					name string
					url  string
				}{
					{"memeorandum", rss.MemeorandumFeedURL},
					{"mediagazer", rss.MediagazerFeedURL},
				} {
					res, ferr := client.FetchFeed(ctx, agg.url, agg.name, "", "aggregators", canonicalTopic, "", "", "")
					if ferr != nil {
						var rlErr *cliutil.RateLimitError
						if errors.As(ferr, &rlErr) {
							return classifyNewsError(cmd, flags, ferr)
						}
						failures = append(failures, rss.FetchFailure{Source: agg.name, Target: rss.RedactURL(agg.url), Error: ferr.Error()})
						continue
					}
					for i, a := range res.Articles {
						if limit > 0 && i >= limit {
							break
						}
						aggItems = append(aggItems, a)
					}
				}
				warnFetchFailures(cmd, failures, 3)
			}

			resp := topResponse{
				Topic:         canonicalTopic,
				Clusters:      clusters,
				Items:         items,
				Aggregators:   aggItems,
				FetchFailures: failures,
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			if len(clusters) == 0 && len(items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No top stories returned.")
				return nil
			}
			if len(clusters) > 0 {
				rows := make([]map[string]any, 0, len(clusters))
				for _, cl := range clusters {
					outlets := make([]string, 0, len(cl.Outlets))
					for _, o := range cl.Outlets {
						outlets = append(outlets, o.Publisher)
					}
					rows = append(rows, map[string]any{
						"outlets":  cl.OutletCount,
						"date":     cl.PublishedDate,
						"headline": cl.CleanHeadline,
						"sources":  strings.Join(outlets, ", "),
					})
				}
				return printAutoTable(cmd.OutOrStdout(), rows)
			}
			return printAutoTable(cmd.OutOrStdout(), articleRowsForTable(items))
		},
	}

	cmd.Flags().StringVar(&topic, "topic", "", "Section topic: WORLD, BUSINESS, TECHNOLOGY, SPORTS, ENTERTAINMENT, or SCIENCE")
	cmd.Flags().StringVar(&lang, "lang", "en-US", "Language edition for Google News RSS")
	cmd.Flags().StringVar(&country, "country", "US", "Two-letter country code for Google News RSS")
	cmd.Flags().StringVar(&edition, "edition", "", "Google News edition identifier (defaults to COUNTRY:lang)")
	cmd.Flags().IntVar(&limit, "limit", 15, "Maximum clusters and items to return")
	cmd.Flags().BoolVar(&withAggregators, "with-aggregators", false, "Also fetch Memeorandum and Mediagazer editorial rivers")
	return cmd
}
