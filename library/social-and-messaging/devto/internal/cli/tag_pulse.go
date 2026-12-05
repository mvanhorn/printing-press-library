// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// dev.to tag names are lowercase letters and digits only.
var validTagRe = regexp.MustCompile(`^[a-z0-9]{1,30}$`)

type tagStat struct {
	Tag            string  `json:"tag"`
	Articles       int     `json:"articles"`
	TotalReactions int     `json:"total_reactions"`
	AvgReactions   float64 `json:"avg_reactions"`
	AvgComments    float64 `json:"avg_comments"`
	AvgReadingTime float64 `json:"avg_reading_time_minutes"`
	totalComments  int
	totalReading   int
}

type authorCount struct {
	Username  string `json:"username"`
	Articles  int    `json:"articles"`
	Reactions int    `json:"reactions"`
}

type tagFocusView struct {
	tagStat
	CoTags     []tagCount    `json:"co_tags"`
	TopAuthors []authorCount `json:"top_authors"`
	TopPosts   []articleRow  `json:"top_posts"`
	Note       string        `json:"note,omitempty"`
}

func windowArticles(articles []devArticle, days int, now time.Time) []devArticle {
	if days <= 0 {
		return articles
	}
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
	out := make([]devArticle, 0, len(articles))
	for _, a := range articles {
		if t, ok := a.published(); ok && !t.Before(cutoff) {
			out = append(out, a)
		}
	}
	return out
}

func finishTagStat(s *tagStat) {
	s.AvgReactions = avg(s.TotalReactions, s.Articles)
	s.AvgComments = avg(s.totalComments, s.Articles)
	s.AvgReadingTime = avg(s.totalReading, s.Articles)
}

// buildTagStats explodes each article's tag list and aggregates per tag.
func buildTagStats(articles []devArticle, minArticles int, sortBy string) []tagStat {
	byTag := map[string]*tagStat{}
	for _, a := range articles {
		for _, t := range a.tagSet() {
			s := byTag[t]
			if s == nil {
				s = &tagStat{Tag: t}
				byTag[t] = s
			}
			s.Articles++
			s.TotalReactions += a.Reactions
			s.totalComments += a.Comments
			s.totalReading += a.ReadingTime
		}
	}
	out := make([]tagStat, 0, len(byTag))
	for _, s := range byTag {
		if s.Articles < minArticles {
			continue
		}
		finishTagStat(s)
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch sortBy {
		case "articles":
			if a.Articles != b.Articles {
				return a.Articles > b.Articles
			}
		case "avg":
			if a.AvgReactions != b.AvgReactions {
				return a.AvgReactions > b.AvgReactions
			}
		default:
			if a.TotalReactions != b.TotalReactions {
				return a.TotalReactions > b.TotalReactions
			}
		}
		return a.Tag < b.Tag
	})
	return out
}

func buildTagFocus(articles []devArticle, tag string, now time.Time) tagFocusView {
	v := tagFocusView{tagStat: tagStat{Tag: tag}, CoTags: []tagCount{}, TopAuthors: []authorCount{}, TopPosts: []articleRow{}}
	co := map[string]int{}
	authors := map[string]*authorCount{}
	matched := make([]devArticle, 0)
	for _, a := range articles {
		tags := a.tagSet()
		if _, ok := matchTags(tags, []string{tag}); !ok {
			continue
		}
		matched = append(matched, a)
		v.Articles++
		v.TotalReactions += a.Reactions
		v.totalComments += a.Comments
		v.totalReading += a.ReadingTime
		for _, t := range tags {
			if t != tag {
				co[t]++
			}
		}
		u := a.User.Username
		if authors[u] == nil {
			authors[u] = &authorCount{Username: u}
		}
		authors[u].Articles++
		authors[u].Reactions += a.Reactions
	}
	finishTagStat(&v.tagStat)
	v.CoTags = topTagCounts(co, 10)
	for _, ac := range authors {
		v.TopAuthors = append(v.TopAuthors, *ac)
	}
	sort.Slice(v.TopAuthors, func(i, j int) bool {
		a, b := v.TopAuthors[i], v.TopAuthors[j]
		if a.Reactions != b.Reactions {
			return a.Reactions > b.Reactions
		}
		if a.Articles != b.Articles {
			return a.Articles > b.Articles
		}
		return a.Username < b.Username
	})
	if len(v.TopAuthors) > 10 {
		v.TopAuthors = v.TopAuthors[:10]
	}
	rows := make([]articleRow, 0, len(matched))
	for _, a := range matched {
		rows = append(rows, newArticleRow(a, now, nil))
	}
	rankArticleRows(rows, "reactions")
	if len(rows) > 5 {
		rows = rows[:5]
	}
	v.TopPosts = rows
	if v.Articles == 0 {
		v.Note = fmt.Sprintf("no synced articles carry #%s; sync it with: devto-pp-cli sync --resources articles --resource-param articles:tag=%s", tag, tag)
	}
	return v
}

func newNovelTagPulseCmd(flags *rootFlags) *cobra.Command {
	var days int
	var limit int
	var minArticles int
	var sortBy string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "tag-pulse [tag]",
		Short: "Engagement per tag over synced articles, or one tag's related tags and top authors",
		Long: `Without a tag: per-tag article count, total and average reactions, average
comments and average reading time across every synced article (each article
counts once for every tag it carries). With a tag: that tag's stats plus the
tags that appear alongside it, its top authors, and its top posts.

Use this command for engagement stats per tag or for one tag's related tags
and top authors. Do NOT use it to list articles; use 'digest' instead. Do NOT
use it for a single person; use 'author' instead.`,
		Example: strings.Trim(`
  devto-pp-cli tag-pulse --limit 10
  devto-pp-cli tag-pulse go --agent
  devto-pp-cli tag-pulse --sort avg --min-articles 3`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
			// A malformed tag (anything but lowercase letters and digits) is a
			// usage error and exits 2 by design.
			"pp:typed-exit-codes": "0,2",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tag-pulse")
			}
			switch sortBy {
			case "reactions", "articles", "avg":
			default:
				return usageErr(fmt.Errorf("--sort must be reactions, articles, or avg (got %q)", sortBy))
			}
			if days < 0 {
				return usageErr(fmt.Errorf("--days must be 0 (all synced) or positive"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			var empty any = make([]tagStat, 0)
			focus := ""
			if len(args) > 0 {
				focus = normalizeTag(args[0])
				if !validTagRe.MatchString(focus) {
					return usageErr(fmt.Errorf("%q is not a dev.to tag; tags are lowercase letters and digits, e.g. go or javascript", args[0]))
				}
				empty = buildTagFocus(nil, focus, time.Now().UTC())
			}
			db, done, err := openArticleStore(ctx, cmd, flags, dbPath, empty)
			if done || err != nil {
				return err
			}
			defer db.Close()
			articles, err := loadLocalArticles(ctx, db)
			if err != nil {
				return err
			}
			now := time.Now().UTC()
			articles = windowArticles(articles, days, now)
			w := cmd.OutOrStdout()
			if focus != "" {
				v := buildTagFocus(articles, focus, now)
				if v.Articles == 0 && days > 0 {
					v.Note = fmt.Sprintf("no synced articles carry #%s in the last %d days; try --days 0 or sync it with: devto-pp-cli sync --resources articles --resource-param articles:tag=%s", focus, days, focus)
				}
				if !wantsHumanTable(w, flags) {
					return printJSONFiltered(w, v, flags)
				}
				w = humanWriter(w)
				fmt.Fprintf(w, "#%s: %d articles · %d reactions (avg %.1f) · avg %.1f comments · avg %.1f min\n",
					v.Tag, v.Articles, v.TotalReactions, v.AvgReactions, v.AvgComments, v.AvgReadingTime)
				if v.Note != "" {
					fmt.Fprintln(w, v.Note)
					return nil
				}
				fmt.Fprintln(w, "\nAlso tagged:")
				for _, c := range v.CoTags {
					fmt.Fprintf(w, "  #%-20s %d\n", c.Tag, c.Count)
				}
				fmt.Fprintln(w, "\nTop authors:")
				for _, a := range v.TopAuthors {
					fmt.Fprintf(w, "  @%-20s %d posts · %d reactions\n", a.Username, a.Articles, a.Reactions)
				}
				fmt.Fprintln(w, "\nTop posts:")
				for _, p := range v.TopPosts {
					fmt.Fprintf(w, "  %d reactions · %s\n    %s\n", p.Reactions, p.Title, p.URL)
				}
				return nil
			}
			stats := buildTagStats(articles, minArticles, sortBy)
			if limit > 0 && len(stats) > limit {
				stats = stats[:limit]
			}
			if !wantsHumanTable(w, flags) {
				return printJSONFiltered(w, stats, flags)
			}
			w = humanWriter(w)
			if len(stats) == 0 {
				fmt.Fprintln(w, "No synced articles. Run: devto-pp-cli sync --resources articles")
				return nil
			}
			fmt.Fprintf(w, "%-22s %8s %10s %9s %9s %8s\n", "TAG", "ARTICLES", "REACTIONS", "AVG_REACT", "AVG_COMM", "AVG_MIN")
			for _, s := range stats {
				fmt.Fprintf(w, "%-22s %8d %10d %9.1f %9.1f %8.1f\n", "#"+s.Tag, s.Articles, s.TotalReactions, s.AvgReactions, s.AvgComments, s.AvgReadingTime)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&days, "days", 0, "Only count posts published in the last N days (0 = all synced)")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum tags to list (0 = all)")
	cmd.Flags().IntVar(&minArticles, "min-articles", 1, "Hide tags with fewer synced articles")
	cmd.Flags().StringVar(&sortBy, "sort", "reactions", "Sort tags by reactions (total), articles, or avg (reactions per article)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path (default: the CLI's local store)")
	return cmd
}
