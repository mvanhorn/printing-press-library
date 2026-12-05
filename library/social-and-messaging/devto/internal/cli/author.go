// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/devto/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/devto/internal/store"

	"github.com/spf13/cobra"
)

type userProfile struct {
	ID              int64  `json:"id"`
	Username        string `json:"username"`
	Name            string `json:"name"`
	Summary         string `json:"summary"`
	Location        string `json:"location"`
	JoinedAt        string `json:"joined_at"`
	GithubUsername  string `json:"github_username"`
	TwitterUsername string `json:"twitter_username"`
	WebsiteURL      string `json:"website_url"`
}

type authorView struct {
	Profile         *userProfile `json:"profile"`
	Source          string       `json:"source"`
	Articles        int          `json:"articles"`
	FirstPublished  string       `json:"first_published,omitempty"`
	LastPublished   string       `json:"last_published,omitempty"`
	PostsPerMonth   float64      `json:"posts_per_month"`
	TotalReactions  int          `json:"total_reactions"`
	AvgReactions    float64      `json:"avg_reactions"`
	MedianReactions float64      `json:"median_reactions"`
	AvgComments     float64      `json:"avg_comments"`
	AvgReadingTime  float64      `json:"avg_reading_time_minutes"`
	TopTags         []tagCount   `json:"top_tags"`
	BestPosts       []articleRow `json:"best_posts"`
	ScannedArticles int          `json:"scanned_articles"`
	Note            string       `json:"note,omitempty"`
}

// summarizeAuthor computes cadence and engagement over the author's articles.
func summarizeAuthor(v *authorView, articles []devArticle, now time.Time) {
	reactions := make([]int, 0, len(articles))
	tags := map[string]int{}
	rows := make([]articleRow, 0, len(articles))
	totalComments, totalReading := 0, 0
	var first, last time.Time
	for _, a := range articles {
		v.Articles++
		v.TotalReactions += a.Reactions
		totalComments += a.Comments
		totalReading += a.ReadingTime
		reactions = append(reactions, a.Reactions)
		for _, t := range a.tagSet() {
			tags[t]++
		}
		if t, ok := a.published(); ok {
			if first.IsZero() || t.Before(first) {
				first = t
			}
			if last.IsZero() || t.After(last) {
				last = t
			}
		}
		rows = append(rows, newArticleRow(a, now, nil))
	}
	v.AvgReactions = avg(v.TotalReactions, v.Articles)
	v.MedianReactions = median(reactions)
	v.AvgComments = avg(totalComments, v.Articles)
	v.AvgReadingTime = avg(totalReading, v.Articles)
	v.TopTags = topTagCounts(tags, 10)
	if !first.IsZero() {
		v.FirstPublished = first.Format(time.RFC3339)
		v.LastPublished = last.Format(time.RFC3339)
		months := last.Sub(first).Hours() / (24 * 30.44)
		if months < 1 {
			months = 1
		}
		v.PostsPerMonth = round2(float64(v.Articles) / months)
	}
	rankArticleRows(rows, "reactions")
	if len(rows) > 5 {
		rows = rows[:5]
	}
	v.BestPosts = rows
}

func localAuthorArticles(cmd *cobra.Command, flags *rootFlags, dbPath, username string) ([]devArticle, error) {
	if dbPath == "" {
		dbPath = defaultDBPath("devto-pp-cli")
	}
	if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
		fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: devto-pp-cli sync --resources articles --resource-param articles:username=%s --db %s\n", dbPath, username, dbPath)
		return []devArticle{}, nil
	}
	db, err := store.OpenReadOnlyContext(cmd.Context(), dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	defer db.Close()
	syncHints(cmd.Context(), cmd, flags, db)
	all, err := loadLocalArticles(cmd.Context(), db)
	if err != nil {
		return nil, err
	}
	out := make([]devArticle, 0)
	for _, a := range all {
		if strings.EqualFold(a.User.Username, username) {
			out = append(out, a)
		}
	}
	return out, nil
}

func newNovelAuthorCmd(flags *rootFlags) *cobra.Command {
	var maxPages int
	var dbPath string

	cmd := &cobra.Command{
		Use:   "author [username]",
		Short: "A user's posting cadence, median reactions, top tags and best posts",
		Long: `Report one dev.to user's publishing stats: profile, post count, first and
last publish dates, posts per month, total, average and median reactions,
average comments and reading time, most-used tags, and five best posts.

With --data-source auto (default) the profile and articles come from the live
API, falling back to synced articles if the API is unreachable. With
--data-source local only synced articles are used (no profile).

Use this command for one user's publishing stats. Do NOT use it for an
organization; use 'org-pulse' instead. Do NOT use it for tag-wide author
rankings; use 'tag-pulse <tag>' instead.`,
		Example: strings.Trim(`
  devto-pp-cli author ben
  devto-pp-cli author ben --max-pages 1 --agent --select articles,median_reactions,top_tags`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "username=ben",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "author")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a username is required, e.g. ben"))
			}
			if maxPages <= 0 {
				return usageErr(fmt.Errorf("--max-pages must be positive"))
			}
			if cliutil.IsDogfoodEnv() && maxPages > 1 {
				maxPages = 1
			}
			username := strings.TrimPrefix(strings.TrimSpace(args[0]), "@")
			now := time.Now().UTC()
			v := authorView{TopTags: []tagCount{}, BestPosts: []articleRow{}}
			var articles []devArticle
			useLocal := flags.dataSource == "local"
			if !useLocal {
				ctx, cancel := boundCtx(cmd.Context(), flags)
				defer cancel()
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				data, err := c.Get(ctx, "/api/users/by_username", map[string]string{"url": username})
				if err != nil {
					cerr := classifyAPIErrorOnly(err)
					if flags.dataSource == "live" || isNotFoundCLIError(cerr) {
						return cerr
					}
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: live lookup failed (%v); using synced articles\n", err)
					useLocal = true
				} else {
					var prof userProfile
					if err := json.Unmarshal(data, &prof); err != nil {
						return fmt.Errorf("parsing user: %w", err)
					}
					v.Profile = &prof
					var scanned int
					var capHit bool
					articles, scanned, capHit, err = fetchArticlePages(ctx, flags, "/api/articles", map[string]string{"username": username}, maxPages, time.Time{})
					if err != nil {
						cerr := classifyAPIErrorOnly(err)
						if flags.dataSource == "live" || isNotFoundCLIError(cerr) {
							return cerr
						}
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: live article scan failed (%v); using synced articles\n", err)
						useLocal = true
					}
					// /api/articles?username= also returns an org's posts when the
					// name is an org; keep only posts this user wrote.
					own := make([]devArticle, 0, len(articles))
					for _, a := range articles {
						if strings.EqualFold(a.User.Username, username) {
							own = append(own, a)
						}
					}
					articles = own
					v.Source = "live"
					v.ScannedArticles = scanned
					if capHit {
						v.Note = fmt.Sprintf("scanned the newest %d articles (%d pages); older posts may exist; raise --max-pages to check", scanned, maxPages)
					}
				}
			}
			if useLocal {
				var err error
				articles, err = localAuthorArticles(cmd, flags, dbPath, username)
				if err != nil {
					return err
				}
				v.Source = "local"
				v.ScannedArticles = len(articles)
				if len(articles) == 0 {
					v.Note = "no synced articles by this user; run: devto-pp-cli sync --resources articles --resource-param articles:username=" + username
				}
			}
			summarizeAuthor(&v, articles, now)
			w := cmd.OutOrStdout()
			if !wantsHumanTable(w, flags) {
				return printJSONFiltered(w, v, flags)
			}
			w = humanWriter(w)
			if v.Profile != nil {
				fmt.Fprintf(w, "%s (@%s)", v.Profile.Name, v.Profile.Username)
				if v.Profile.JoinedAt != "" {
					fmt.Fprintf(w, " · joined %s", v.Profile.JoinedAt)
				}
				fmt.Fprintln(w)
				if v.Profile.Summary != "" {
					fmt.Fprintln(w, v.Profile.Summary)
				}
			} else {
				fmt.Fprintf(w, "@%s (from synced articles)\n", username)
			}
			fmt.Fprintf(w, "%d articles · %.2f/month · %d reactions (avg %.1f, median %.1f) · avg %.1f comments · avg %.1f min\n",
				v.Articles, v.PostsPerMonth, v.TotalReactions, v.AvgReactions, v.MedianReactions, v.AvgComments, v.AvgReadingTime)
			if v.LastPublished != "" {
				fmt.Fprintf(w, "first %s · last %s\n", v.FirstPublished, v.LastPublished)
			}
			if v.Note != "" {
				fmt.Fprintln(w, "note: "+v.Note)
			}
			if len(v.TopTags) > 0 {
				parts := make([]string, 0, len(v.TopTags))
				for _, t := range v.TopTags {
					parts = append(parts, fmt.Sprintf("#%s(%d)", t.Tag, t.Count))
				}
				fmt.Fprintln(w, "tags: "+strings.Join(parts, " "))
			}
			if len(v.BestPosts) > 0 {
				fmt.Fprintln(w, "\nBest posts:")
				for _, p := range v.BestPosts {
					fmt.Fprintf(w, "  %d reactions · %s\n    %s\n", p.Reactions, p.Title, p.URL)
				}
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&maxPages, "max-pages", 2, "Maximum article pages (100 per page) to fetch live")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path for --data-source local or fallback (default: the CLI's local store)")
	return cmd
}
