// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/spf13/cobra"
)

type geoResponse struct {
	Location string        `json:"location"`
	Items    []rss.Article `json:"items"`
	Clusters []rss.Cluster `json:"clusters,omitempty"`
}

func newGeoCmd(flags *rootFlags) *cobra.Command {
	var (
		lang    string
		country string
		edition string
		limit   int
	)

	cmd := &cobra.Command{
		Use:   "geo [location]",
		Short: "Fetch local and regional news headlines for a city, state, or country",
		Example: strings.Trim(`
  news-rss-pp-cli geo "Seattle" --limit 10
  news-rss-pp-cli geo "California" --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "location=Seattle;--limit=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "geo")
			}
			location := strings.TrimSpace(strings.Join(args, " "))
			if location == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("location argument is required (for example: news-rss-pp-cli geo Seattle)"))
			}
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), geoResponse{
					Location: location,
					Items:    make([]rss.Article, 0),
					Clusters: make([]rss.Cluster, 0),
				}, flags)
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			client := newRSSClient(flags)
			items, clusters, err := client.FetchGoogleGeo(ctx, location, lang, country, edition)
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}
			if len(items) == 1 && strings.EqualFold(strings.TrimSpace(items[0].CleanTitle), "This feed is not available.") {
				nf := notFoundErr(fmt.Errorf("no Google News geo feed available for location %q", location))
				writeAPIErrorEnvelope(cmd.OutOrStdout(), flags, nf, ExitCode(nf))
				return nf
			}
			if limit > 0 && len(items) > limit {
				items = items[:limit]
			}
			if limit > 0 && len(clusters) > limit {
				clusters = clusters[:limit]
			}
			resp := geoResponse{Location: location, Items: items, Clusters: clusters}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			if len(items) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No regional headlines found for %q.\n", location)
				return nil
			}
			return printAutoTable(cmd.OutOrStdout(), articleRowsForTable(items))
		},
	}

	cmd.Flags().StringVar(&lang, "lang", "en-US", "Language edition for Google News RSS")
	cmd.Flags().StringVar(&country, "country", "US", "Two-letter country code for Google News RSS")
	cmd.Flags().StringVar(&edition, "edition", "", "Google News edition identifier (defaults to COUNTRY:lang)")
	cmd.Flags().IntVar(&limit, "limit", 15, "Maximum regional headlines to return")
	return cmd
}
