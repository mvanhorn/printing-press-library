// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

// threadRow is one comment in a flattened, depth-annotated thread.
type threadRow struct {
	Depth       int    `json:"depth"`
	IDCode      string `json:"id_code"`
	ParentID    string `json:"parent_id_code,omitempty"`
	Author      string `json:"author"`
	AuthorName  string `json:"author_name,omitempty"`
	CreatedAt   string `json:"created_at"`
	Replies     int    `json:"replies"`
	Descendants int    `json:"descendants"`
	Text        string `json:"text"`
}

type devComment struct {
	IDCode    string       `json:"id_code"`
	CreatedAt string       `json:"created_at"`
	BodyHTML  string       `json:"body_html"`
	User      devPerson    `json:"user"`
	Children  []devComment `json:"children"`
}

// flattenComments walks the nested tree depth-first, keeping reply order.
func flattenComments(nodes []devComment, depth int, parent string, out *[]threadRow) int {
	total := 0
	for _, n := range nodes {
		idx := len(*out)
		*out = append(*out, threadRow{
			Depth:      depth,
			IDCode:     n.IDCode,
			ParentID:   parent,
			Author:     n.User.Username,
			AuthorName: n.User.Name,
			CreatedAt:  n.CreatedAt,
			Replies:    len(n.Children),
			Text:       htmlToText(n.BodyHTML),
		})
		desc := flattenComments(n.Children, depth+1, n.IDCode, out)
		(*out)[idx].Descendants = desc
		total += 1 + desc
	}
	return total
}

func fetchThreadRows(ctx context.Context, flags *rootFlags, key, id string) ([]threadRow, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, err
	}
	data, err := c.Get(ctx, "/api/comments", map[string]string{key: id})
	if err != nil {
		return nil, err
	}
	var tree []devComment
	if err := json.Unmarshal(data, &tree); err != nil {
		return nil, fmt.Errorf("parsing comments: %w", err)
	}
	rows := make([]threadRow, 0)
	flattenComments(tree, 0, "", &rows)
	return rows, nil
}

func filterThreadRows(rows []threadRow, maxDepth int, author string) []threadRow {
	out := make([]threadRow, 0, len(rows))
	author = strings.TrimPrefix(strings.ToLower(author), "@")
	for _, r := range rows {
		if maxDepth >= 0 && r.Depth > maxDepth {
			continue
		}
		if author != "" && strings.ToLower(r.Author) != author {
			continue
		}
		out = append(out, r)
	}
	return out
}

func renderThreadHuman(w io.Writer, rows []threadRow, maxChars int) {
	for _, r := range rows {
		indent := strings.Repeat("  ", r.Depth)
		text := strings.ReplaceAll(r.Text, "\n", " ")
		if maxChars > 0 {
			text = truncateRunes(text, maxChars)
		}
		replies := ""
		if r.Replies > 0 {
			replies = fmt.Sprintf(" (%d replies)", r.Replies)
		}
		fmt.Fprintf(w, "%s@%s · %s%s\n%s  %s\n", indent, r.Author, r.CreatedAt, replies, indent, text)
	}
}

func newNovelThreadCmd(flags *rootFlags) *cobra.Command {
	var maxDepth int
	var author string
	var podcast bool
	var maxChars int

	cmd := &cobra.Command{
		Use:   "thread [url-or-path-or-id]",
		Short: "Read an article's comment thread as flat, depth-annotated rows",
		Long: `Fetch every comment on a dev.to article and flatten the nested reply tree
into rows with depth, parent id, author, reply counts and plain text (HTML
stripped). Accepts a dev.to URL, a username/slug path, or a numeric article
id. With --podcast the argument is a podcast episode id.

Use this command for a readable, flat, depth-annotated comment thread. Do NOT
use it when you need the raw nested JSON; use 'comments get-by-article-id'
instead.`,
		Example: strings.Trim(`
  devto-pp-cli thread 5152084
  devto-pp-cli thread https://dev.to/ben/meme-monday-4f37 --max-depth 0
  devto-pp-cli thread 5152084 --agent --select author,depth,text`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "ref=5152084",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "thread")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("an article URL, username/slug path, or id is required"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			key, id := "a_id", args[0]
			if podcast {
				key = "p_id"
			} else {
				ref, err := parseArticleRef(args[0])
				if err != nil {
					return usageErr(err)
				}
				if ref.ID != "" {
					id = ref.ID
				} else {
					c, err := flags.newClient()
					if err != nil {
						return err
					}
					data, err := c.Get(ctx, ref.apiPath(), nil)
					if err != nil {
						return classifyAPIErrorOnly(err)
					}
					var a devArticle
					if err := json.Unmarshal(data, &a); err != nil {
						return fmt.Errorf("parsing article: %w", err)
					}
					id = fmt.Sprint(a.ID)
				}
			}
			rows, err := fetchThreadRows(ctx, flags, key, id)
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			rows = filterThreadRows(rows, maxDepth, author)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No comments.")
				return nil
			}
			renderThreadHuman(humanWriter(cmd.OutOrStdout()), rows, maxChars)
			return nil
		},
	}
	cmd.Flags().IntVar(&maxDepth, "max-depth", -1, "Deepest reply level to include (0 = top-level comments only, -1 = all)")
	cmd.Flags().StringVar(&author, "author", "", "Only include comments by this username")
	cmd.Flags().BoolVar(&podcast, "podcast", false, "Treat the argument as a podcast episode id")
	cmd.Flags().IntVar(&maxChars, "max-chars", 280, "Truncate each comment in human output (0 = no limit; JSON is never truncated)")
	return cmd
}
