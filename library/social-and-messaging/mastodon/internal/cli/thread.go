// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

type threadNode struct {
	ID          string `json:"id"`
	Depth       int    `json:"depth"`
	InReplyToID string `json:"in_reply_to_id,omitempty"`
	Acct        string `json:"acct"`
	CreatedAt   string `json:"created_at"`
	Text        string `json:"text"`
	SpoilerText string `json:"spoiler_text,omitempty"`
	Replies     int    `json:"replies_count"`
	Reblogs     int    `json:"reblogs_count"`
	Favourites  int    `json:"favourites_count"`
	URL         string `json:"url,omitempty"`
	Focus       bool   `json:"focus,omitempty"`
}

// buildThread orders ancestors, focus and descendants into a depth-first
// reply tree. Statuses whose parent is missing attach at the root.
func buildThread(ancestors []mStatus, focus mStatus, descendants []mStatus) []threadNode {
	all := make([]mStatus, 0, len(ancestors)+1+len(descendants))
	all = append(all, ancestors...)
	all = append(all, focus)
	all = append(all, descendants...)
	byID := make(map[string]bool, len(all))
	for _, s := range all {
		byID[s.ID] = true
	}
	children := map[string][]mStatus{}
	var roots []mStatus
	for _, s := range all {
		if s.InReplyToID == "" || !byID[s.InReplyToID] {
			roots = append(roots, s)
			continue
		}
		children[s.InReplyToID] = append(children[s.InReplyToID], s)
	}
	var out []threadNode
	seen := map[string]bool{}
	var walk func(s mStatus, depth int)
	walk = func(s mStatus, depth int) {
		if seen[s.ID] {
			return
		}
		seen[s.ID] = true
		out = append(out, threadNode{
			ID: s.ID, Depth: depth, InReplyToID: s.InReplyToID, Acct: s.Account.Acct,
			CreatedAt: s.CreatedAt, Text: stripHTML(s.Content), SpoilerText: s.SpoilerText,
			Replies: s.RepliesCount, Reblogs: s.ReblogsCount, Favourites: s.FavouritesCount,
			URL: s.URL, Focus: s.ID == focus.ID,
		})
		for _, ch := range children[s.ID] {
			walk(ch, depth+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	// Statuses caught in a reply cycle never reach a root; keep them.
	for _, s := range all {
		walk(s, 0)
	}
	return out
}

func newNovelThreadCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "thread <status-id-or-url>",
		Short: "Read a whole conversation as an indented reply tree with plain text, content warnings and counts",
		Long: "Use this command to read a whole conversation as a tree. Do NOT use this command for the raw ancestors/descendants arrays; use 'statuses context' instead.\n\n" +
			"Accepts a status ID (queried on the configured instance) or a status URL from any instance; for URLs the host in the URL is queried.",
		Example:     "  mastodon-pp-cli thread https://mastodon.social/@Gargron/117424335791768954 --agent",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "status-id-or-url=117424335791768954"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "thread")
			}
			id, host, err := parseStatusRef(args[0])
			if err != nil {
				return err
			}
			c, _, err := instanceClient(flags, host)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			var focus mStatus
			if err := getJSON(ctx, c, "/api/v1/statuses/"+id, nil, &focus); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			// A boost has no thread or engagement of its own; follow it to the original post.
			if focus.Reblog != nil {
				focus = *focus.Reblog
				id = focus.ID
			}
			var ctxResp struct {
				Ancestors   []mStatus `json:"ancestors"`
				Descendants []mStatus `json:"descendants"`
			}
			if err := getJSON(ctx, c, "/api/v1/statuses/"+url.PathEscape(id)+"/context", nil, &ctxResp); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			nodes := buildThread(ctxResp.Ancestors, focus, ctxResp.Descendants)
			if wantsHumanTable(cmd.OutOrStdout(), flags) && !flags.asJSON {
				w := cmd.OutOrStdout()
				for _, n := range nodes {
					indent := strings.Repeat("  ", n.Depth)
					marker := ""
					if n.Focus {
						marker = " <-"
					}
					fmt.Fprintf(w, "%s@%s  %s  (r%d b%d f%d)%s\n", indent, termSafe(n.Acct), termSafe(n.CreatedAt), n.Replies, n.Reblogs, n.Favourites, marker)
					if n.SpoilerText != "" {
						fmt.Fprintf(w, "%s  CW: %s\n", indent, termSafe(n.SpoilerText))
					}
					for _, line := range strings.Split(n.Text, "\n") {
						fmt.Fprintf(w, "%s  %s\n", indent, line)
					}
				}
				return nil
			}
			return emitJSON(flags, cmd.OutOrStdout(), nodes)
		},
	}
	return cmd
}
