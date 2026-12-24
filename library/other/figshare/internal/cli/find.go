// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/mvanhorn/printing-press-library/library/other/figshare/internal/client"

	"github.com/spf13/cobra"
)

type findHit struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	DOI           string `json:"doi"`
	ItemType      string `json:"item_type"`
	PublishedDate string `json:"published_date"`
	URL           string `json:"url"`
}

type findView struct {
	Query    string    `json:"query"`
	Category string    `json:"category,omitempty"`
	ItemType string    `json:"item_type,omitempty"`
	Since    string    `json:"since,omitempty"`
	Count    int       `json:"count"`
	Results  []findHit `json:"results"`
}

type fsCategoryNode struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	ParentID int64  `json:"parent_id"`
	Path     string `json:"path"`
}

type fsItemType struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	StringID string `json:"string_id"`
	URLName  string `json:"url_name"`
}

var fsDatePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func newNovelFindCmd(flags *rootFlags) *cobra.Command {
	var category, itemType, since, listCategories, order string
	var limit, page int
	cmd := &cobra.Command{
		Use:   "find [query]",
		Short: "Search by category and item-type names instead of numeric IDs.",
		Long: strings.Trim(`
Use this command for live, filtered Figshare searches by human-readable category
or item-type names. Do NOT use this command to query locally synced data offline;
use 'search' instead. For raw ID-based API search use 'articles search'.

--item-type accepts names like dataset, figure, preprint or software (or the
numeric id). --category accepts a category title from Figshare's taxonomy, matched
exactly or by a unique case-insensitive substring; run --list-categories <text> to
see candidates. With no query or filters it lists the newest public items.
Search-highlight HTML is stripped from titles.

Licenses are not a search filter in Figshare's public API, so there is no
--license flag; use 'reuse-check' on the results instead.`, "\n"),
		Example: strings.Trim(`
  figshare-pp-cli find "soil nitrogen" --item-type dataset --since 2025-01-01
  figshare-pp-cli find nitrogen --category "Soil sciences" --limit 5 --agent
  figshare-pp-cli find --list-categories soil`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "query=climate;--item-type=dataset;--limit=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "find")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			if listCategories != "" {
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				cats, err := fetchFigshareCategories(ctx, c)
				if err != nil {
					return err
				}
				matches := matchCategories(cats, listCategories)
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), matches, flags)
				}
				tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
				fmt.Fprintln(tw, "ID\tTITLE")
				for _, m := range matches {
					fmt.Fprintf(tw, "%d\t%s\n", m.ID, termSafe(m.Title))
				}
				return tw.Flush()
			}
			// With no query or filters, find returns the newest public items.
			query := strings.TrimSpace(strings.Join(args, " "))
			if limit < 1 || limit > 1000 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 1000"))
			}
			if page < 1 {
				return usageErr(fmt.Errorf("--page must be 1 or greater"))
			}
			if since != "" {
				if !fsDatePattern.MatchString(since) {
					return usageErr(fmt.Errorf("--since must be a date like 2025-01-01"))
				}
				if _, err := time.Parse("2006-01-02", since); err != nil {
					return usageErr(fmt.Errorf("--since must be a valid calendar date like 2025-01-01"))
				}
			}
			if order != "" && !validFindOrders[order] {
				return usageErr(fmt.Errorf("--order must be one of: published_date, created_date, modified_date, views, shares, downloads, cites"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := findView{Query: query, Since: since, Results: make([]findHit, 0)}
			body := map[string]any{"page": page, "page_size": limit}
			searchFor := query
			if category != "" {
				cats, err := fetchFigshareCategories(ctx, c)
				if err != nil {
					return err
				}
				cat, err := resolveCategory(cats, category)
				if err != nil {
					return usageErr(err)
				}
				view.Category = cat.Title
				catClause := `:category: "` + strings.ReplaceAll(cat.Title, `"`, ``) + `"`
				if searchFor != "" {
					// Figshare only applies the category operator as a filter when the
					// free text is joined with AND; plain concatenation is ignored.
					catClause += " AND (" + searchFor + ")"
				}
				searchFor = catClause
			}
			if itemType != "" {
				it, err := resolveItemType(ctx, c, itemType)
				if err != nil {
					return err
				}
				view.ItemType = it.Name
				body["item_type"] = it.ID
			}
			if searchFor != "" {
				body["search_for"] = searchFor
			}
			if since != "" {
				body["published_since"] = since
			}
			if order != "" {
				body["order"] = order
			}
			data, _, err := c.PostQueryWithParams(ctx, "/articles/search", nil, body)
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			var raw []struct {
				ID              int64  `json:"id"`
				Title           string `json:"title"`
				DOI             string `json:"doi"`
				DefinedTypeName string `json:"defined_type_name"`
				PublishedDate   string `json:"published_date"`
				URLPublicHTML   string `json:"url_public_html"`
			}
			if err := json.Unmarshal(data, &raw); err != nil {
				return fmt.Errorf("parsing search results: %w", err)
			}
			seen := map[int64]bool{}
			for _, r := range raw {
				// Figshare search can return the same article twice in one page.
				if seen[r.ID] {
					continue
				}
				seen[r.ID] = true
				view.Results = append(view.Results, findHit{
					ID: r.ID, Title: cleanFigshareText(r.Title), DOI: r.DOI,
					ItemType: r.DefinedTypeName, PublishedDate: r.PublishedDate, URL: r.URLPublicHTML,
				})
			}
			view.Count = len(view.Results)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if view.Count == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No matching public items found.")
				return nil
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tTYPE\tPUBLISHED\tTITLE")
			for _, h := range view.Results {
				pub := h.PublishedDate
				if len(pub) > 10 {
					pub = pub[:10]
				}
				fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n", h.ID, termSafe(h.ItemType), termSafe(pub), termSafe(truncateRunes(h.Title, 90)))
			}
			return tw.Flush()
		},
	}
	cmd.Flags().StringVar(&category, "category", "", "Category title from Figshare's taxonomy (e.g. \"Soil sciences\")")
	cmd.Flags().StringVar(&itemType, "item-type", "", "Item type name or id (dataset, figure, preprint, software, ...)")
	cmd.Flags().StringVar(&since, "since", "", "Only items published after this date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&order, "order", "", "Sort field: published_date, created_date, modified_date, views, shares, downloads, cites")
	cmd.Flags().IntVar(&limit, "limit", 20, "Results per page (1-1000)")
	cmd.Flags().IntVar(&page, "page", 1, "Result page number")
	cmd.Flags().StringVar(&listCategories, "list-categories", "", "List taxonomy categories whose title contains this text, then exit")
	return cmd
}

func fetchFigshareCategories(ctx context.Context, c *client.Client) ([]fsCategoryNode, error) {
	data, err := c.Get(ctx, "/categories", nil)
	if err != nil {
		return nil, classifyAPIErrorOnly(err)
	}
	var cats []fsCategoryNode
	if err := json.Unmarshal(data, &cats); err != nil {
		return nil, fmt.Errorf("parsing categories: %w", err)
	}
	return cats, nil
}

// matchCategories returns categories whose title contains text (case-insensitive), deduped by title.
func matchCategories(cats []fsCategoryNode, text string) []fsCategoryNode {
	needle := strings.ToLower(strings.TrimSpace(text))
	out := make([]fsCategoryNode, 0)
	seen := map[string]bool{}
	for _, c := range cats {
		t := strings.ToLower(c.Title)
		if strings.Contains(t, needle) && !seen[t] {
			seen[t] = true
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}

// resolveCategory resolves a category by id, exact title, or unique substring.
func resolveCategory(cats []fsCategoryNode, name string) (fsCategoryNode, error) {
	if id, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil {
		for _, c := range cats {
			if c.ID == id {
				return c, nil
			}
		}
		return fsCategoryNode{}, fmt.Errorf("no category with id %d", id)
	}
	for _, c := range cats {
		if strings.EqualFold(c.Title, strings.TrimSpace(name)) {
			return c, nil
		}
	}
	m := matchCategories(cats, name)
	switch len(m) {
	case 0:
		return fsCategoryNode{}, fmt.Errorf("no category matches %q; try find --list-categories <text>", name)
	case 1:
		return m[0], nil
	}
	names := make([]string, 0, 5)
	for i, c := range m {
		if i == 5 {
			names = append(names, fmt.Sprintf("... %d more", len(m)-5))
			break
		}
		names = append(names, c.Title)
	}
	return fsCategoryNode{}, fmt.Errorf("category %q is ambiguous: %s", name, strings.Join(names, "; "))
}

func resolveItemType(ctx context.Context, c *client.Client, name string) (fsItemType, error) {
	data, err := c.Get(ctx, "/item_types", nil)
	if err != nil {
		return fsItemType{}, classifyAPIErrorOnly(err)
	}
	var types []fsItemType
	if err := json.Unmarshal(data, &types); err != nil {
		return fsItemType{}, fmt.Errorf("parsing item types: %w", err)
	}
	return matchItemType(types, name)
}

func matchItemType(types []fsItemType, name string) (fsItemType, error) {
	n := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "_", " ")
	n = strings.TrimSuffix(n, "s")
	id, idErr := strconv.ParseInt(n, 10, 64)
	names := make([]string, 0, len(types))
	for _, t := range types {
		if idErr == nil && t.ID == id {
			return t, nil
		}
		for _, cand := range []string{t.Name, t.StringID, t.URLName} {
			c := strings.ToLower(strings.ReplaceAll(cand, "_", " "))
			if c == n || strings.TrimSuffix(c, "s") == n || strings.ReplaceAll(c, " ", "") == strings.ReplaceAll(n, " ", "") {
				return t, nil
			}
		}
		names = append(names, t.Name)
	}
	return fsItemType{}, usageErr(fmt.Errorf("unknown item type %q; valid: %s", name, strings.Join(names, ", ")))
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

var validFindOrders = map[string]bool{
	"published_date": true, "created_date": true, "modified_date": true,
	"views": true, "shares": true, "downloads": true, "cites": true,
}
