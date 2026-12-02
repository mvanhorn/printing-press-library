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

type inboxArticle struct {
	rss.Article
	IsRead bool `json:"is_read"`
}

func newInboxCmd(flags *rootFlags) *cobra.Command {
	var (
		pack        string
		showAll     bool
		countOnly   bool
		markRead    string
		markUnread  string
		markAllRead bool
		limit       int
		dbPathFlag  string
	)

	cmd := &cobra.Command{
		Use:   "inbox",
		Short: "Triage unread synced articles and update read/unread consumption state",
		Long: strings.TrimSpace(`
View unread articles synced from curated packs and OPML feeds, inspect unread counts, or mark items read/unread in local SQLite.
Do NOT use this command for recurring live topic watchlists; use 'watch' instead.
`),
		Example: strings.Trim(`
  news-rss-pp-cli inbox --limit 20
  news-rss-pp-cli inbox --count --json
  news-rss-pp-cli inbox --mark-read a1b2c3d4
`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "inbox")
			}
			writeCount := 0
			if markRead != "" {
				writeCount++
			}
			if markUnread != "" {
				writeCount++
			}
			if markAllRead {
				writeCount++
			}
			if writeCount > 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass at most one of --mark-read, --mark-unread, or --mark-all-read"))
			}

			dbPath := resolveNewsDBPath(dbPathFlag)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: news-rss-pp-cli sync --db %s\n", dbPath, dbPath)
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					switch {
					case markRead != "":
						return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"action": "mark-read", "id": markRead, "updated": 0}, flags)
					case markUnread != "":
						return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"action": "mark-unread", "id": markUnread, "updated": 0}, flags)
					case markAllRead:
						return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"action": "mark-all-read", "pack": pack, "updated": 0}, flags)
					case countOnly:
						return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"total": 0, "unread": 0, "pack": pack}, flags)
					default:
						return printJSONFiltered(cmd.OutOrStdout(), make([]inboxArticle, 0), flags)
					}
				}
				return nil
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			isWrite := writeCount > 0
			var st *store.Store
			var err error
			if isWrite {
				st, err = store.OpenWithContext(ctx, dbPath)
			} else {
				st, err = store.OpenReadOnlyContext(ctx, dbPath)
			}
			if err != nil {
				return err
			}
			defer st.Close()

			if markRead != "" {
				n, err := st.SetArticleRead(ctx, markRead, "", true)
				if err != nil {
					return err
				}
				resp := map[string]any{"action": "mark-read", "id": markRead, "updated": n}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Marked %d article(s) read.\n", n)
				return nil
			}
			if markUnread != "" {
				n, err := st.SetArticleRead(ctx, markUnread, "", false)
				if err != nil {
					return err
				}
				resp := map[string]any{"action": "mark-unread", "id": markUnread, "updated": n}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Marked %d article(s) unread.\n", n)
				return nil
			}
			if markAllRead {
				n, err := st.SetArticleRead(ctx, "", pack, true)
				if err != nil {
					return err
				}
				resp := map[string]any{"action": "mark-all-read", "pack": pack, "updated": n}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Marked %d article(s) read.\n", n)
				return nil
			}

			hintNewsSyncState(ctx, cmd, st, flags.maxAge)
			if countOnly {
				total, unread, err := st.CountNewsArticles(ctx, pack)
				if err != nil {
					return err
				}
				resp := map[string]any{"pack": pack, "total": total, "unread": unread}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Inbox (%s): %d unread / %d total.\n", defaultLabel(pack, "all packs"), unread, total)
				return nil
			}

			items, err := st.ListNewsArticles(ctx, pack, !showAll, 0, limit)
			if err != nil {
				return err
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := make([]inboxArticle, 0, len(items))
				for _, a := range items {
					out = append(out, inboxArticle{Article: storeArticleToRSS(a), IsRead: a.IsRead})
				}
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}
			if len(items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "Inbox is empty. Run 'news-rss-pp-cli sync' or pass --all.")
				return nil
			}
			rows := make([]map[string]any, 0, len(items))
			for _, a := range items {
				rows = append(rows, map[string]any{
					"id":        a.ID,
					"read":      a.IsRead,
					"date":      a.PublishedDate,
					"pack":      a.Pack,
					"publisher": a.Publisher,
					"title":     a.CleanTitle,
				})
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}

	cmd.Flags().StringVar(&pack, "pack", "", "Filter inbox by pack name")
	cmd.Flags().BoolVar(&showAll, "all", false, "Include already-read articles")
	cmd.Flags().BoolVar(&countOnly, "count", false, "Print unread and total article counts only")
	cmd.Flags().StringVar(&markRead, "mark-read", "", "Mark an article ID (or prefix) as read")
	cmd.Flags().StringVar(&markUnread, "mark-unread", "", "Mark an article ID (or prefix) as unread")
	cmd.Flags().BoolVar(&markAllRead, "mark-all-read", false, "Mark all matching articles as read")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum articles to display")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}

func defaultLabel(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
