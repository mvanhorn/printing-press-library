// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/mvanhorn/printing-press-library/library/other/figshare/internal/cliutil"

	"github.com/spf13/cobra"
)

type manifestRow struct {
	ArticleID    int64  `json:"article_id"`
	ArticleTitle string `json:"article_title"`
	FileID       int64  `json:"file_id"`
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	MD5          string `json:"md5"`
	Mimetype     string `json:"mimetype"`
	DownloadURL  string `json:"download_url"`
}

type manifestView struct {
	Target          string           `json:"target"`
	TargetID        int64            `json:"target_id"`
	ArticlesScanned int              `json:"articles_scanned"`
	Truncated       bool             `json:"truncated"`
	FileCount       int              `json:"file_count"`
	TotalBytes      int64            `json:"total_bytes"`
	Files           []manifestRow    `json:"files"`
	FetchFailures   []fsFetchFailure `json:"fetch_failures,omitempty"`
	Note            string           `json:"note,omitempty"`
}

func newNovelManifestCmd(flags *rootFlags) *cobra.Command {
	var version, maxArticles int
	var sortBy string
	cmd := &cobra.Command{
		Use:   "manifest [article|collection|project] [id]",
		Short: "Every file in an article, collection or project with size, md5 and totals in one table.",
		Long: strings.Trim(`
Use this command for file inventories across an article, collection or project.
Do NOT use this command to compare versions; use 'diff-versions' instead.

Lists every public file (name, size, md5, mimetype, download URL) with per-file
rows and grand totals. File contents are never downloaded. With --csv the output
is one CSV row per file. A bare id is treated as an article.`, "\n"),
		Example: strings.Trim(`
  figshare-pp-cli manifest article 33458047
  figshare-pp-cli manifest collection 8887841 --csv
  figshare-pp-cli manifest project 285754 --sort size --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "kind=article;id=33458047",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "manifest")
			}
			kind, rawID, err := parseTargetArgs(args)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			if sortBy != "name" && sortBy != "size" && sortBy != "article" {
				return usageErr(fmt.Errorf("--sort must be one of: article, name, size"))
			}
			if maxArticles <= 0 {
				return usageErr(fmt.Errorf("--max-articles must be positive"))
			}
			if version < 0 {
				return usageErr(fmt.Errorf("--version must be positive"))
			}
			if version != 0 && kind != "article" {
				return usageErr(fmt.Errorf("--version applies only to a single article"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			var targetID int64
			if kind == "article" {
				ref, rerr := resolveFigshareRef(ctx, c, rawID)
				if rerr != nil {
					return rerr
				}
				targetID = ref.ArticleID
				if version == 0 {
					version = ref.Version
				}
			} else if targetID, err = parsePositiveID(rawID, kind+" id"); err != nil {
				return usageErr(err)
			}
			if cliutil.IsDogfoodEnv() && maxArticles > 10 {
				maxArticles = 10
			}
			articles, truncated, err := listFigshareContainer(ctx, c, kind, targetID, maxArticles)
			if err != nil {
				return err
			}
			if kind == "article" && len(articles) == 1 {
				// The single-article path has no container listing to supply a title.
				art, aerr := fetchFigshareArticle(ctx, c, targetID, version)
				if aerr != nil {
					return aerr
				}
				articles[0].Title = art.Title
			}
			view := manifestView{Target: kind, TargetID: targetID, Truncated: truncated, Files: make([]manifestRow, 0)}
			for _, a := range articles {
				files, ferr := fetchFigshareFiles(ctx, c, a.ID, version)
				if ferr != nil {
					if kind == "article" {
						return ferr
					}
					view.FetchFailures = append(view.FetchFailures, fsFetchFailure{ArticleID: a.ID, Error: ferr.Error()})
					continue
				}
				view.ArticlesScanned++
				for _, f := range files {
					view.Files = append(view.Files, manifestRow{
						ArticleID: a.ID, ArticleTitle: a.Title, FileID: f.ID, Name: f.Name,
						Size: f.Size, MD5: f.MD5(), Mimetype: f.Mimetype, DownloadURL: f.DownloadURL,
					})
					view.TotalBytes += f.Size
				}
			}
			if len(articles) > 0 && view.ArticlesScanned == 0 {
				return apiErr(fmt.Errorf("all %d article file lists failed: %s", len(articles), view.FetchFailures[0].Error))
			}
			view.FileCount = len(view.Files)
			switch sortBy {
			case "name":
				sort.SliceStable(view.Files, func(i, j int) bool { return view.Files[i].Name < view.Files[j].Name })
			case "size":
				sort.SliceStable(view.Files, func(i, j int) bool { return view.Files[i].Size > view.Files[j].Size })
			}
			if truncated {
				view.Note = fmt.Sprintf("stopped after %d articles; raise --max-articles to include the rest", maxArticles)
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", view.Note)
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d article file lists failed; totals cover the remaining %d articles\n",
					len(view.FetchFailures), len(articles), view.ArticlesScanned)
			}
			if flags.csv {
				return printJSONFiltered(cmd.OutOrStdout(), view.Files, flags)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			out := cmd.OutOrStdout()
			if len(view.Files) == 0 {
				fmt.Fprintf(out, "No public files found for %s %d.\n", kind, targetID)
				if view.Note != "" {
					fmt.Fprintln(out, view.Note)
				}
				return nil
			}
			tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "ARTICLE\tNAME\tSIZE\tMD5")
			for _, r := range view.Files {
				fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n", r.ArticleID, termSafe(r.Name), humanBytes(r.Size), termSafe(r.MD5))
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			fmt.Fprintf(out, "\n%d files across %d articles, %s total\n", view.FileCount, view.ArticlesScanned, humanBytes(view.TotalBytes))
			if view.Note != "" {
				fmt.Fprintln(out, view.Note)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&version, "version", 0, "Article version (single-article targets only; default latest)")
	cmd.Flags().IntVar(&maxArticles, "max-articles", 200, "Maximum container articles to scan")
	cmd.Flags().StringVar(&sortBy, "sort", "article", "Row order: article, name, or size (largest first)")
	return cmd
}
