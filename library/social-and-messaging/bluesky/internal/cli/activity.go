// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/internal/cliutil"

	"github.com/spf13/cobra"
)

type feedItem struct {
	Post   bskyPost `json:"post"`
	Reason *struct {
		Type      string `json:"$type"`
		IndexedAt string `json:"indexedAt"`
	} `json:"reason,omitempty"`
}

type countEntry struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type topPost struct {
	URI        string `json:"uri"`
	CreatedAt  string `json:"created_at"`
	Text       string `json:"text"`
	Engagement int    `json:"engagement"`
	Likes      int    `json:"likes"`
	Reposts    int    `json:"reposts"`
	Quotes     int    `json:"quotes"`
	Replies    int    `json:"replies"`
	Permalink  string `json:"permalink"`
}

type activityView struct {
	Actor         string       `json:"actor"`
	Window        string       `json:"window"`
	From          string       `json:"from"`
	To            string       `json:"to"`
	ScannedItems  int          `json:"scanned_items"`
	ScannedPages  int          `json:"scanned_pages"`
	WindowCovered bool         `json:"window_covered"`
	Originals     int          `json:"originals"`
	Replies       int          `json:"replies"`
	Quotes        int          `json:"quotes"`
	Reposts       int          `json:"reposts"`
	PostsPerDay   float64      `json:"posts_per_day"`
	TopPosts      []topPost    `json:"top_posts"`
	Hashtags      []countEntry `json:"hashtags"`
	LinkDomains   []countEntry `json:"link_domains"`
	Languages     []countEntry `json:"languages"`
	Note          string       `json:"note,omitempty"`
}

func isQuoteEmbed(p bskyPost) bool {
	if p.Embed == nil {
		return false
	}
	return p.Embed.Type == "app.bsky.embed.record#view" || p.Embed.Type == "app.bsky.embed.recordWithMedia#view"
}

func topCounts(m map[string]int, n int) []countEntry {
	out := make([]countEntry, 0, len(m))
	for k, v := range m {
		out = append(out, countEntry{Key: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// summarizeActivity computes the rollup for feed items already filtered to
// the window. authorDID separates the actor's own posts from reposts.
func summarizeActivity(items []feedItem, authorDID string, window time.Duration, top int) activityView {
	v := activityView{TopPosts: make([]topPost, 0)}
	tags, domains, langs := map[string]int{}, map[string]int{}, map[string]int{}
	own := make([]bskyPost, 0)
	for _, it := range items {
		if it.Reason != nil && strings.HasSuffix(it.Reason.Type, "#reasonRepost") {
			v.Reposts++
			continue
		}
		p := it.Post
		if authorDID != "" && p.Author.DID != authorDID {
			continue
		}
		switch {
		case len(p.Record.Reply) > 0 && string(p.Record.Reply) != "null":
			v.Replies++
		case isQuoteEmbed(p):
			v.Quotes++
		default:
			v.Originals++
		}
		own = append(own, p)
		for _, l := range p.Record.Langs {
			langs[strings.ToLower(l)]++
		}
		postDomains := map[string]bool{}
		addLink := func(raw string) {
			if u, err := url.Parse(raw); err == nil && u.Host != "" {
				postDomains[strings.TrimPrefix(strings.ToLower(u.Host), "www.")] = true
			}
		}
		for _, f := range p.Record.Facets {
			for _, feat := range f.Features {
				switch {
				case strings.HasSuffix(feat.Type, "#tag") && feat.Tag != "":
					tags["#"+strings.ToLower(feat.Tag)]++
				case strings.HasSuffix(feat.Type, "#link") && feat.URI != "":
					addLink(feat.URI)
				}
			}
		}
		// Link cards (app.bsky.embed.external, alone or with a quote)
		// often carry the post's only link.
		if p.Embed != nil {
			if p.Embed.External != nil && p.Embed.External.URI != "" {
				addLink(p.Embed.External.URI)
			}
			if p.Embed.Media != nil && p.Embed.Media.External != nil && p.Embed.Media.External.URI != "" {
				addLink(p.Embed.Media.External.URI)
			}
		}
		// Count each domain once per post so a link facet and its card
		// do not double count.
		for d := range postDomains {
			domains[d]++
		}
	}
	sort.SliceStable(own, func(i, j int) bool {
		ei := own[i].LikeCount + own[i].RepostCount + own[i].QuoteCount
		ej := own[j].LikeCount + own[j].RepostCount + own[j].QuoteCount
		return ei > ej
	})
	for i, p := range own {
		if i >= top {
			break
		}
		v.TopPosts = append(v.TopPosts, topPost{
			URI: p.URI, CreatedAt: p.Record.CreatedAt, Text: p.Record.Text,
			Engagement: p.LikeCount + p.RepostCount + p.QuoteCount,
			Likes:      p.LikeCount, Reposts: p.RepostCount, Quotes: p.QuoteCount, Replies: p.ReplyCount,
			Permalink: postPermalink(p.URI, p.Author.Handle),
		})
	}
	days := window.Hours() / 24
	if days > 0 {
		v.PostsPerDay = math.Round(float64(len(own))/days*100) / 100
	}
	v.Hashtags = topCounts(tags, 10)
	v.LinkDomains = topCounts(domains, 10)
	v.Languages = topCounts(langs, 5)
	return v
}

// itemTime is when the item entered the author's feed: the repost time for
// reposts, otherwise the post's createdAt (falling back to indexedAt).
func itemTime(it feedItem) time.Time {
	s := it.Post.Record.CreatedAt
	if it.Reason != nil && it.Reason.IndexedAt != "" {
		s = it.Reason.IndexedAt
	}
	if s == "" {
		s = it.Post.IndexedAt
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// indexedTime is when the AppView indexed the item: the repost time for
// reposts, otherwise the post's indexedAt.
func indexedTime(it feedItem) time.Time {
	s := it.Post.IndexedAt
	if it.Reason != nil && it.Reason.IndexedAt != "" {
		s = it.Reason.IndexedAt
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func newNovelActivityCmd(flags *rootFlags) *cobra.Command {
	var since string
	var maxPages, top int

	cmd := &cobra.Command{
		Use:   "activity [actor]",
		Short: "See an account's posting mix, posts per day, top posts, hashtags, and link domains over a time window.",
		Long: "Use this command for a per-account summary over a time window. " +
			"Do NOT use it to list the posts themselves; use 'feed author' instead. " +
			"Do NOT use it for arbitrary group-bys over synced tables; use 'analytics' instead.\n\n" +
			"Pages the account's author feed back to --since and reports originals, replies, quotes, and reposts, " +
			"posts per day, the most-engaged posts, and the top hashtags, link domains, and languages. Pinned posts " +
			"older than the window are ignored. window_covered is false when --max-pages ran out before --since.",
		Example: strings.Trim(`
  bluesky-pp-cli activity bsky.app --since 30d --agent
  bluesky-pp-cli activity did:plc:oky5czdrnfjpqslsw2a5iclo --since 7d --top 3`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "actor=bsky.app;--since=30d;--max-pages=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "activity")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one actor (handle, DID, or bsky.app profile URL)"))
			}
			actor, err := normalizeActor(args[0])
			if err != nil {
				return usageErr(err)
			}
			window, err := cliutil.ParseDurationLoose(since)
			if err != nil || window <= 0 {
				return usageErr(fmt.Errorf("--since must be a positive duration like 7d, 24h, or 2w"))
			}
			if top < 0 {
				return usageErr(fmt.Errorf("--top must be 0 or more"))
			}
			maxPages = capPages(maxPages)
			if cliutil.IsDogfoodEnv() {
				maxPages = 1
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// No whole-command deadline: paging can take many requests, and
			// the client already applies --timeout to each one.
			ctx := cmd.Context()
			did, err := resolveDID(ctx, c, actor)
			if err != nil {
				return err
			}
			now := time.Now().UTC()
			cutoff := now.Add(-window)
			items := make([]feedItem, 0)
			scanned, pages := 0, 0
			covered := false
			cursor := ""
			for pages < maxPages && !covered {
				params := map[string]string{"actor": did, "limit": "100", "filter": "posts_with_replies"}
				if cursor != "" {
					params["cursor"] = cursor
				}
				raw, err := xrpcGet(ctx, c, "app.bsky.feed.getAuthorFeed", params)
				if err != nil {
					return fmt.Errorf("fetching author feed of %s: %w", actor, err)
				}
				pages++
				var env struct {
					Feed   []feedItem `json:"feed"`
					Cursor string     `json:"cursor"`
				}
				if err := json.Unmarshal(raw, &env); err != nil {
					return fmt.Errorf("decoding author feed: %w", err)
				}
				for _, it := range env.Feed {
					scanned++
					if it.Reason != nil && strings.HasSuffix(it.Reason.Type, "#reasonPin") {
						continue
					}
					t := itemTime(it)
					if t.IsZero() {
						continue
					}
					// Stop paging on indexed time: the feed is ordered by it,
					// while createdAt is author-set and can be backdated.
					if it2 := indexedTime(it); !it2.IsZero() && it2.Before(cutoff) {
						covered = true
					}
					if t.Before(cutoff) {
						continue
					}
					items = append(items, it)
				}
				if env.Cursor == "" || len(env.Feed) == 0 {
					covered = true
					break
				}
				cursor = env.Cursor
			}
			view := summarizeActivity(items, did, window, top)
			view.Actor, view.Window = actor, since
			view.From, view.To = cutoff.Format(time.RFC3339), now.Format(time.RFC3339)
			view.ScannedItems, view.ScannedPages, view.WindowCovered = scanned, pages, covered
			if !covered {
				view.Note = fmt.Sprintf("read %d pages without reaching %s; counts cover only the newest posts, raise --max-pages", pages, view.From)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s, last %s: %d originals, %d replies, %d quotes, %d reposts (%.2f posts/day)\n",
				terminalText(w, actor), since, view.Originals, view.Replies, view.Quotes, view.Reposts, view.PostsPerDay)
			if view.Note != "" {
				fmt.Fprintln(w, view.Note)
			}
			for _, p := range view.TopPosts {
				text := strings.ReplaceAll(p.Text, "\n", " ")
				if r := []rune(text); len(r) > 90 {
					text = string(r[:90]) + "..."
				}
				fmt.Fprintf(w, "  %5d  %s\n         %s\n", p.Engagement, terminalText(w, text), terminalText(w, p.Permalink))
			}
			for _, group := range []struct {
				label string
				rows  []countEntry
			}{{"hashtags", view.Hashtags}, {"link domains", view.LinkDomains}, {"languages", view.Languages}} {
				if len(group.rows) == 0 {
					continue
				}
				parts := make([]string, 0, len(group.rows))
				for _, r := range group.rows {
					parts = append(parts, fmt.Sprintf("%s (%d)", terminalText(w, r.Key), r.Count))
				}
				fmt.Fprintf(w, "%s: %s\n", group.label, strings.Join(parts, ", "))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&since, "since", "7d", "Time window to summarize, like 7d, 24h, or 2w")
	cmd.Flags().IntVar(&maxPages, "max-pages", 5, "Maximum author-feed pages (100 items each) to read")
	cmd.Flags().IntVar(&top, "top", 5, "Number of most-engaged posts to include")
	return cmd
}
