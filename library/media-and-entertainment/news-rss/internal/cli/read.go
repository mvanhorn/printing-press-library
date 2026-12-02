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

type readResponse struct {
	Found         bool                `json:"found"`
	ArticleID     string              `json:"article_id"`
	Title         string              `json:"title,omitempty"`
	Publisher     string              `json:"publisher,omitempty"`
	Pack          string              `json:"pack,omitempty"`
	PublishedDate string              `json:"published_date,omitempty"`
	URL           string              `json:"url,omitempty"`
	BodySource    string              `json:"body_source,omitempty"`
	Text          string              `json:"text,omitempty"`
	Links         []rss.ExtractedLink `json:"links,omitempty"`
	MarkedRead    bool                `json:"marked_read,omitempty"`
	Note          string              `json:"note,omitempty"`
}

func newNovelReadCmd(flags *rootFlags) *cobra.Command {
	var (
		showLinks  bool
		markRead   bool
		maxChars   int
		dbPathFlag string
	)

	cmd := &cobra.Command{
		Use:   "read [article-id]",
		Short: "Render a stored full-text newsletter or article offline and extract outbound links",
		Example: strings.Trim(`
  news-rss-pp-cli read latest --links --agent
  news-rss-pp-cli read a1b2c3d4 --mark-read
`, "\n"),
		Annotations: map[string]string{
			"pp:data-source": "local",
			"pp:happy-args":  "article_id=latest",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "read")
			}
			targetID := ""
			if len(args) > 0 {
				targetID = strings.TrimSpace(args[0])
			}
			if targetID == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("article ID (or 'latest') is required"))
			}

			dbPath := resolveNewsDBPath(dbPathFlag)
			isLatest := strings.EqualFold(targetID, "latest")
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				if !isLatest {
					nf := notFoundErr(fmt.Errorf("article %q not found (local mirror not initialized; run 'news-rss-pp-cli sync')", targetID))
					writeAPIErrorEnvelope(cmd.OutOrStdout(), flags, nf, ExitCode(nf))
					return nf
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: news-rss-pp-cli sync --db %s\n", dbPath, dbPath)
				resp := readResponse{
					Found:     false,
					ArticleID: targetID,
					Links:     make([]rss.ExtractedLink, 0),
					Note:      "local mirror not initialized yet; run 'news-rss-pp-cli sync' first",
				}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
				}
				fmt.Fprintln(cmd.OutOrStdout(), resp.Note)
				return nil
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			var st *store.Store
			var err error
			if markRead {
				st, err = store.OpenWithContext(ctx, dbPath)
			} else {
				st, err = store.OpenReadOnlyContext(ctx, dbPath)
			}
			if err != nil {
				return err
			}
			defer st.Close()
			hintNewsSyncState(ctx, cmd, st, flags.maxAge)

			art, err := st.GetNewsArticle(ctx, targetID)
			if err != nil {
				return err
			}
			if art == nil {
				if !isLatest {
					nf := notFoundErr(fmt.Errorf("article %q not found in local store", targetID))
					writeAPIErrorEnvelope(cmd.OutOrStdout(), flags, nf, ExitCode(nf))
					return nf
				}
				resp := readResponse{
					Found:     false,
					ArticleID: targetID,
					Links:     make([]rss.ExtractedLink, 0),
					Note:      fmt.Sprintf("no local article matched %q; run 'news-rss-pp-cli inbox' or 'news-rss-pp-cli sync'", targetID),
				}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
				}
				fmt.Fprintln(cmd.OutOrStdout(), resp.Note)
				return nil
			}

			rawBody := art.Content
			bodySource := "content:encoded"
			if strings.TrimSpace(rawBody) == "" {
				rawBody = art.Summary
				bodySource = "summary"
			}
			plain := rss.HTMLToText(rawBody)
			if maxChars > 0 {
				runes := []rune(plain)
				if len(runes) > maxChars {
					plain = strings.TrimSpace(string(runes[:maxChars])) + "..."
				}
			}
			var links []rss.ExtractedLink
			if showLinks {
				links = rss.ExtractHTMLLinks(rawBody)
			}
			if markRead {
				if _, merr := st.SetArticleRead(ctx, art.ID, "", true); merr != nil {
					return merr
				}
			}

			linkURL := art.CanonicalURL
			if linkURL == "" {
				linkURL = art.URL
			}
			resp := readResponse{
				Found:         true,
				ArticleID:     art.ID,
				Title:         art.CleanTitle,
				Publisher:     art.Publisher,
				Pack:          art.Pack,
				PublishedDate: art.PublishedDate,
				URL:           linkURL,
				BodySource:    bodySource,
				Text:          plain,
				Links:         links,
				MarkedRead:    markRead,
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), resp, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s\n%s | %s | %s\n%s\n\n%s\n",
				resp.Title, resp.Publisher, resp.Pack, resp.PublishedDate, resp.URL, resp.Text)
			if showLinks && len(links) > 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "\nOutbound links:")
				for _, l := range links {
					if l.Text != "" {
						fmt.Fprintf(cmd.OutOrStdout(), "- %s: %s\n", l.Text, l.URL)
					} else {
						fmt.Fprintf(cmd.OutOrStdout(), "- %s\n", l.URL)
					}
				}
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&showLinks, "links", false, "Extract and list outbound HTTP/HTTPS links from the article body")
	cmd.Flags().BoolVar(&markRead, "mark-read", false, "Mark the article as read in local SQLite")
	cmd.Flags().IntVar(&maxChars, "max-chars", 0, "Truncate rendered text to at most N characters (0 = full text)")
	cmd.Flags().StringVar(&dbPathFlag, "db", "", "Path to local SQLite store")
	return cmd
}
