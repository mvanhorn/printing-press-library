// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/internal/lobsters"
)

type threadView struct {
	ShortID       string                 `json:"short_id"`
	Title         string                 `json:"title"`
	URL           string                 `json:"url"`
	CommentsURL   string                 `json:"comments_url"`
	Score         int                    `json:"score"`
	Submitter     string                 `json:"submitter_user"`
	Tags          []string               `json:"tags"`
	TotalComments int                    `json:"total_comments"`
	Shown         int                    `json:"shown_comments"`
	Roots         []*lobsters.ThreadNode `json:"threads"`
}

func newNovelThreadCmd(flags *rootFlags) *cobra.Command {
	var top int
	var author string
	var maxDepth int
	var format string

	cmd := &cobra.Command{
		Use:   "thread <short_id>",
		Short: "Read a story's comments as a threaded tree, trimmed to the top subtrees or one commenter",
		Long: "Use this command to read a story's discussion as a threaded tree with score, depth and author filters. " +
			"Do NOT use it for the raw story record or flat comment JSON; use 'stories get' instead.\n\n" +
			"Lobsters returns comments as a flat list with depth and parent_comment. thread rebuilds the reply tree, " +
			"ranks top-level subtrees by score (--top), keeps one commenter plus ancestor context (--author), " +
			"limits nesting (--max-depth), and renders text, markdown, or JSON.",
		Example: strings.Trim(`
  lobsters-pp-cli thread xibh7v --top 3
  lobsters-pp-cli thread xibh7v --author drmorr --agent
  lobsters-pp-cli thread xibh7v --top 3 --format markdown`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "short_id=xibh7v;--top=3",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "thread")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("story short_id is required (e.g. lobsters-pp-cli thread xibh7v)"))
			}
			if format != "text" && format != "markdown" {
				return usageErr(fmt.Errorf("--format must be text or markdown, got %q", format))
			}
			id := storyIDFromArg(args[0])
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.Get(cmd.Context(), replacePathParam("/s/{short_id}.json", "short_id", id), map[string]string{})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var detail lobsters.StoryDetail
			if err := json.Unmarshal(data, &detail); err != nil {
				return fmt.Errorf("decoding story %s: %w", id, err)
			}
			roots := lobsters.BuildThread(detail.Comments)
			if author != "" {
				roots = lobsters.FilterAuthor(roots, author)
			}
			roots = lobsters.TopRoots(roots, top)
			roots = lobsters.PruneDepth(roots, maxDepth)
			view := threadView{
				ShortID:       detail.ShortID,
				Title:         detail.Title,
				URL:           detail.URL,
				CommentsURL:   detail.CommentsURL,
				Score:         detail.Score,
				Submitter:     detail.SubmitterUser,
				Tags:          detail.Tags,
				TotalComments: len(detail.Comments),
				Shown:         lobsters.CountNodes(roots),
				Roots:         roots,
			}
			if view.Tags == nil {
				view.Tags = make([]string, 0)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			if format == "markdown" {
				lobsters.RenderMarkdown(w, detail.Title, detail.CommentsURL, roots)
				return nil
			}
			fmt.Fprintf(w, "%s (%+d, %d comments, by %s)\n%s\n\n", detail.Title, detail.Score, len(detail.Comments), detail.SubmitterUser, detail.CommentsURL)
			if len(roots) == 0 {
				fmt.Fprintln(w, "No comments match.")
				return nil
			}
			lobsters.RenderText(w, roots)
			return nil
		},
	}
	cmd.Flags().IntVar(&top, "top", 0, "Keep only the N highest-scored top-level comment subtrees (0 = all)")
	cmd.Flags().StringVar(&author, "author", "", "Keep only this commenter's comments plus their ancestor comments for context")
	cmd.Flags().IntVar(&maxDepth, "max-depth", -1, "Maximum reply depth below top-level comments (0 = top-level only, -1 = unlimited)")
	cmd.Flags().StringVar(&format, "format", "text", "Human output format: text (indented tree) or markdown (nested quotes)")
	return cmd
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newNovelThreadCmd(flags))
	})
}

// storyIDFromArg accepts a bare short_id or a pasted story URL such as
// https://lobste.rs/s/xibh7v/some_slug and returns the short_id.
func storyIDFromArg(arg string) string {
	arg = strings.TrimSpace(arg)
	if i := strings.Index(arg, "/s/"); i >= 0 {
		rest := arg[i+3:]
		if j := strings.IndexAny(rest, "/?#."); j >= 0 {
			rest = rest[:j]
		}
		return rest
	}
	return arg
}
