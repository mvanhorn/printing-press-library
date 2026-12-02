// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source computed
// pp:novel-static-reference

package cli

import (
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/spf13/cobra"
)

type topicsResponse struct {
	GoogleTopics []string          `json:"google_topics"`
	CuratedPacks []rss.PackSummary `json:"curated_packs"`
}

func newTopicsCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "topics",
		Short: "List supported Google News section topics and bundled curated OPML packs",
		Example: strings.Trim(`
  news-rss-pp-cli topics
  news-rss-pp-cli topics --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "computed",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "topics")
			}
			resp := topicsResponse{
				GoogleTopics: rss.GoogleTopics,
				CuratedPacks: rss.CuratedPackSummaries(),
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			rows := make([]map[string]any, 0, len(resp.GoogleTopics)+len(resp.CuratedPacks))
			for _, t := range resp.GoogleTopics {
				rows = append(rows, map[string]any{
					"kind":        "google-topic",
					"name":        t,
					"feeds":       "-",
					"default_on":  true,
					"description": "Google News RSS section feed (use with: top --topic " + t + ")",
				})
			}
			for _, p := range resp.CuratedPacks {
				rows = append(rows, map[string]any{
					"kind":        "opml-pack",
					"name":        p.Name,
					"feeds":       p.FeedCount,
					"default_on":  p.DefaultOn,
					"description": p.Description,
				})
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}
	return cmd
}
