// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/devto/internal/cliutil"

	"github.com/spf13/cobra"
)

type orgProfile struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Summary  string `json:"summary"`
	URL      string `json:"url"`
	Location string `json:"location,omitempty"`
}

type orgPulseView struct {
	Org             orgProfile    `json:"organization"`
	WindowDays      int           `json:"window_days"`
	Posts           int           `json:"posts"`
	TotalReactions  int           `json:"total_reactions"`
	TotalComments   int           `json:"total_comments"`
	AvgReactions    float64       `json:"avg_reactions"`
	MedianReactions float64       `json:"median_reactions"`
	TopPosts        []articleRow  `json:"top_posts"`
	Authors         []authorCount `json:"authors"`
	TopTags         []tagCount    `json:"top_tags"`
	ScannedArticles int           `json:"scanned_articles"`
	MaxPages        int           `json:"max_pages"`
	Note            string        `json:"note,omitempty"`
}

// summarizeOrgArticles aggregates org articles already limited to the window.
func summarizeOrgArticles(v *orgPulseView, articles []devArticle, now time.Time) {
	reactions := make([]int, 0, len(articles))
	authors := map[string]*authorCount{}
	tags := map[string]int{}
	rows := make([]articleRow, 0, len(articles))
	for _, a := range articles {
		v.Posts++
		v.TotalReactions += a.Reactions
		v.TotalComments += a.Comments
		reactions = append(reactions, a.Reactions)
		u := a.User.Username
		if authors[u] == nil {
			authors[u] = &authorCount{Username: u}
		}
		authors[u].Articles++
		authors[u].Reactions += a.Reactions
		for _, t := range a.tagSet() {
			tags[t]++
		}
		rows = append(rows, newArticleRow(a, now, nil))
	}
	v.AvgReactions = avg(v.TotalReactions, v.Posts)
	v.MedianReactions = median(reactions)
	rankArticleRows(rows, "reactions")
	if len(rows) > 5 {
		rows = rows[:5]
	}
	v.TopPosts = rows
	v.Authors = make([]authorCount, 0, len(authors))
	for _, a := range authors {
		v.Authors = append(v.Authors, *a)
	}
	sort.Slice(v.Authors, func(i, j int) bool {
		a, b := v.Authors[i], v.Authors[j]
		if a.Articles != b.Articles {
			return a.Articles > b.Articles
		}
		if a.Reactions != b.Reactions {
			return a.Reactions > b.Reactions
		}
		return a.Username < b.Username
	})
	v.TopTags = topTagCounts(tags, 10)
}

func newNovelOrgPulseCmd(flags *rootFlags) *cobra.Command {
	var days int
	var maxPages int

	cmd := &cobra.Command{
		Use:   "org-pulse [org-username]",
		Short: "An organization's posts, reactions, top posts, active authors and top tags over a window",
		Long: `Fetch a dev.to organization's profile and its recent articles (newest first,
100 per page, up to --max-pages) and report posts, total and median reactions,
comments, the top five posts, posts per author, and the most-used tags for the
last --days. scanned_articles and note tell you when the page cap cut the scan
short.

Use this command for an organization's aggregate publishing performance. Do
NOT use it for one person; use 'author' instead.`,
		Example: strings.Trim(`
  devto-pp-cli org-pulse devteam --days 30
  devto-pp-cli org-pulse devteam --days 90 --max-pages 5 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "org=devteam",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "org-pulse")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("an organization username is required, e.g. devteam"))
			}
			if days <= 0 {
				return usageErr(fmt.Errorf("--days must be positive"))
			}
			if maxPages <= 0 {
				return usageErr(fmt.Errorf("--max-pages must be positive"))
			}
			if cliutil.IsDogfoodEnv() && maxPages > 1 {
				maxPages = 1
			}
			org := strings.TrimPrefix(strings.TrimSpace(args[0]), "@")
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.Get(ctx, "/api/organizations/"+url.PathEscape(org), nil)
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			var prof orgProfile
			if err := json.Unmarshal(data, &prof); err != nil {
				return fmt.Errorf("parsing organization: %w", err)
			}
			now := time.Now().UTC()
			cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
			articles, scanned, capHit, err := fetchArticlePages(ctx, flags, "/api/organizations/"+url.PathEscape(org)+"/articles", nil, maxPages, cutoff)
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			v := orgPulseView{Org: prof, WindowDays: days, ScannedArticles: scanned, MaxPages: maxPages}
			summarizeOrgArticles(&v, articles, now)
			if capHit {
				v.Note = fmt.Sprintf("stopped after %d pages (%d articles) without reaching the start of the %d-day window; older posts may be missing, raise --max-pages", maxPages, scanned, days)
			} else if v.Posts == 0 {
				v.Note = fmt.Sprintf("no posts in the last %d days", days)
			}
			w := cmd.OutOrStdout()
			if !wantsHumanTable(w, flags) {
				return printJSONFiltered(w, v, flags)
			}
			w = humanWriter(w)
			fmt.Fprintf(w, "%s (@%s), last %d days\n", prof.Name, prof.Username, days)
			fmt.Fprintf(w, "%d posts · %d reactions (avg %.1f, median %.1f) · %d comments\n", v.Posts, v.TotalReactions, v.AvgReactions, v.MedianReactions, v.TotalComments)
			if v.Note != "" {
				fmt.Fprintln(w, "note: "+v.Note)
			}
			if len(v.TopPosts) > 0 {
				fmt.Fprintln(w, "\nTop posts:")
				for _, p := range v.TopPosts {
					fmt.Fprintf(w, "  %d reactions · %s (@%s)\n    %s\n", p.Reactions, p.Title, p.Author, p.URL)
				}
			}
			if len(v.Authors) > 0 {
				fmt.Fprintln(w, "\nAuthors:")
				for _, a := range v.Authors {
					fmt.Fprintf(w, "  @%-20s %d posts · %d reactions\n", a.Username, a.Articles, a.Reactions)
				}
			}
			if len(v.TopTags) > 0 {
				fmt.Fprintln(w, "\nTop tags:")
				for _, t := range v.TopTags {
					fmt.Fprintf(w, "  #%-20s %d\n", t.Tag, t.Count)
				}
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&days, "days", 30, "Window in days")
	cmd.Flags().IntVar(&maxPages, "max-pages", 3, "Maximum article pages (100 per page) to scan")
	return cmd
}
