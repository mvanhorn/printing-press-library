// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const freshSchema = `
CREATE TABLE IF NOT EXISTS bsky_fresh_seen (
	query_key TEXT NOT NULL,
	uri TEXT NOT NULL,
	seen_at TEXT NOT NULL,
	PRIMARY KEY (query_key, uri)
);`

type freshPost struct {
	URI         string `json:"uri"`
	Handle      string `json:"handle"`
	DisplayName string `json:"display_name,omitempty"`
	CreatedAt   string `json:"created_at"`
	Text        string `json:"text"`
	LikeCount   int    `json:"like_count"`
	RepostCount int    `json:"repost_count"`
	ReplyCount  int    `json:"reply_count"`
	Permalink   string `json:"permalink"`
}

type freshView struct {
	Query     string      `json:"query"`
	QueryKey  string      `json:"query_key"`
	FirstRun  bool        `json:"first_run"`
	Returned  int         `json:"returned"`
	Scanned   int         `json:"scanned_posts"`
	New       []freshPost `json:"new"`
	Recorded  bool        `json:"recorded"`
	Note      string      `json:"note,omitempty"`
	CheckedAt string      `json:"checked_at"`
}

// freshQueryKey identifies a saved search by every parameter that changes
// its result set, so different filters keep separate seen-sets.
func freshQueryKey(q, sort, author, lang, since string) string {
	return strings.Join([]string{"q=" + strings.TrimSpace(q), "sort=" + sort, "author=" + author, "lang=" + lang, "since=" + since}, "|")
}

func loadSeen(ctx context.Context, db sqlQuerier, key string, uris []string) (map[string]bool, int, error) {
	seen := map[string]bool{}
	var total int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM bsky_fresh_seen WHERE query_key = ?`, key).Scan(&total); err != nil {
		return nil, 0, err
	}
	for _, u := range uris {
		var one int
		err := db.QueryRowContext(ctx, `SELECT 1 FROM bsky_fresh_seen WHERE query_key = ? AND uri = ?`, key, u).Scan(&one)
		if err == nil {
			seen[u] = true
		} else if err != sql.ErrNoRows {
			return nil, 0, err
		}
	}
	return seen, total, nil
}

func recordSeen(ctx context.Context, tx sqlQuerier, key string, uris []string, at string) error {
	for _, u := range uris {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO bsky_fresh_seen (query_key, uri, seen_at) VALUES (?, ?, ?)`, key, u, at); err != nil {
			return err
		}
	}
	return nil
}

func newNovelFreshCmd(flags *rootFlags) *cobra.Command {
	var sort, author, lang, since string
	var limit int
	var peek bool

	cmd := &cobra.Command{
		Use:   "fresh [query]",
		Short: "Re-run a post search and get only posts that earlier runs of the same query did not return.",
		Long: "Use this command to re-run a saved search and get only new posts. " +
			"Do NOT use it for a one-off search; use 'post search' instead. " +
			"Do NOT use it for offline search over synced posts; use 'search' instead.\n\n" +
			"Runs a Bluesky post search (first page, up to 100 posts; unauthenticated search has no further pages), " +
			"drops posts already returned by earlier runs of the same query and filters, and records the new ones " +
			"in the local store. The first run returns everything and records a baseline. Use --peek to look without recording.",
		Example: strings.Trim(`
  bluesky-pp-cli fresh atproto --agent
  bluesky-pp-cli fresh "bluesky api" --author bsky.app --lang en --limit 50`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":      "false",
			"pp:live-happy-path": "true",
			"pp:data-source":     "live",
			"pp:happy-args":      "query=atproto;--limit=10",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 || strings.TrimSpace(strings.Join(args, " ")) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a search query is required"))
			}
			q := strings.TrimSpace(strings.Join(args, " "))
			if sort != "latest" && sort != "top" {
				return usageErr(fmt.Errorf("--sort must be latest or top, got %q", sort))
			}
			if limit < 1 || limit > 100 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 100"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "fresh")
			}
			if localDataDisabled() {
				return errLocalDataDisabled("fresh")
			}
			params := map[string]string{"q": q, "sort": sort, "limit": itoa(limit)}
			if author != "" {
				a, err := normalizeActor(author)
				if err != nil {
					return usageErr(fmt.Errorf("--author: %w", err))
				}
				params["author"] = a
				author = a
			}
			if lang != "" {
				params["lang"] = lang
			}
			if since != "" {
				params["since"] = since
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			raw, err := c.GetNoCache(ctx, "https://api.bsky.app/xrpc/app.bsky.feed.searchPosts", params)
			if err != nil {
				return fmt.Errorf("searching posts: %w", err)
			}
			var env struct {
				Posts []bskyPost `json:"posts"`
			}
			if err := json.Unmarshal(raw, &env); err != nil {
				return fmt.Errorf("decoding search results: %w", err)
			}

			key := freshQueryKey(q, sort, author, lang, since)
			uris := make([]string, 0, len(env.Posts))
			for _, p := range env.Posts {
				uris = append(uris, p.URI)
			}
			db, err := openWritableStore(ctx)
			if err != nil {
				return err
			}
			defer db.Close()
			if _, err := db.DB().ExecContext(ctx, freshSchema); err != nil {
				return fmt.Errorf("preparing seen table: %w", err)
			}
			// Read and record in one immediate transaction so two runs of the
			// same query cannot both report the same posts as new.
			tx, err := db.DB().BeginTx(ctx, nil)
			if err != nil {
				return fmt.Errorf("opening seen transaction: %w", err)
			}
			defer tx.Rollback() //nolint:errcheck // no-op after commit
			seen, total, err := loadSeen(ctx, tx, key, uris)
			if err != nil {
				return fmt.Errorf("reading seen posts: %w", err)
			}
			now := time.Now().UTC().Format(time.RFC3339)
			view := freshView{Query: q, QueryKey: key, FirstRun: total == 0, Scanned: len(env.Posts), New: make([]freshPost, 0), CheckedAt: now}
			newURIs := make([]string, 0)
			for _, p := range env.Posts {
				if seen[p.URI] {
					continue
				}
				newURIs = append(newURIs, p.URI)
				view.New = append(view.New, freshPost{
					URI: p.URI, Handle: p.Author.Handle, DisplayName: p.Author.DisplayName,
					CreatedAt: p.Record.CreatedAt, Text: p.Record.Text,
					LikeCount: p.LikeCount, RepostCount: p.RepostCount, ReplyCount: p.ReplyCount,
					Permalink: postPermalink(p.URI, p.Author.Handle),
				})
			}
			view.Returned = len(view.New)
			if !peek {
				if err := recordSeen(ctx, tx, key, newURIs, now); err != nil {
					return fmt.Errorf("recording seen posts: %w", err)
				}
				view.Recorded = true
			}
			if err := tx.Commit(); err != nil {
				return fmt.Errorf("committing seen posts: %w", err)
			}
			if view.FirstRun && peek {
				view.Note = "first run for this query: all results are new; --peek left them unrecorded"
			} else if view.FirstRun {
				view.Note = "first run for this query: all results are new and now recorded as seen"
			} else if view.Returned == 0 {
				view.Note = "no new posts since the last run"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			if view.Returned == 0 {
				fmt.Fprintln(w, "No new posts since the last run.")
				return nil
			}
			for _, p := range view.New {
				fmt.Fprintf(w, "@%s  %s\n  %s\n  %s\n\n", terminalText(w, p.Handle), terminalText(w, p.CreatedAt), terminalLines(w, p.Text, "\n  "), terminalText(w, p.Permalink))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&sort, "sort", "latest", "Result order: latest or top")
	cmd.Flags().StringVar(&author, "author", "", "Only posts by this account (handle or DID)")
	cmd.Flags().StringVar(&lang, "lang", "", "Only posts in this language (e.g. en)")
	cmd.Flags().StringVar(&since, "since", "", "Only posts at or after this date (YYYY-MM-DD or RFC3339)")
	cmd.Flags().IntVar(&limit, "limit", 25, "Posts to request from search (1-100)")
	cmd.Flags().BoolVar(&peek, "peek", false, "Show new posts without recording them as seen")
	return cmd
}
