// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// threadNode mirrors app.bsky.feed.defs#threadViewPost. notFoundPost and
// blockedPost unions carry no post and are skipped.
type threadNode struct {
	Type    string          `json:"$type"`
	Post    *bskyPost       `json:"post,omitempty"`
	Parent  json.RawMessage `json:"parent,omitempty"`
	Replies []threadNode    `json:"replies,omitempty"`
}

type flatRow struct {
	Depth       int    `json:"depth"`
	URI         string `json:"uri"`
	ParentURI   string `json:"parent_uri,omitempty"`
	Handle      string `json:"handle"`
	DisplayName string `json:"display_name,omitempty"`
	CreatedAt   string `json:"created_at"`
	Text        string `json:"text"`
	LikeCount   int    `json:"like_count"`
	RepostCount int    `json:"repost_count"`
	ReplyCount  int    `json:"reply_count"`
	QuoteCount  int    `json:"quote_count"`
	Permalink   string `json:"permalink"`
}

func rowFromPost(p *bskyPost, depth int, parent string) flatRow {
	return flatRow{
		Depth:       depth,
		URI:         p.URI,
		ParentURI:   parent,
		Handle:      p.Author.Handle,
		DisplayName: p.Author.DisplayName,
		CreatedAt:   p.Record.CreatedAt,
		Text:        p.Record.Text,
		LikeCount:   p.LikeCount,
		RepostCount: p.RepostCount,
		ReplyCount:  p.ReplyCount,
		QuoteCount:  p.QuoteCount,
		Permalink:   postPermalink(p.URI, p.Author.Handle),
	}
}

// parentChain returns ancestors of the anchor, root first.
func parentChain(raw json.RawMessage) []*bskyPost {
	var chain []*bskyPost
	for len(raw) > 0 && string(raw) != "null" {
		var n threadNode
		if err := json.Unmarshal(raw, &n); err != nil || n.Post == nil {
			break
		}
		chain = append(chain, n.Post)
		raw = n.Parent
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}

func sortedReplies(replies []threadNode) []threadNode {
	out := make([]threadNode, 0, len(replies))
	for _, r := range replies {
		if r.Post != nil {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Post.Record.CreatedAt < out[j].Post.Record.CreatedAt
	})
	return out
}

// flattenThread walks the anchor's ancestors and then its replies depth
// first in chronological order. Ancestors get negative depth.
func flattenThread(root threadNode) []flatRow {
	rows := make([]flatRow, 0)
	if root.Post == nil {
		return rows
	}
	ancestors := parentChain(root.Parent)
	prev := ""
	for i, p := range ancestors {
		rows = append(rows, rowFromPost(p, i-len(ancestors), prev))
		prev = p.URI
	}
	var walk func(n threadNode, depth int, parent string)
	walk = func(n threadNode, depth int, parent string) {
		rows = append(rows, rowFromPost(n.Post, depth, parent))
		for _, r := range sortedReplies(n.Replies) {
			walk(r, depth+1, n.Post.URI)
		}
	}
	walk(root, 0, prev)
	return rows
}

// unrollAuthor returns the anchor author's self-thread: same-author
// ancestors directly above the anchor, the anchor, then the chain of
// same-author replies (earliest same-author reply at each level).
func unrollAuthor(root threadNode) []flatRow {
	rows := make([]flatRow, 0)
	if root.Post == nil {
		return rows
	}
	author := root.Post.Author.DID
	ancestors := parentChain(root.Parent)
	start := len(ancestors)
	for start > 0 && ancestors[start-1].Author.DID == author {
		start--
	}
	prev := ""
	for i := start; i < len(ancestors); i++ {
		rows = append(rows, rowFromPost(ancestors[i], len(rows), prev))
		prev = ancestors[i].URI
	}
	n := root
	for {
		rows = append(rows, rowFromPost(n.Post, len(rows), prev))
		prev = n.Post.URI
		var next *threadNode
		for _, r := range sortedReplies(n.Replies) {
			if r.Post.Author.DID == author {
				r := r
				next = &r
				break
			}
		}
		if next == nil {
			break
		}
		n = *next
	}
	return rows
}

func newNovelPostFlattenCmd(flags *rootFlags) *cobra.Command {
	var authorOnly bool
	var depth, parentHeight int

	cmd := &cobra.Command{
		Use:   "flatten [post-url-or-at-uri]",
		Short: "Turn any Bluesky thread URL into flat, ordered, citable rows, or unroll just the author's self-thread.",
		Long: "Use this command for a flat, ordered, citable copy of a conversation or an author's unrolled self-thread. " +
			"Do NOT use it for the raw nested thread payload; use 'post thread' instead.\n\n" +
			"Accepts a bsky.app post URL or an AT-URI. Ancestors of the given post appear first with negative depth; " +
			"replies follow depth-first in chronological order. With --author-only, only the original author's " +
			"self-reply chain is returned, numbered from 0.",
		Example: strings.Trim(`
  bluesky-pp-cli post flatten https://bsky.app/profile/bsky.app/post/3l6oveex3ii2l --author-only --agent
  bluesky-pp-cli post flatten at://bsky.app/app.bsky.feed.post/3l6oveex3ii2l --depth 2 --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "post=https://bsky.app/profile/bsky.app/post/3l6oveex3ii2l;--depth=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "post flatten")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one post URL or AT-URI"))
			}
			uri, err := normalizePostURI(args[0])
			if err != nil {
				return usageErr(err)
			}
			if authorOnly && !cmd.Flags().Changed("depth") {
				// A self-thread can be long; read the whole reply chain.
				depth = 1000
			}
			if depth < 0 || depth > 1000 || parentHeight < 0 || parentHeight > 1000 {
				return usageErr(fmt.Errorf("--depth and --parent-height must be between 0 and 1000"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			raw, err := xrpcGet(ctx, c, "app.bsky.feed.getPostThread", map[string]string{
				"uri":          uri,
				"depth":        itoa(depth),
				"parentHeight": itoa(parentHeight),
			})
			if err != nil {
				return fmt.Errorf("fetching thread %s: %w", uri, err)
			}
			var env struct {
				Thread threadNode `json:"thread"`
			}
			if err := json.Unmarshal(raw, &env); err != nil {
				return fmt.Errorf("decoding thread: %w", err)
			}
			if env.Thread.Post == nil {
				return fmt.Errorf("thread anchor is unavailable (%s): the post may be deleted or blocked", env.Thread.Type)
			}
			var rows []flatRow
			if authorOnly {
				rows = unrollAuthor(env.Thread)
			} else {
				rows = flattenThread(env.Thread)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			w := cmd.OutOrStdout()
			for _, r := range rows {
				indent := ""
				if !authorOnly && r.Depth > 0 {
					indent = strings.Repeat("  ", r.Depth)
				}
				fmt.Fprintf(w, "%s@%s  %s  (%d likes, %d reposts)\n", indent, terminalText(w, r.Handle), terminalText(w, r.CreatedAt), r.LikeCount, r.RepostCount)
				for _, line := range strings.Split(r.Text, "\n") {
					fmt.Fprintf(w, "%s  %s\n", indent, terminalText(w, line))
				}
				fmt.Fprintf(w, "%s  %s\n\n", indent, terminalText(w, r.Permalink))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&authorOnly, "author-only", false, "Return only the original author's self-reply chain (unroll a thread)")
	cmd.Flags().IntVar(&depth, "depth", 6, "Reply levels to include below the post (0-1000)")
	cmd.Flags().IntVar(&parentHeight, "parent-height", 80, "Ancestor levels to include above the post (0-1000)")
	return cmd
}
