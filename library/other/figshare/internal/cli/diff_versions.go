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

type fileChange struct {
	Name     string `json:"name"`
	FromMD5  string `json:"from_md5,omitempty"`
	ToMD5    string `json:"to_md5,omitempty"`
	FromSize *int64 `json:"from_size,omitempty"`
	ToSize   *int64 `json:"to_size,omitempty"`
}

type fieldChange struct {
	Field string `json:"field"`
	From  any    `json:"from"`
	To    any    `json:"to"`
}

type diffVersionsView struct {
	ArticleID     int64         `json:"article_id"`
	FromVersion   int           `json:"from_version"`
	ToVersion     int           `json:"to_version"`
	Identical     bool          `json:"identical"`
	FilesAdded    []fileChange  `json:"files_added"`
	FilesRemoved  []fileChange  `json:"files_removed"`
	FilesChanged  []fileChange  `json:"files_changed"`
	FilesSame     int           `json:"files_unchanged"`
	FieldsChanged []fieldChange `json:"fields_changed"`
}

func newNovelDiffVersionsCmd(flags *rootFlags) *cobra.Command {
	var from, to int
	cmd := &cobra.Command{
		Use:   "diff-versions [article-id-or-doi]",
		Short: "See which files and metadata changed between two versions of an article.",
		Long: strings.Trim(`
Use this command to see what changed between two versions of one article.
Do NOT use this command for a file inventory; use 'manifest' instead.

Files are matched by name and compared by md5 and size. Metadata fields compared:
title, description, license, authors, categories, tags, item type. Defaults to the
first version against the latest version.`, "\n"),
		Example: strings.Trim(`
  figshare-pp-cli diff-versions 33458047
  figshare-pp-cli diff-versions 33458047 --from 1 --to 3 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "article=33458047",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "diff-versions")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("exactly one article id or DOI is required"))
			}
			if from < 0 || to < 0 {
				return usageErr(fmt.Errorf("--from and --to must be positive version numbers"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ref, err := resolveFigshareRef(ctx, c, args[0])
			if err != nil {
				return err
			}
			data, err := c.Get(ctx, fmt.Sprintf("/articles/%d/versions", ref.ArticleID), nil)
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			var versions []struct {
				Version int `json:"version"`
			}
			if err := json.Unmarshal(data, &versions); err != nil {
				return fmt.Errorf("parsing versions: %w", err)
			}
			if len(versions) == 0 {
				return notFoundErr(fmt.Errorf("article %d has no public versions", ref.ArticleID))
			}
			minV, maxV := versions[0].Version, versions[0].Version
			known := map[int]bool{}
			for _, v := range versions {
				known[v.Version] = true
				if v.Version < minV {
					minV = v.Version
				}
				if v.Version > maxV {
					maxV = v.Version
				}
			}
			if from == 0 {
				from = minV
			}
			if to == 0 {
				to = maxV
			}
			for _, v := range []int{from, to} {
				if !known[v] {
					return usageErr(fmt.Errorf("article %d has no version %d (available: %d-%d)", ref.ArticleID, v, minV, maxV))
				}
			}
			a, err := fetchFigshareArticle(ctx, c, ref.ArticleID, from)
			if err != nil {
				return err
			}
			b, err := fetchFigshareArticle(ctx, c, ref.ArticleID, to)
			if err != nil {
				return err
			}
			af, err := fetchFigshareFiles(ctx, c, ref.ArticleID, from)
			if err != nil {
				return err
			}
			bf, err := fetchFigshareFiles(ctx, c, ref.ArticleID, to)
			if err != nil {
				return err
			}
			view := diffArticleVersions(a, b, af, bf)
			view.ArticleID = ref.ArticleID
			view.FromVersion, view.ToVersion = from, to
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Article %d: v%d -> v%d\n", view.ArticleID, from, to)
			if view.Identical {
				fmt.Fprintln(out, "No file or metadata changes.")
				return nil
			}
			for _, f := range view.FilesAdded {
				fmt.Fprintf(out, "  + %s (%s)\n", termSafe(f.Name), humanBytes(derefInt64(f.ToSize)))
			}
			for _, f := range view.FilesRemoved {
				fmt.Fprintf(out, "  - %s (%s)\n", termSafe(f.Name), humanBytes(derefInt64(f.FromSize)))
			}
			for _, f := range view.FilesChanged {
				fmt.Fprintf(out, "  ~ %s md5 %s -> %s\n", termSafe(f.Name), termSafe(f.FromMD5), termSafe(f.ToMD5))
			}
			fmt.Fprintf(out, "  %d files unchanged\n", view.FilesSame)
			for _, fc := range view.FieldsChanged {
				fmt.Fprintf(out, "  field %s changed\n", fc.Field)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&from, "from", 0, "Older version number (default: first version)")
	cmd.Flags().IntVar(&to, "to", 0, "Newer version number (default: latest version)")
	return cmd
}

// diffArticleVersions compares two version snapshots. Pure function for testing.
func diffArticleVersions(a, b fsArticle, af, bf []fsFile) diffVersionsView {
	view := diffVersionsView{
		FilesAdded: make([]fileChange, 0), FilesRemoved: make([]fileChange, 0),
		FilesChanged: make([]fileChange, 0), FieldsChanged: make([]fieldChange, 0),
	}
	old := map[string]fsFile{}
	for _, f := range af {
		old[f.Name] = f
	}
	seen := map[string]bool{}
	for _, f := range bf {
		seen[f.Name] = true
		prev, ok := old[f.Name]
		switch {
		case !ok:
			view.FilesAdded = append(view.FilesAdded, fileChange{Name: f.Name, ToMD5: f.MD5(), ToSize: int64Ptr(f.Size)})
		case prev.MD5() != f.MD5() || prev.Size != f.Size:
			view.FilesChanged = append(view.FilesChanged, fileChange{Name: f.Name, FromMD5: prev.MD5(), ToMD5: f.MD5(), FromSize: int64Ptr(prev.Size), ToSize: int64Ptr(f.Size)})
		default:
			view.FilesSame++
		}
	}
	for _, f := range af {
		if !seen[f.Name] {
			view.FilesRemoved = append(view.FilesRemoved, fileChange{Name: f.Name, FromMD5: f.MD5(), FromSize: int64Ptr(f.Size)})
		}
	}
	sort.Slice(view.FilesAdded, func(i, j int) bool { return view.FilesAdded[i].Name < view.FilesAdded[j].Name })
	sort.Slice(view.FilesRemoved, func(i, j int) bool { return view.FilesRemoved[i].Name < view.FilesRemoved[j].Name })
	sort.Slice(view.FilesChanged, func(i, j int) bool { return view.FilesChanged[i].Name < view.FilesChanged[j].Name })

	addField := func(name string, x, y any) {
		xj, _ := json.Marshal(x)
		yj, _ := json.Marshal(y)
		if string(xj) != string(yj) {
			view.FieldsChanged = append(view.FieldsChanged, fieldChange{Field: name, From: x, To: y})
		}
	}
	authorNames := func(as []fsAuthor) []string {
		out := make([]string, 0, len(as))
		for _, x := range as {
			out = append(out, x.DisplayName())
		}
		return out
	}
	catNames := func(cs []fsCategory) []string {
		out := make([]string, 0, len(cs))
		for _, x := range cs {
			out = append(out, x.Title)
		}
		sort.Strings(out)
		return out
	}
	sortedTags := func(ts []string) []string {
		out := append([]string{}, ts...)
		sort.Strings(out)
		return out
	}
	addField("title", a.Title, b.Title)
	addField("description", a.Description, b.Description)
	addField("license", a.LicenseName(), b.LicenseName())
	addField("item_type", a.DefinedTypeName, b.DefinedTypeName)
	addField("authors", authorNames(a.Authors), authorNames(b.Authors))
	addField("categories", catNames(a.Categories), catNames(b.Categories))
	addField("tags", sortedTags(a.Tags), sortedTags(b.Tags))
	view.Identical = len(view.FilesAdded) == 0 && len(view.FilesRemoved) == 0 &&
		len(view.FilesChanged) == 0 && len(view.FieldsChanged) == 0
	return view
}

func int64Ptr(v int64) *int64 { return &v }

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
