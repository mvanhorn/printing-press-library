// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/internal/cliutil"

	"github.com/spf13/cobra"
)

type threadComment struct {
	ID        int64            `json:"id"`
	Author    string           `json:"author"`
	Score     int64            `json:"score"`
	Published string           `json:"published"`
	Content   string           `json:"content"`
	Deleted   bool             `json:"deleted,omitempty"`
	Removed   bool             `json:"removed,omitempty"`
	Depth     int              `json:"depth"`
	Replies   []*threadComment `json:"replies"`
	parentID  int64
	path      string
	skip      bool
}

type threadPost struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	URL       string `json:"url,omitempty"`
	Body      string `json:"body,omitempty"`
	Author    string `json:"author"`
	Community string `json:"community"`
	Score     int64  `json:"score"`
	Comments  int64  `json:"comments"`
	Published string `json:"published"`
	APID      string `json:"ap_id,omitempty"`
}

type threadView struct {
	Post         threadPost       `json:"post"`
	Sort         string           `json:"sort"`
	FetchedCount int              `json:"fetched_comments"`
	Truncated    bool             `json:"truncated"`
	Focus        int64            `json:"focus,omitempty"`
	Comments     []*threadComment `json:"comments"`
}

func newNovelThreadCmd(flags *rootFlags) *cobra.Command {
	var flagMaxDepth int
	var flagSort string
	var flagFocus int64
	var flagMax int

	cmd := &cobra.Command{
		Use:   "thread <post-id>",
		Short: "Read a post and its whole nested comment tree in one command, as an indented outline or nested JSON.",
		Long: strings.Trim(`
Fetch a post plus every page of its comments and rebuild the reply tree from
each comment's path, so the discussion reads top to bottom with replies nested
under their parents. Use --focus to show only the replies under one comment.

Use this command to read a post together with its full nested comment tree.
Do NOT use it to page through a flat list of comments; use 'comments list' instead.`, "\n"),
		Example: strings.Trim(`
  lemmy-pp-cli thread 1 --max-depth 3 --agent
  lemmy-pp-cli thread 55204818 --sort Top --max-comments 200`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "post-id=1;--max-depth=3",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "thread")
			}
			if len(args) != 1 {
				return usageErr(fmt.Errorf("thread takes exactly one post id, e.g. 'lemmy-pp-cli thread 1'"))
			}
			postID, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 64)
			if err != nil || postID <= 0 {
				return usageErr(fmt.Errorf("post id %q must be a positive number", args[0]))
			}
			if !validSort(flagSort, []string{"Hot", "Top", "New", "Old", "Controversial"}) {
				return usageErr(fmt.Errorf("invalid --sort %q: one of Hot, Top, New, Old, Controversial", flagSort))
			}
			if flagMaxDepth < 0 || flagMax < 0 {
				return usageErr(fmt.Errorf("--max-depth and --max-comments must be >= 0"))
			}
			if cliutil.IsDogfoodEnv() && (flagMax == 0 || flagMax > 100) {
				flagMax = 100
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			postResp, err := lemmyGet(ctx, c, "/post", map[string]string{"id": strconv.FormatInt(postID, 10)})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			// A missing post returns a 4xx couldnt_find_post error above; a 200
			// without post_view is tolerated so the comment tree still renders.
			pv := jmap(postResp, "post_view")
			if pv == nil {
				pv = map[string]any{"post": map[string]any{"id": float64(postID)}}
			}
			view := threadView{
				Post: threadPost{
					ID:        jnum(pv, "post/id"),
					Title:     jstr(pv, "post/name"),
					URL:       jstr(pv, "post/url"),
					Body:      jstr(pv, "post/body"),
					Author:    qualifiedName(jmap(pv, "creator")),
					Community: qualifiedName(jmap(pv, "community")),
					Score:     jnum(pv, "counts/score"),
					Comments:  jnum(pv, "counts/comments"),
					Published: jstr(pv, "post/published"),
					APID:      jstr(pv, "post/ap_id"),
				},
				Sort:     flagSort,
				Focus:    flagFocus,
				Comments: []*threadComment{},
			}

			seen := map[int64]*threadComment{}
			var order []*threadComment
			const pageSize = 50
			for page := 1; ; page++ {
				params := map[string]string{
					"post_id": strconv.FormatInt(postID, 10),
					"sort":    flagSort,
					"limit":   strconv.Itoa(pageSize),
					"page":    strconv.Itoa(page),
					"type_":   "All",
				}
				if flagFocus > 0 {
					params["parent_id"] = strconv.FormatInt(flagFocus, 10)
				}
				resp, err := lemmyGet(ctx, c, "/comment/list", params)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				items := jarr(resp, "comments")
				added := 0
				for _, item := range items {
					id := jnum(item, "comment/id")
					if id == 0 || seen[id] != nil {
						continue
					}
					tc := &threadComment{
						ID:        id,
						Author:    qualifiedName(jmap(item, "creator")),
						Score:     jnum(item, "counts/score"),
						Published: jstr(item, "comment/published"),
						Content:   jstr(item, "comment/content"),
						Deleted:   jbool(item, "comment/deleted"),
						Removed:   jbool(item, "comment/removed"),
						Replies:   []*threadComment{},
						path:      jstr(item, "comment/path"),
					}
					seen[id] = tc
					order = append(order, tc)
					added++
					if flagMax > 0 && len(order) >= flagMax {
						break
					}
				}
				if flagMax > 0 && len(order) >= flagMax {
					view.Truncated = len(items) == pageSize || int64(len(order)) < view.Post.Comments
					break
				}
				if len(items) < pageSize || added == 0 {
					break
				}
			}
			view.FetchedCount = len(order)
			view.Comments = buildCommentTree(order, seen, flagFocus, flagMaxDepth)

			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				renderThread(cmd.OutOrStdout(), view)
				return nil
			}
			// --agent/--compact would otherwise drop comment text from the
			// top-level comments while nested replies keep it.
			// Keep deleted/removed too, or blanked comments show up as empty
			// content with no explanation.
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "content", "replies", "depth", "author", "deleted", "removed")
		},
	}
	cmd.Flags().IntVar(&flagMaxDepth, "max-depth", 0, "Only keep replies up to this depth below the top level (0 for no limit)")
	cmd.Flags().StringVar(&flagSort, "sort", "Hot", "Comment order within each level: Hot, Top, New, Old, Controversial")
	cmd.Flags().Int64Var(&flagFocus, "focus", 0, "Only show the replies under this comment id")
	cmd.Flags().IntVar(&flagMax, "max-comments", 500, "Stop after fetching this many comments (0 for all)")
	return cmd
}

// buildCommentTree links comments to their parents using Lemmy's path field
// ("0.<root>.<child>..."). Comments whose parent was not fetched become roots.
func buildCommentTree(order []*threadComment, byID map[int64]*threadComment, focus int64, maxDepth int) []*threadComment {
	roots := []*threadComment{}
	for _, tc := range order {
		segs := strings.Split(tc.path, ".")
		ids := make([]int64, 0, len(segs))
		for _, s := range segs {
			if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
				ids = append(ids, n)
			}
		}
		// Depth counts levels below the thread root (or below the focus comment).
		depth := len(ids) - 1
		if focus > 0 {
			for i, id := range ids {
				if id == focus {
					depth = len(ids) - 2 - i
					break
				}
			}
		}
		if focus > 0 && tc.ID == focus {
			// Lemmy's parent_id filter returns the focus comment itself; the
			// view shows only what sits under it.
			tc.skip = true
			continue
		}
		if depth < 0 {
			depth = 0
		}
		tc.Depth = depth
		if len(ids) >= 2 {
			tc.parentID = ids[len(ids)-2]
		}
	}
	for _, tc := range order {
		if tc.skip || (maxDepth > 0 && tc.Depth > maxDepth) {
			continue
		}
		if parent := byID[tc.parentID]; parent != nil && !parent.skip && tc.parentID != tc.ID && (maxDepth == 0 || parent.Depth <= maxDepth) {
			parent.Replies = append(parent.Replies, tc)
			continue
		}
		roots = append(roots, tc)
	}
	return roots
}

func renderThread(w io.Writer, v threadView) {
	fmt.Fprintf(w, "%s\n", v.Post.Title)
	fmt.Fprintf(w, "by %s in %s · score %d · %d comments\n", v.Post.Author, v.Post.Community, v.Post.Score, v.Post.Comments)
	if v.Post.URL != "" {
		fmt.Fprintf(w, "%s\n", v.Post.URL)
	}
	if v.Post.Body != "" {
		fmt.Fprintf(w, "\n%s\n", truncateText(v.Post.Body, 400))
	}
	fmt.Fprintln(w)
	var walk func(list []*threadComment, indent int)
	walk = func(list []*threadComment, indent int) {
		for _, tc := range list {
			pad := strings.Repeat("  ", indent)
			text := truncateText(tc.Content, 300)
			if tc.Deleted {
				text = "[deleted]"
			} else if tc.Removed {
				text = "[removed]"
			}
			fmt.Fprintf(w, "%s- %s (%d) #%d: %s\n", pad, tc.Author, tc.Score, tc.ID, text)
			walk(tc.Replies, indent+1)
		}
	}
	walk(v.Comments, 0)
	if v.Truncated {
		fmt.Fprintf(w, "\n(stopped after %d comments; raise --max-comments to fetch more)\n", v.FetchedCount)
	}
}

func validSort(v string, allowed []string) bool {
	if v == "" {
		return true
	}
	for _, s := range allowed {
		if s == v {
			return true
		}
	}
	return false
}
