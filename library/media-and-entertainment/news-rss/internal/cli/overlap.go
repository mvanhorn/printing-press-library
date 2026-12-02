// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
	"github.com/spf13/cobra"
)

type overlapGroup struct {
	Headline           string   `json:"headline"`
	FeedCount          int      `json:"feed_count"`
	Packs              []string `json:"packs"`
	Publishers         []string `json:"publishers"`
	MainstreamClusters int      `json:"mainstream_clusters"`
	CrossesMainstream  bool     `json:"crosses_mainstream"`
	LeadURL            string   `json:"lead_url"`
	ArticleIDs         []string `json:"article_ids"`
}

type overlapResponse struct {
	Hours        int            `json:"hours"`
	MinFeeds     int            `json:"min_feeds"`
	ScannedItems int            `json:"scanned_items"`
	Groups       []overlapGroup `json:"groups"`
}

func newNovelOverlapCmd(flags *rootFlags) *cobra.Command {
	var (
		hours      int
		minFeeds   int
		pack       string
		limit      int
		dbPathFlag string
	)

	cmd := &cobra.Command{
		Use:   "overlap",
		Short: "Find stories echoed across multiple subscribed feeds or crossing into mainstream clusters",
		Long: strings.TrimSpace(`
Use this command to find stories converging across multiple independent subscribed feeds or crossing between niche packs and mainstream clusters in local SQLite.
Do NOT use this command for live web-wide corroboration of an arbitrary query (use 'corroborate' instead) or live front-page clusters (use 'top' instead).
`),
		Example: strings.Trim(`
  news-rss-pp-cli overlap --hours 48 --agent
  news-rss-pp-cli overlap --pack tech-ai --min-feeds 2 --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "overlap")
			}
			dbPath := resolveNewsDBPath(dbPathFlag)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: news-rss-pp-cli sync --db %s\n", dbPath, dbPath)
				resp := overlapResponse{Hours: hours, MinFeeds: minFeeds, Groups: make([]overlapGroup, 0)}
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

			// Drain-first reads from articles, feed memberships, and clusters.
			articles, err := st.ListNewsArticles(ctx, pack, false, hours, 500)
			if err != nil {
				return err
			}
			articleIDs := make([]string, 0, len(articles))
			for _, a := range articles {
				articleIDs = append(articleIDs, a.ID)
			}
			memberships, err := st.ListArticleMemberships(ctx, articleIDs)
			if err != nil {
				return err
			}
			clusters, err := st.ListNewsClusters(ctx, hours, 200)
			if err != nil {
				return err
			}

			type accGroup struct {
				headline   string
				leadURL    string
				feeds      map[string]bool
				packs      map[string]bool
				publishers map[string]bool
				ids        []string
				clusters   int
			}
			var groups []*accGroup

			for _, a := range articles {
				urlKey := strings.TrimRight(strings.ToLower(a.CanonicalURL), "/")
				var matched *accGroup
				for _, g := range groups {
					if urlKey != "" && urlKey == strings.TrimRight(strings.ToLower(g.leadURL), "/") {
						matched = g
						break
					}
					if rss.JaccardSimilarity(g.headline, a.CleanTitle) >= 0.55 {
						matched = g
						break
					}
				}
				if matched == nil {
					lead := a.CanonicalURL
					if lead == "" {
						lead = a.URL
					}
					matched = &accGroup{
						headline:   a.CleanTitle,
						leadURL:    lead,
						feeds:      make(map[string]bool),
						packs:      make(map[string]bool),
						publishers: make(map[string]bool),
					}
					groups = append(groups, matched)
				}
				addedMembership := false
				for _, m := range memberships[a.ID] {
					if pack != "" && m.Pack != pack {
						continue
					}
					if m.FeedID != "" {
						matched.feeds[m.FeedID] = true
						addedMembership = true
					}
					if m.Pack != "" {
						matched.packs[m.Pack] = true
					}
				}
				if !addedMembership {
					feedKey := a.FeedID
					if feedKey == "" {
						feedKey = a.PublisherDomain
					}
					if feedKey != "" {
						matched.feeds[feedKey] = true
					}
					if a.Pack != "" {
						matched.packs[a.Pack] = true
					}
				}
				if a.Publisher != "" {
					matched.publishers[a.Publisher] = true
				}
				matched.ids = append(matched.ids, a.ID)
			}

			// Match groups against synced mainstream Google News clusters.
			for _, g := range groups {
				for _, cl := range clusters {
					if rss.JaccardSimilarity(g.headline, cl.CleanHeadline) >= 0.45 {
						g.clusters++
					}
				}
			}

			outGroups := make([]overlapGroup, 0)
			for _, g := range groups {
				crosses := g.clusters > 0
				if len(g.feeds) < minFeeds && !crosses {
					continue
				}
				packs := mapKeysSorted(g.packs)
				pubs := mapKeysSorted(g.publishers)
				outGroups = append(outGroups, overlapGroup{
					Headline:           g.headline,
					FeedCount:          len(g.feeds),
					Packs:              packs,
					Publishers:         pubs,
					MainstreamClusters: g.clusters,
					CrossesMainstream:  crosses,
					LeadURL:            g.leadURL,
					ArticleIDs:         g.ids,
				})
			}

			sort.SliceStable(outGroups, func(i, j int) bool {
				scoreI := outGroups[i].FeedCount + outGroups[i].MainstreamClusters*2
				scoreJ := outGroups[j].FeedCount + outGroups[j].MainstreamClusters*2
				if scoreI != scoreJ {
					return scoreI > scoreJ
				}
				return outGroups[i].Headline < outGroups[j].Headline
			})
			if limit > 0 && len(outGroups) > limit {
				outGroups = outGroups[:limit]
			}

			resp := overlapResponse{
				Hours:        hours,
				MinFeeds:     minFeeds,
				ScannedItems: len(articles),
				Groups:       outGroups,
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			if len(outGroups) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No cross-feed overlaps found across %d synced articles in the last %dh.\n", len(articles), hours)
				return nil
			}
			rows := make([]map[string]any, 0, len(outGroups))
			for _, g := range outGroups {
				rows = append(rows, map[string]any{
					"feeds":      g.FeedCount,
					"mainstream": g.CrossesMainstream,
					"packs":      strings.Join(g.Packs, ","),
					"publishers": strings.Join(g.Publishers, ", "),
					"headline":   g.Headline,
				})
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}

	cmd.Flags().IntVar(&hours, "hours", 48, "Lookback window in hours across local articles and clusters")
	cmd.Flags().IntVar(&minFeeds, "min-feeds", 2, "Minimum independent feeds required to report a convergence group")
	cmd.Flags().StringVar(&pack, "pack", "", "Optional pack filter")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum overlap groups to return")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func mapKeysSorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
