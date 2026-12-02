// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
	"github.com/spf13/cobra"
)

func newSearchCmd(flags *rootFlags) *cobra.Command {
	var (
		pack       string
		publisher  string
		days       int
		limit      int
		dbPathFlag string
	)

	cmd := &cobra.Command{
		Use:   "search [query]",
		Short: "Offline SQLite FTS5 full-text search across synced newsletters and feeds",
		Long: strings.TrimSpace(`
Search locally synced RSS/Atom articles and full-text newsletter bodies using SQLite FTS5 BM25 ranking.
Do NOT use this command for live web-wide news search across Google News and Bing News; use 'news' instead.
`),
		Example: strings.Trim(`
  news-rss-pp-cli search "SQLite" --limit 10
  news-rss-pp-cli search "inference" --pack newsletters-substacks --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
			"pp:happy-args":  "query=AI;--limit=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "search")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("search query is required"))
			}
			dbPath := resolveNewsDBPath(dbPathFlag)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: news-rss-pp-cli sync --db %s\n", dbPath, dbPath)
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), make([]rss.Article, 0), flags)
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

			normPub := rss.NormalizeDomain(publisher)
			hits, err := st.SearchNewsArticles(ctx, query, pack, normPub, days, limit)
			if err != nil {
				return err
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := make([]rss.Article, 0, len(hits))
				for _, h := range hits {
					out = append(out, storeArticleToRSS(h))
				}
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}
			if len(hits) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No local articles matched %q.\n", query)
				return nil
			}
			rows := make([]map[string]any, 0, len(hits))
			for _, a := range hits {
				rows = append(rows, map[string]any{
					"id":        a.ID,
					"date":      a.PublishedDate,
					"pack":      a.Pack,
					"publisher": a.Publisher,
					"title":     a.CleanTitle,
				})
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}

	cmd.Flags().StringVar(&pack, "pack", "", "Restrict search to one feed pack")
	cmd.Flags().StringVar(&publisher, "publisher", "", "Restrict search to a publisher domain (for example simonwillison.net or reuters.com)")
	cmd.Flags().StringVar(&publisher, "site", "", "Alias for --publisher")
	_ = cmd.Flags().MarkHidden("site")
	cmd.Flags().IntVar(&days, "days", 0, "Restrict results to the last N days (0 = all synced history)")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum matching articles to return")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}
