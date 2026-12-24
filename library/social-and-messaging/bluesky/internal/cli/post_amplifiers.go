// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/internal/cliutil"

	"github.com/spf13/cobra"
)

type amplifier struct {
	DID            string   `json:"did"`
	Handle         string   `json:"handle"`
	DisplayName    string   `json:"display_name,omitempty"`
	FollowersCount int      `json:"followers_count"`
	Engagement     []string `json:"engagement"`
	QuoteURI       string   `json:"quote_uri,omitempty"`
}

type fetchFailure struct {
	Source string `json:"source"`
	Error  string `json:"error"`
}

type amplifiersView struct {
	Post          string         `json:"post"`
	LikeCount     int            `json:"like_count"`
	RepostCount   int            `json:"repost_count"`
	QuoteCount    int            `json:"quote_count"`
	ReplyCount    int            `json:"reply_count"`
	ScannedActors int            `json:"scanned_actors"`
	Complete      bool           `json:"complete"`
	Note          string         `json:"note,omitempty"`
	Amplifiers    []amplifier    `json:"amplifiers"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
}

func newNovelPostAmplifiersCmd(flags *rootFlags) *cobra.Command {
	var limit, maxPages int
	var includeLikes bool

	cmd := &cobra.Command{
		Use:   "amplifiers [post-url-or-at-uri]",
		Short: "Rank a post's reposters and quoters by follower count.",
		Long: "Use this command to rank who spread a post, by audience size. " +
			"Do NOT use it to list raw likers, reposters or quoters; use 'post likes', 'post reposted-by' or 'post quotes' instead.\n\n" +
			"Pages reposters and quote posts (and likers with --include-likes), merges them by account, " +
			"looks up each account's follower count, and sorts by reach.",
		Example: strings.Trim(`
  bluesky-pp-cli post amplifiers https://bsky.app/profile/bsky.app/post/3l6oveex3ii2l --limit 20 --agent
  bluesky-pp-cli post amplifiers at://bsky.app/app.bsky.feed.post/3l6oveex3ii2l --include-likes --max-pages 1`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "post=https://bsky.app/profile/bsky.app/post/3l6oveex3ii2l;--limit=5;--max-pages=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "post amplifiers")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one post URL or AT-URI"))
			}
			uri, err := normalizePostURI(args[0])
			if err != nil {
				return usageErr(err)
			}
			if limit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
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

			uri, err = canonicalRecordURI(ctx, c, uri)
			if err != nil {
				return err
			}
			view := amplifiersView{Post: uri, Amplifiers: make([]amplifier, 0)}
			raw, err := xrpcGet(ctx, c, "app.bsky.feed.getPosts", map[string]string{"uris": uri})
			if err != nil {
				return fmt.Errorf("fetching post %s: %w", uri, err)
			}
			var posts struct {
				Posts []bskyPost `json:"posts"`
			}
			if err := json.Unmarshal(raw, &posts); err != nil {
				return fmt.Errorf("decoding post: %w", err)
			}
			if len(posts.Posts) == 0 {
				return fmt.Errorf("post %s not found", uri)
			}
			p := posts.Posts[0]
			view.Post = p.URI
			view.LikeCount, view.RepostCount, view.QuoteCount, view.ReplyCount = p.LikeCount, p.RepostCount, p.QuoteCount, p.ReplyCount

			byDID := map[string]*amplifier{}
			order := make([]string, 0)
			add := func(prof bskyProfile, kind, quoteURI string) {
				if prof.DID == "" {
					return
				}
				a, ok := byDID[prof.DID]
				if !ok {
					a = &amplifier{DID: prof.DID, Handle: prof.Handle, DisplayName: prof.DisplayName}
					byDID[prof.DID] = a
					order = append(order, prof.DID)
				}
				for _, e := range a.Engagement {
					if e == kind {
						return
					}
				}
				a.Engagement = append(a.Engagement, kind)
				if quoteURI != "" && a.QuoteURI == "" {
					a.QuoteURI = quoteURI
				}
			}

			reposters, _, repostsDone, err := pageActorList(ctx, c, "app.bsky.feed.getRepostedBy", map[string]string{"uri": p.URI}, "repostedBy", maxPages, false)
			if err != nil {
				view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "reposts", Error: err.Error()})
			}
			for _, r := range reposters {
				add(r, "repost", "")
			}
			quotes, quotesDone, err := pageQuotes(ctx, c, p.URI, maxPages)
			if err != nil {
				view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "quotes", Error: err.Error()})
			}
			for _, q := range quotes {
				add(q.Author, "quote", q.URI)
			}
			likesDone := true
			if includeLikes {
				var likers []bskyProfile
				likers, likesDone, err = pageLikers(ctx, c, p.URI, maxPages)
				if err != nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "likes", Error: err.Error()})
				}
				for _, l := range likers {
					add(l, "like", "")
				}
			}
			view.ScannedActors = len(order)

			profiles, err := fetchProfiles(ctx, c, order)
			if err != nil {
				view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "profiles", Error: err.Error()})
			}
			// Decide completeness after every fetch, profiles included: an
			// account without a loaded profile ranks at 0 followers.
			view.Complete = repostsDone && quotesDone && likesDone && len(view.FetchFailures) == 0
			switch {
			case len(view.FetchFailures) > 0:
				view.Note = "some fetches failed (see fetch_failures), so the ranking is partial; run again to retry"
			case !view.Complete:
				view.Note = fmt.Sprintf("ranking covers only the %d accounts read (%d reposts and %d quotes on the post); raise --max-pages to read more", view.ScannedActors, p.RepostCount, p.QuoteCount)
			}
			for _, did := range order {
				a := byDID[did]
				if prof, ok := profiles[did]; ok {
					a.FollowersCount = prof.FollowersCount
				}
				view.Amplifiers = append(view.Amplifiers, *a)
			}
			sort.SliceStable(view.Amplifiers, func(i, j int) bool {
				return view.Amplifiers[i].FollowersCount > view.Amplifiers[j].FollowersCount
			})
			if len(view.Amplifiers) > limit {
				view.Amplifiers = view.Amplifiers[:limit]
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(os.Stderr, "warning: %d fetches failed (see fetch_failures); accounts without a loaded profile show 0 followers\n", len(view.FetchFailures))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s\n%d likes, %d reposts, %d quotes, %d replies\n", terminalText(w, postPermalink(p.URI, p.Author.Handle)), p.LikeCount, p.RepostCount, p.QuoteCount, p.ReplyCount)
			if view.Note != "" {
				fmt.Fprintln(w, view.Note)
			}
			fmt.Fprintln(w)
			if len(view.Amplifiers) == 0 {
				fmt.Fprintln(w, "No reposts or quotes found.")
				return nil
			}
			for i, a := range view.Amplifiers {
				fmt.Fprintf(w, "%3d. @%-32s %8d followers  %s\n", i+1, terminalText(w, a.Handle), a.FollowersCount, strings.Join(a.Engagement, ","))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum accounts to return")
	cmd.Flags().IntVar(&maxPages, "max-pages", 1, "Maximum pages (100 accounts each) to read per engagement type")
	cmd.Flags().BoolVar(&includeLikes, "include-likes", false, "Also include accounts that liked the post")
	return cmd
}

// pageQuotes reads up to maxPages of quote posts. done is true when the
// cursor ran out, meaning every quote was read.
func pageQuotes(ctx contextLike, c clientLike, uri string, maxPages int) (out []bskyPost, done bool, err error) {
	out = make([]bskyPost, 0)
	cursor := ""
	for page := 0; page < maxPages; page++ {
		params := map[string]string{"uri": uri, "limit": "100"}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := xrpcGet(ctx, c, "app.bsky.feed.getQuotes", params)
		if err != nil {
			return out, false, err
		}
		var env struct {
			Posts  []bskyPost `json:"posts"`
			Cursor string     `json:"cursor"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			return out, false, fmt.Errorf("decoding getQuotes: %w", err)
		}
		out = append(out, env.Posts...)
		if env.Cursor == "" {
			return out, true, nil
		}
		cursor = env.Cursor
	}
	return out, false, nil
}

// pageLikers reads up to maxPages of likers. done is true when the cursor
// ran out, meaning every liker was read.
func pageLikers(ctx contextLike, c clientLike, uri string, maxPages int) (out []bskyProfile, done bool, err error) {
	out = make([]bskyProfile, 0)
	cursor := ""
	for page := 0; page < maxPages; page++ {
		params := map[string]string{"uri": uri, "limit": "100"}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := xrpcGet(ctx, c, "app.bsky.feed.getLikes", params)
		if err != nil {
			return out, false, err
		}
		var env struct {
			Likes []struct {
				Actor bskyProfile `json:"actor"`
			} `json:"likes"`
			Cursor string `json:"cursor"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			return out, false, fmt.Errorf("decoding getLikes: %w", err)
		}
		for _, l := range env.Likes {
			out = append(out, l.Actor)
		}
		if env.Cursor == "" {
			return out, true, nil
		}
		cursor = env.Cursor
	}
	return out, false, nil
}
