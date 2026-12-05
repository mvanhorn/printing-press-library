// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type readView struct {
	ID           int64       `json:"id"`
	Title        string      `json:"title"`
	URL          string      `json:"url"`
	Author       string      `json:"author"`
	AuthorName   string      `json:"author_name"`
	Organization string      `json:"organization,omitempty"`
	Tags         []string    `json:"tags"`
	PublishedAt  string      `json:"published_at"`
	ReadingTime  int         `json:"reading_time_minutes"`
	Reactions    int         `json:"reactions"`
	CommentCount int         `json:"comments_count"`
	Description  string      `json:"description"`
	BodyMarkdown string      `json:"body_markdown"`
	Comments     []threadRow `json:"comments,omitempty"`
}

func newNovelReadCmd(flags *rootFlags) *cobra.Command {
	var withComments bool
	var noBody bool

	cmd := &cobra.Command{
		Use:   "read [url-or-path-or-id]",
		Short: "Read a dev.to article as markdown from its URL, username/slug path, or id",
		Long: `Read a full dev.to article: front matter (title, author, tags, reactions,
reading time) plus the author's original markdown body. Accepts a dev.to URL,
a username/slug path, or a numeric article id. Add --with-comments to append
the flattened comment thread.

Use this command to read a full article from a dev.to URL, path or id. Do NOT
use it to list or rank articles; use 'articles get' or 'digest' instead.`,
		Example: strings.Trim(`
  devto-pp-cli read https://dev.to/ben/meme-monday-4f37
  devto-pp-cli read ben/meme-monday-4f37 --with-comments
  devto-pp-cli read 5152084 --agent --select title,author,body_markdown`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "ref=https://dev.to/ben/meme-monday-4f37",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "read")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("an article URL, username/slug path, or id is required"))
			}
			ref, err := parseArticleRef(args[0])
			if err != nil {
				return usageErr(err)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.Get(ctx, ref.apiPath(), nil)
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			var a devArticle
			if err := json.Unmarshal(data, &a); err != nil {
				return fmt.Errorf("parsing article: %w", err)
			}
			tags := a.tagSet()
			if tags == nil {
				tags = []string{}
			}
			view := readView{
				ID: a.ID, Title: a.Title, URL: a.URL, Author: a.User.Username, AuthorName: a.User.Name,
				Organization: a.orgUsername(), Tags: tags, PublishedAt: a.PublishedAt, ReadingTime: a.ReadingTime,
				Reactions: a.Reactions, CommentCount: a.Comments, Description: a.Description, BodyMarkdown: a.BodyMarkdown,
			}
			if noBody {
				view.BodyMarkdown = ""
			}
			if withComments {
				rows, err := fetchThreadRows(ctx, flags, "a_id", fmt.Sprint(a.ID))
				if err != nil {
					return classifyAPIErrorOnly(err)
				}
				view.Comments = rows
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := humanWriter(cmd.OutOrStdout())
			fmt.Fprintf(w, "# %s\n\n", view.Title)
			byline := "by " + view.AuthorName + " (@" + view.Author + ")"
			if view.Organization != "" {
				byline += " for " + view.Organization
			}
			fmt.Fprintf(w, "%s · %s · %d min read · %d reactions · %d comments\n", byline, view.PublishedAt, view.ReadingTime, view.Reactions, view.CommentCount)
			if len(view.Tags) > 0 {
				fmt.Fprintf(w, "tags: #%s\n", strings.Join(view.Tags, " #"))
			}
			fmt.Fprintf(w, "%s\n\n", view.URL)
			if !noBody {
				fmt.Fprintln(w, strings.TrimSpace(view.BodyMarkdown))
			}
			if withComments {
				fmt.Fprintf(w, "\n---\n%d comments\n\n", len(view.Comments))
				renderThreadHuman(w, view.Comments, 0)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&withComments, "with-comments", false, "Append the flattened comment thread (one extra API call)")
	cmd.Flags().BoolVar(&noBody, "no-body", false, "Omit the markdown body (front matter and comments only)")
	return cmd
}
