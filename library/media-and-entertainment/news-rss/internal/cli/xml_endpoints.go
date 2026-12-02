// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		wireXMLEndpointOverrides(root, flags)
	})
}

func findNestedCommand(root *cobra.Command, path ...string) *cobra.Command {
	cur := root
	for _, name := range path {
		if cur == nil {
			return nil
		}
		var next *cobra.Command
		for _, c := range cur.Commands() {
			if c.Name() == name {
				next = c
				break
			}
		}
		cur = next
	}
	return cur
}

// wireXMLEndpointOverrides replaces the JSON-only generated RunE on raw RSS/XML spec endpoints
// so they parse real RSS 2.0 / Atom XML through internal/source/rss instead of rejecting XML bodies.
func wireXMLEndpointOverrides(root *cobra.Command, flags *rootFlags) {
	if cmd := findNestedCommand(root, "aggregators", "memeorandum"); cmd != nil {
		cmd.Annotations["mcp:read-only"] = "true"
		cmd.Annotations["pp:data-source"] = "live"
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "aggregators memeorandum")
			}
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"source": "memeorandum", "items": make([]rss.Article, 0)}, flags)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			res, err := newRSSClient(flags).FetchFeed(ctx, rss.MemeorandumFeedURL, "memeorandum", "", "aggregators", "POLITICS", "", "", "")
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}
			return renderXMLFeedEndpoint(cmd, flags, "memeorandum", res.FeedTitle, res.Articles, res.Clusters)
		}
	}

	if cmd := findNestedCommand(root, "aggregators", "mediagazer"); cmd != nil {
		cmd.Annotations["mcp:read-only"] = "true"
		cmd.Annotations["pp:data-source"] = "live"
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "aggregators mediagazer")
			}
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"source": "mediagazer", "items": make([]rss.Article, 0)}, flags)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			res, err := newRSSClient(flags).FetchFeed(ctx, rss.MediagazerFeedURL, "mediagazer", "", "aggregators", "MEDIA", "", "", "")
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}
			return renderXMLFeedEndpoint(cmd, flags, "mediagazer", res.FeedTitle, res.Articles, res.Clusters)
		}
	}

	if cmd := findNestedCommand(root, "google", "top"); cmd != nil {
		cmd.Annotations["pp:data-source"] = "live"
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "google top")
			}
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"source": "google-news", "items": make([]rss.Article, 0), "clusters": make([]rss.Cluster, 0)}, flags)
			}
			lang, _ := cmd.Flags().GetString("lang")
			country, _ := cmd.Flags().GetString("country")
			edition, _ := cmd.Flags().GetString("edition")
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			items, clusters, err := newRSSClient(flags).FetchGoogleTop(ctx, "", lang, country, edition)
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}
			return renderXMLFeedEndpoint(cmd, flags, "google-news", "Google News Top Stories", items, clusters)
		}
	}

	if cmd := findNestedCommand(root, "google", "search"); cmd != nil {
		cmd.Annotations["pp:data-source"] = "live"
		cmd.Annotations["pp:happy-args"] = "--query=Anthropic"
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if !hasChangedLocalFlags(cmd) && len(args) == 0 && !flags.dryRun {
				if flags.asJSON {
					_ = printJSONFiltered(cmd.OutOrStdout(), map[string]any{"error": "requires input", "usage": cmd.CommandPath() + " --help"}, flags)
					return usageErr(fmt.Errorf("%q requires --query", cmd.CommandPath()))
				}
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "google search")
			}
			q, _ := cmd.Flags().GetString("query")
			if strings.TrimSpace(q) == "" {
				q, _ = cmd.Flags().GetString("q")
			}
			if strings.TrimSpace(q) == "" {
				return usageErr(fmt.Errorf("required flag \"query\" not set"))
			}
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"source": "google-news", "query": q, "items": make([]rss.Article, 0)}, flags)
			}
			lang, _ := cmd.Flags().GetString("lang")
			country, _ := cmd.Flags().GetString("country")
			edition, _ := cmd.Flags().GetString("edition")
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			items, err := newRSSClient(flags).FetchGoogleSearch(ctx, rss.SearchOptions{Query: q, Lang: lang, Country: country, Edition: edition})
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}
			return renderXMLFeedEndpoint(cmd, flags, "google-news", "Google News Search: "+q, items, nil)
		}
	}

	if cmd := findNestedCommand(root, "google", "topic"); cmd != nil {
		cmd.Annotations["pp:data-source"] = "live"
		cmd.Annotations["pp:happy-args"] = "topic=TECHNOLOGY"
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "google topic")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				return usageErr(fmt.Errorf("topic argument is required (%s)", strings.Join(rss.GoogleTopics, ", ")))
			}
			topic, ok := rss.NormalizeTopic(args[0])
			if !ok {
				return usageErr(fmt.Errorf("invalid topic %q; valid topics: %s", args[0], strings.Join(rss.GoogleTopics, ", ")))
			}
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"source": "google-news", "topic": topic, "items": make([]rss.Article, 0), "clusters": make([]rss.Cluster, 0)}, flags)
			}
			lang, _ := cmd.Flags().GetString("lang")
			country, _ := cmd.Flags().GetString("country")
			edition, _ := cmd.Flags().GetString("edition")
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			items, clusters, err := newRSSClient(flags).FetchGoogleTop(ctx, topic, lang, country, edition)
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}
			return renderXMLFeedEndpoint(cmd, flags, "google-news", "Google News Topic: "+topic, items, clusters)
		}
	}

	if cmd := findNestedCommand(root, "bing"); cmd != nil {
		cmd.Annotations["pp:data-source"] = "live"
		cmd.Annotations["pp:happy-args"] = "--query=Anthropic"
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if !hasChangedLocalFlags(cmd) && len(args) == 0 && !flags.dryRun {
				if flags.asJSON {
					_ = printJSONFiltered(cmd.OutOrStdout(), map[string]any{"error": "requires input", "usage": cmd.CommandPath() + " --help"}, flags)
					return usageErr(fmt.Errorf("%q requires --query", cmd.CommandPath()))
				}
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "bing")
			}
			q, _ := cmd.Flags().GetString("query")
			if strings.TrimSpace(q) == "" {
				q, _ = cmd.Flags().GetString("q")
			}
			if strings.TrimSpace(q) == "" {
				return usageErr(fmt.Errorf("required flag \"query\" not set"))
			}
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"source": "bing-news", "query": q, "items": make([]rss.Article, 0)}, flags)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			items, err := newRSSClient(flags).FetchBingSearch(ctx, rss.SearchOptions{Query: q})
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}
			return renderXMLFeedEndpoint(cmd, flags, "bing-news", "Bing News Search: "+q, items, nil)
		}
	}
}

func renderXMLFeedEndpoint(cmd *cobra.Command, flags *rootFlags, source, title string, items []rss.Article, clusters []rss.Cluster) error {
	payload := map[string]any{
		"source": source,
		"title":  title,
		"items":  items,
	}
	if len(clusters) > 0 {
		payload["clusters"] = clusters
	}
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), payload, flags)
	}
	if len(items) == 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "No items returned from %s.\n", source)
		return nil
	}
	return printAutoTable(cmd.OutOrStdout(), articleRowsForTable(items))
}
