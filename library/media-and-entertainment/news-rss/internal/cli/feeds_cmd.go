// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
	"github.com/spf13/cobra"
)

func newFeedsCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "feeds",
		Short: "Manage curated OPML packs and custom RSS/Atom feed subscriptions",
		Long:  "List, add, remove, preview, import/export OPML, and enable/disable curated RSS/Atom feed packs stored in local SQLite.",
		Annotations: map[string]string{
			"pp:parent-group": "true",
		},
		RunE: parentNoSubcommandRunE(flags),
	}

	cmd.AddCommand(
		newFeedsListCmd(flags),
		newFeedsPacksCmd(flags),
		newFeedsAddCmd(flags),
		newFeedsRemoveCmd(flags),
		newFeedsPreviewCmd(flags),
		newFeedsImportCmd(flags),
		newFeedsExportCmd(flags),
		newFeedsTogglePackCmd(flags, true),
		newFeedsTogglePackCmd(flags, false),
	)
	return cmd
}

func newFeedsListCmd(flags *rootFlags) *cobra.Command {
	var (
		pack        string
		enabledOnly bool
		dbPathFlag  string
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List subscribed RSS/Atom feeds and curated packs",
		Example: strings.Trim(`
  news-rss-pp-cli feeds list
  news-rss-pp-cli feeds list --pack tech-ai --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "feeds list")
			}
			dbPath := resolveNewsDBPath(dbPathFlag)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				// Show bundled default catalog when no DB exists yet so fresh installs see available feeds.
				curated := rss.CuratedFeeds()
				out := make([]store.NewsFeed, 0, len(curated))
				for _, f := range curated {
					if pack != "" && f.Pack != pack {
						continue
					}
					if enabledOnly && !f.Enabled {
						continue
					}
					out = append(out, store.NewsFeed{
						ID: f.ID, Name: f.Name, URL: f.URL, Pack: f.Pack, Category: f.Category, Enabled: f.Enabled,
					})
				}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), out, flags)
				}
				if len(out) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "No feeds matched.")
					return nil
				}
				return printFeedTable(cmd, out)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			st, err := store.OpenReadOnlyContext(ctx, dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			feeds, err := st.ListFeeds(ctx, pack, enabledOnly)
			if err != nil {
				return err
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), feeds, flags)
			}
			if len(feeds) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No feeds matched.")
				return nil
			}
			return printFeedTable(cmd, feeds)
		},
	}
	cmd.Flags().StringVar(&pack, "pack", "", "Filter feeds by pack name (for example tech-ai, mainstream-news)")
	cmd.Flags().BoolVar(&enabledOnly, "enabled", false, "Show only enabled feeds")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func newFeedsPacksCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "packs",
		Short: "List bundled curated OPML packs and feed counts",
		Example: strings.Trim(`
  news-rss-pp-cli feeds packs
  news-rss-pp-cli feeds packs --json
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "computed",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "feeds packs")
			}
			packs := rss.CuratedPackSummaries()
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), packs, flags)
			}
			rows := make([]map[string]any, 0, len(packs))
			for _, p := range packs {
				rows = append(rows, map[string]any{
					"pack":        p.Name,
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

func newFeedsAddCmd(flags *rootFlags) *cobra.Command {
	var (
		name       string
		pack       string
		category   string
		userAgent  string
		dbPathFlag string
	)
	cmd := &cobra.Command{
		Use:   "add [url]",
		Short: "Subscribe to a custom HTTPS RSS or Atom feed URL",
		Example: strings.Trim(`
  news-rss-pp-cli feeds add https://simonwillison.net/atom/everything/ --name "Simon Willison" --pack newsletters
`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "local",
			"pp:happy-args":  "url=https://simonwillison.net/atom/everything/;--dry-run",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "feeds add")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("feed URL is required"))
			}
			feedURL := strings.TrimSpace(args[0])
			if err := rss.ValidatePublicHTTPSURL(feedURL, false); err != nil {
				return usageErr(err)
			}
			if name == "" {
				name = rss.NormalizeDomain(feedURL)
			}
			if pack == "" {
				pack = "custom"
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
			persisted, err := st.UpsertFeedReturning(ctx, store.NewsFeed{
				ID:        "feed-" + rss.ArticleID(feedURL, name, ""),
				Name:      name,
				URL:       feedURL,
				Pack:      pack,
				Category:  category,
				Enabled:   true,
				UserAgent: userAgent,
			})
			if err != nil {
				return err
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), persisted, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Added feed %q (%s) in pack %q.\n", persisted.Name, persisted.URL, persisted.Pack)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Display name for the feed (defaults to hostname)")
	cmd.Flags().StringVar(&pack, "pack", "custom", "Pack name to assign the feed to")
	cmd.Flags().StringVar(&category, "category", "", "Optional feed category tag")
	cmd.Flags().StringVar(&userAgent, "user-agent", "", "Optional custom User-Agent header (for example for SEC EDGAR)")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func newFeedsRemoveCmd(flags *rootFlags) *cobra.Command {
	var dbPathFlag string
	cmd := &cobra.Command{
		Use:   "remove [id-or-url]",
		Short: "Remove a feed subscription by ID or URL",
		Example: strings.Trim(`
  news-rss-pp-cli feeds remove pack-bleepingcomputer
`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "local",
			"pp:happy-args":  "id=pack-bleepingcomputer;--dry-run",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "feeds remove")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("feed ID or URL is required"))
			}
			target := strings.TrimSpace(args[0])
			dbPath := resolveNewsDBPath(dbPathFlag)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				resp := map[string]any{"target": target, "removed": 0}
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
			removed, err := st.RemoveFeed(ctx, target)
			if err != nil {
				return err
			}
			resp := map[string]any{"target": target, "removed": removed}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Removed %d feed(s) matching %q.\n", removed, target)
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func newFeedsPreviewCmd(flags *rootFlags) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "preview [url]",
		Short: "Fetch and preview an HTTPS RSS or Atom feed without subscribing",
		Example: strings.Trim(`
  news-rss-pp-cli feeds preview https://simonwillison.net/atom/everything/ --limit 5
`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "url=https://feeds.bbci.co.uk/news/technology/rss.xml;--limit=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "feeds preview")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("feed URL is required"))
			}
			feedURL := strings.TrimSpace(args[0])
			if isVerifyOffline() {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"url":   feedURL,
					"title": "verify-offline",
					"items": make([]rss.Article, 0),
				}, flags)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			client := newRSSClient(flags)
			res, err := client.FetchFeed(ctx, feedURL, "preview", "", "preview", "", "", "", "")
			if err != nil {
				return classifyNewsError(cmd, flags, err)
			}
			items := res.Articles
			if limit > 0 && len(items) > limit {
				items = items[:limit]
			}
			out := map[string]any{
				"url":        feedURL,
				"title":      res.FeedTitle,
				"item_count": len(res.Articles),
				"etag":       res.ETag,
				"items":      items,
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}
			if len(items) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "Feed %q returned 0 items.\n", res.FeedTitle)
				return nil
			}
			return printAutoTable(cmd.OutOrStdout(), articleRowsForTable(items))
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum preview items to display")
	return cmd
}

func newFeedsImportCmd(flags *rootFlags) *cobra.Command {
	var (
		pack       string
		dbPathFlag string
	)
	cmd := &cobra.Command{
		Use:   "import [file.opml]",
		Short: "Import RSS/Atom subscriptions from a local OPML file (symlink-safe)",
		Example: strings.Trim(`
  news-rss-pp-cli feeds import subscriptions.opml --pack personal
`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "local",
			"pp:happy-args":  "file=example-value;--dry-run",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "feeds import")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("OPML file path is required"))
			}
			outlines, err := rss.ParseOPMLFile(strings.TrimSpace(args[0]))
			if err != nil {
				return err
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
			imported := 0
			skipped := 0
			for _, o := range outlines {
				if err := rss.ValidatePublicHTTPSURL(o.URL, false); err != nil {
					skipped++
					continue
				}
				targetPack := pack
				if targetPack == "" {
					if o.Category != "" {
						targetPack = strings.ToLower(strings.ReplaceAll(o.Category, " ", "-"))
					} else {
						targetPack = "opml-import"
					}
				}
				if err := st.UpsertFeed(ctx, store.NewsFeed{
					ID:       "opml-" + rss.ArticleID(o.URL, o.Name, ""),
					Name:     o.Name,
					URL:      o.URL,
					Pack:     targetPack,
					Category: o.Category,
					Enabled:  true,
				}); err != nil {
					return fmt.Errorf("storing imported feed %q: %w", o.Name, err)
				}
				imported++
			}
			resp := map[string]any{
				"file":     args[0],
				"imported": imported,
				"skipped":  skipped,
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Imported %d feed(s) from %s (skipped %d non-HTTPS/invalid).\n", imported, args[0], skipped)
			return nil
		},
	}
	cmd.Flags().StringVar(&pack, "pack", "", "Override pack name for imported feeds")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func newFeedsExportCmd(flags *rootFlags) *cobra.Command {
	var (
		pack       string
		outputFile string
		dbPathFlag string
	)
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export subscribed feeds as an OPML 2.0 XML document",
		Example: strings.Trim(`
  news-rss-pp-cli feeds export
  news-rss-pp-cli feeds export --pack tech-ai --output tech-ai.opml
`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "feeds export")
			}
			outlines := make([]rss.OPMLOutline, 0)
			dbPath := resolveNewsDBPath(dbPathFlag)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				for _, f := range rss.CuratedFeeds() {
					if pack != "" && f.Pack != pack {
						continue
					}
					outlines = append(outlines, rss.OPMLOutline{Name: f.Name, URL: f.URL, Category: f.Pack})
				}
			} else {
				ctx, cancel := boundCtx(cmd.Context(), flags)
				defer cancel()
				st, err := store.OpenReadOnlyContext(ctx, dbPath)
				if err != nil {
					return err
				}
				defer st.Close()
				feeds, err := st.ListFeeds(ctx, pack, false)
				if err != nil {
					return err
				}
				for _, f := range feeds {
					outlines = append(outlines, rss.OPMLOutline{Name: f.Name, URL: f.URL, Category: f.Pack})
				}
			}
			xmlBytes, err := rss.RenderOPML("News RSS Subscriptions", outlines)
			if err != nil {
				return err
			}
			if strings.TrimSpace(outputFile) != "" {
				if err := writeFileNoFollow0600(strings.TrimSpace(outputFile), xmlBytes); err != nil {
					return err
				}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"output": outputFile, "feeds": len(outlines)}, flags)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Exported %d feeds to %s.\n", len(outlines), outputFile)
				return nil
			}
			if wantsMachineOutput(flags) || flags.agent {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"feeds": len(outlines), "opml": string(xmlBytes)}, flags)
			}
			_, err = cmd.OutOrStdout().Write(xmlBytes)
			return err
		},
	}
	cmd.Flags().StringVar(&pack, "pack", "", "Export only feeds in this pack")
	cmd.Flags().StringVar(&outputFile, "output", "", "Write OPML XML to file path instead of stdout")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func newFeedsTogglePackCmd(flags *rootFlags, enable bool) *cobra.Command {
	var dbPathFlag string
	verb := "disable-pack"
	short := "Disable all feeds in a curated pack"
	if enable {
		verb = "enable-pack"
		short = "Enable all feeds in a curated pack"
	}
	cmd := &cobra.Command{
		Use:   verb + " [pack]",
		Short: short,
		Example: strings.Trim(fmt.Sprintf(`
  news-rss-pp-cli feeds %s security
`, verb), "\n"),
		Annotations: map[string]string{
			"pp:data-source": "local",
			"pp:happy-args":  "pack=security;--dry-run",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "feeds "+verb)
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pack name is required"))
			}
			packName := strings.TrimSpace(args[0])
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
			updated, err := st.SetPackEnabled(ctx, packName, enable)
			if err != nil {
				return err
			}
			resp := map[string]any{"pack": packName, "enabled": enable, "updated_feeds": updated}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Updated %d feed(s) in pack %q (enabled=%v).\n", updated, packName, enable)
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func printFeedTable(cmd *cobra.Command, feeds []store.NewsFeed) error {
	rows := make([]map[string]any, 0, len(feeds))
	for _, f := range feeds {
		rows = append(rows, map[string]any{
			"id":      f.ID,
			"pack":    f.Pack,
			"name":    f.Name,
			"enabled": f.Enabled,
			"status":  f.LastStatus,
			"items":   f.ItemCount,
			"url":     f.URL,
		})
	}
	return printAutoTable(cmd.OutOrStdout(), rows)
}
