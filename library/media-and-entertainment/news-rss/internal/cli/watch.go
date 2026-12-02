// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
	"github.com/spf13/cobra"
)

type watchRunEntry struct {
	Watch         store.NewsWatch    `json:"watch"`
	NewCount      int                `json:"new_count"`
	NewArticles   []rss.Article      `json:"new_articles"`
	FetchFailures []rss.FetchFailure `json:"fetch_failures,omitempty"`
}

func newNovelWatchCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Save recurring topic, domain, or pack beats and diff newly arrived stories",
		Long: strings.TrimSpace(`
Use this command to save recurring topic, site, or pack beats and diff only newly arrived stories since the previous run.
Do NOT use this command for one-off searches (use 'news' instead) or marking subscribed OPML feed items read/unread (use 'inbox' instead).
`),
		Example: strings.Trim(`
  news-rss-pp-cli watch add --name ai-press --query "Anthropic" --days 7
  news-rss-pp-cli watch list --json
  news-rss-pp-cli watch run --agent
`, "\n"),
		Annotations: map[string]string{
			"pp:parent-group": "true",
			"pp:data-source":  "auto",
		},
		RunE: parentNoSubcommandRunE(flags),
	}

	cmd.AddCommand(
		newWatchAddCmd(flags),
		newWatchListCmd(flags),
		newWatchRemoveCmd(flags),
		newWatchRunCmd(flags),
	)
	return cmd
}

func newWatchAddCmd(flags *rootFlags) *cobra.Command {
	var (
		name       string
		query      string
		site       string
		pack       string
		days       int
		dbPathFlag string
	)
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Save or update a recurring beat watchlist in local SQLite",
		Example: strings.Trim(`
  news-rss-pp-cli watch add --name ai-beat --query "Anthropic" --days 7
  news-rss-pp-cli watch add --name sec-8k --pack filings-releases
`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "local",
			"pp:happy-args":  "--name=ai-beat;--query=Anthropic;--dry-run",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "watch add")
			}
			if strings.TrimSpace(name) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--name is required"))
			}
			if strings.TrimSpace(query) == "" && strings.TrimSpace(site) == "" && strings.TrimSpace(pack) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one of --query, --site, or --pack is required"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			st, err := store.OpenWithContext(ctx, resolveNewsDBPath(dbPathFlag))
			if err != nil {
				return err
			}
			defer st.Close()
			w, err := st.UpsertWatch(ctx, store.NewsWatch{
				Name:  strings.TrimSpace(name),
				Query: strings.TrimSpace(query),
				Site:  rss.NormalizeDomain(site),
				Pack:  strings.TrimSpace(pack),
				Days:  days,
			})
			if err != nil {
				return err
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), w, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Saved watch %q (query=%q site=%q pack=%q days=%d).\n", w.Name, w.Query, w.Site, w.Pack, w.Days)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Unique beat name")
	cmd.Flags().StringVar(&query, "query", "", "Search query for live Google/Bing + local matching")
	cmd.Flags().StringVar(&site, "site", "", "Publisher domain filter (for example reuters.com)")
	cmd.Flags().StringVar(&pack, "pack", "", "Local pack filter (for example filings-releases, security)")
	cmd.Flags().IntVar(&days, "days", 7, "Recency window in days")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func newWatchListCmd(flags *rootFlags) *cobra.Command {
	var dbPathFlag string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List saved beat watchlists",
		Example: strings.Trim(`
  news-rss-pp-cli watch list
  news-rss-pp-cli watch list --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "watch list")
			}
			dbPath := resolveNewsDBPath(dbPathFlag)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), make([]store.NewsWatch, 0), flags)
				}
				fmt.Fprintln(cmd.OutOrStdout(), "No saved watches. Add one with: news-rss-pp-cli watch add --name ai-beat --query \"Anthropic\"")
				return nil
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			st, err := store.OpenReadOnlyContext(ctx, dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			watches, err := st.ListWatches(ctx)
			if err != nil {
				return err
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), watches, flags)
			}
			if len(watches) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No saved watches.")
				return nil
			}
			rows := make([]map[string]any, 0, len(watches))
			for _, w := range watches {
				rows = append(rows, map[string]any{
					"name":     w.Name,
					"query":    w.Query,
					"site":     w.Site,
					"pack":     w.Pack,
					"days":     w.Days,
					"last_run": w.LastRunAt,
				})
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func newWatchRemoveCmd(flags *rootFlags) *cobra.Command {
	var dbPathFlag string
	cmd := &cobra.Command{
		Use:   "remove [name]",
		Short: "Remove a saved beat watchlist and its seen history",
		Example: strings.Trim(`
  news-rss-pp-cli watch remove ai-beat
`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "local",
			"pp:happy-args":  "name=ai-beat;--dry-run",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "watch remove")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("watch name is required"))
			}
			target := strings.TrimSpace(args[0])
			dbPath := resolveNewsDBPath(dbPathFlag)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				resp := map[string]any{"name": target, "removed": 0}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "No local store yet; nothing removed for %q.\n", target)
				return nil
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			st, err := store.OpenWithContext(ctx, dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			removed, err := st.RemoveWatch(ctx, target)
			if err != nil {
				return err
			}
			resp := map[string]any{"name": target, "removed": removed}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Removed %d watch(es) matching %q.\n", removed, target)
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func newWatchRunCmd(flags *rootFlags) *cobra.Command {
	var (
		name       string
		noMarkSeen bool
		dbPathFlag string
	)
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run saved beat watchlists and return only newly arrived stories since the previous check",
		Example: strings.Trim(`
  news-rss-pp-cli watch run --agent
  news-rss-pp-cli watch run --name ai-beat --no-mark-seen --json
`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":        "auto",
			"pp:preview-happy-path": "true",
			"pp:happy-args":         "--no-mark-seen",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "watch run")
			}
			dbPath := resolveNewsDBPath(dbPathFlag)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local watches at %s\nadd one: news-rss-pp-cli watch add --name ai-beat --query \"Anthropic\"\n", dbPath)
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), make([]watchRunEntry, 0), flags)
				}
				return nil
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			st, err := store.OpenWithContext(ctx, dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			allWatches, err := st.ListWatches(ctx)
			if err != nil {
				return err
			}
			var targets []store.NewsWatch
			for _, w := range allWatches {
				if name == "" || w.Name == name {
					targets = append(targets, w)
				}
			}
			if len(targets) == 0 {
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), make([]watchRunEntry, 0), flags)
				}
				fmt.Fprintln(cmd.OutOrStdout(), "No saved watches matched.")
				return nil
			}

			client := newRSSClient(flags)
			type collectedWatch struct {
				watch       store.NewsWatch
				candidates  []rss.Article
				failures    []rss.FetchFailure
				fetchFailed bool
			}
			collected := make([]collectedWatch, 0, len(targets))
			var allFailures []rss.FetchFailure
			totalAttempted := 0

			// Phase 1: fetch/collect candidates for all target watches before mutating watch_seen.
			// If any watch fails fatally (e.g. rate limit), exit cleanly without consuming unseen stories.
			for _, w := range targets {
				var candidates []rss.Article
				var failures []rss.FetchFailure
				fetchFailed := false
				isPackOnly := w.Pack != "" && w.Query == "" && w.Site == ""
				if isPackOnly {
					localRows, lerr := st.ListUnseenNewsArticlesForWatch(ctx, w.Name, w.Pack, w.Days*24, 50)
					if lerr != nil {
						return lerr
					}
					for _, lr := range localRows {
						candidates = append(candidates, storeArticleToRSS(lr))
					}
				} else {
					if strings.EqualFold(flags.dataSource, "local") {
						return fmt.Errorf("watch %q requires live search (query=%q site=%q); re-run with --data-source live or auto", w.Name, w.Query, w.Site)
					}
					if !isVerifyOffline() {
						var localHits []rss.Article
						if w.Query != "" {
							localHits = localSearchIfPresent(ctx, dbPath, w.Query, w.Pack, w.Site, w.Days, 25)
						} else if w.Site != "" {
							localRows, lerr := st.ListUnseenNewsArticlesForWatch(ctx, w.Name, w.Pack, w.Days*24, 100)
							if lerr == nil {
								siteNorm := rss.NormalizeDomain(w.Site)
								for _, lr := range localRows {
									d := rss.NormalizeDomain(lr.PublisherDomain)
									if d == siteNorm || strings.HasSuffix(d, "."+siteNorm) {
										localHits = append(localHits, storeArticleToRSS(lr))
									}
								}
							}
						}
						q := w.Query
						if q == "" && w.Site != "" {
							q = "site:" + w.Site
						}
						res, serr := client.SearchMultiSource(ctx, rss.SearchOptions{
							Query:        q,
							Site:         w.Site,
							Days:         w.Days,
							Limit:        25,
							MaxPerDomain: 3,
							Sources:      []string{"google", "bing", "local"},
						}, localHits)
						if serr != nil {
							var rlErr *cliutil.RateLimitError
							if errors.As(serr, &rlErr) {
								return classifyNewsError(cmd, flags, serr)
							}
							fetchFailed = true
							totalAttempted++
							failures = append(failures, rss.FetchFailure{Source: "watch:" + w.Name, Target: q, Error: serr.Error()})
						} else {
							totalAttempted += len(res.SourcesUsed) + len(res.FetchFailures)
							candidates = res.Items
							failures = append(failures, res.FetchFailures...)
						}
					}
				}
				allFailures = append(allFailures, failures...)
				collected = append(collected, collectedWatch{
					watch:       w,
					candidates:  candidates,
					failures:    failures,
					fetchFailed: fetchFailed,
				})
			}

			// Phase 2: atomically claim unseen IDs in one write transaction (or filter read-only if --no-mark-seen).
			claimInput := make(map[string][]string)
			touchedWatches := make([]string, 0, len(collected))
			for _, cw := range collected {
				if !noMarkSeen && !cw.fetchFailed {
					keys := make([]string, 0, len(cw.candidates))
					for _, a := range cw.candidates {
						keys = append(keys, a.ID)
					}
					claimInput[cw.watch.Name] = keys
					touchedWatches = append(touchedWatches, cw.watch.Name)
				}
			}

			var claimedByWatch map[string]map[string]bool
			if len(claimInput) > 0 {
				var cerr error
				claimedByWatch, cerr = st.ClaimWatchSeenBatch(ctx, claimInput)
				if cerr != nil {
					return cerr
				}
			}

			entries := make([]watchRunEntry, 0, len(collected))
			for _, cw := range collected {
				var newKeySet map[string]bool
				if !noMarkSeen && !cw.fetchFailed {
					newKeySet = claimedByWatch[cw.watch.Name]
				} else {
					keys := make([]string, 0, len(cw.candidates))
					for _, a := range cw.candidates {
						keys = append(keys, a.ID)
					}
					var derr error
					newKeySet, derr = st.FilterAndMarkWatchSeen(ctx, cw.watch.Name, keys, false)
					if derr != nil {
						if len(claimedByWatch) > 0 {
							rbCtx, rbCancel := context.WithTimeout(context.Background(), 5*time.Second)
							_ = st.ReleaseWatchSeenBatch(rbCtx, claimedByWatch)
							rbCancel()
						}
						return derr
					}
				}
				newArts := make([]rss.Article, 0, len(newKeySet))
				for _, a := range cw.candidates {
					if newKeySet[a.ID] {
						newArts = append(newArts, a)
					}
				}
				entries = append(entries, watchRunEntry{
					Watch:         cw.watch,
					NewCount:      len(newArts),
					NewArticles:   newArts,
					FetchFailures: cw.failures,
				})
			}

			// Phase 3: render output and run any configured --deliver sink before finalizing seen state.
			warnFetchFailures(cmd, allFailures, totalAttempted)
			var outErr error
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				outErr = printJSONFiltered(cmd.OutOrStdout(), entries, flags)
			} else {
				rows := make([]map[string]any, 0)
				for _, e := range entries {
					for _, a := range e.NewArticles {
						rows = append(rows, map[string]any{
							"watch":     e.Watch.Name,
							"date":      a.PublishedDate,
							"publisher": a.Publisher,
							"title":     a.CleanTitle,
						})
					}
				}
				if len(rows) == 0 {
					_, outErr = fmt.Fprintf(cmd.OutOrStdout(), "Checked %d watch(es): 0 new articles since last run.\n", len(entries))
				} else {
					outErr = printAutoTable(cmd.OutOrStdout(), rows)
				}
			}

			if outErr == nil && flags.deliverBuf != nil {
				outErr = deliverCapturedOutput(flags)
				flags.deliverBuf = nil
			} else if outErr != nil {
				flags.deliverBuf = nil
			}

			// Phase 4: roll back claimed seen keys if writing or delivering failed; otherwise advance last_run_at.
			if outErr != nil {
				if len(claimedByWatch) > 0 {
					rbCtx, rbCancel := context.WithTimeout(context.Background(), 5*time.Second)
					_ = st.ReleaseWatchSeenBatch(rbCtx, claimedByWatch)
					rbCancel()
				}
				return outErr
			}
			if len(touchedWatches) > 0 {
				if terr := st.TouchWatchesLastRun(ctx, touchedWatches); terr != nil {
					return terr
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Run only one named watch (default: all saved watches)")
	cmd.Flags().BoolVar(&noMarkSeen, "no-mark-seen", false, "Preview new stories without advancing the seen cursor")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}
