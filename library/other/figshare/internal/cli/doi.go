// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

type doiView struct {
	Reference     string   `json:"reference"`
	DOI           string   `json:"doi"`
	ArticleID     int64    `json:"article_id"`
	Version       int      `json:"version"`
	Title         string   `json:"title"`
	ItemType      string   `json:"item_type"`
	PublishedDate string   `json:"published_date"`
	License       string   `json:"license"`
	URL           string   `json:"url"`
	Authors       []string `json:"authors"`
	Tags          []string `json:"tags"`
	IsEmbargoed   bool     `json:"is_embargoed"`
	FileCount     int      `json:"file_count"`
	TotalBytes    int64    `json:"total_bytes"`
	Files         []fsFile `json:"files"`
}

func newNovelDoiCmd(flags *rootFlags) *cobra.Command {
	var version int
	cmd := &cobra.Command{
		Use:   "doi [doi-or-article-id]",
		Short: "Turn a DOI into the Figshare record, its license and its files in one call.",
		Long: strings.Trim(`
Resolve a DOI, figshare.com URL or article ID to the public Figshare record and
its file list (name, size, md5, mimetype) in one object.

Figshare DOIs (10.6084/m9.figshare.<id>[.v<n>]) are parsed locally; other DOIs
are looked up through the doi and resource_doi filters. A DOI with a .vN suffix
returns that version; otherwise the latest version is returned. A null license
means Figshare's public API did not return one for the item.`, "\n"),
		Example: strings.Trim(`
  figshare-pp-cli doi 10.6084/m9.figshare.33458047.v1 --agent
  figshare-pp-cli doi 33458047 --version 2
  figshare-pp-cli doi https://doi.org/10.6084/m9.figshare.33458047`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "doi=10.6084/m9.figshare.33458047.v1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "doi")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("exactly one DOI, figshare URL or article id is required"))
			}
			if version < 0 {
				return usageErr(fmt.Errorf("--version must be positive"))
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
			v := ref.Version
			if version > 0 {
				v = version
			}
			art, err := fetchFigshareArticle(ctx, c, ref.ArticleID, v)
			if err != nil {
				return err
			}
			files, err := fetchFigshareFiles(ctx, c, ref.ArticleID, v)
			if err != nil {
				return err
			}
			view := doiView{
				Reference:     args[0],
				DOI:           art.DOI,
				ArticleID:     art.ID,
				Version:       art.Version,
				Title:         art.Title,
				ItemType:      art.DefinedTypeName,
				PublishedDate: art.PublishedDate,
				License:       art.LicenseName(),
				URL:           art.PageURL(),
				Authors:       make([]string, 0, len(art.Authors)),
				Tags:          art.Tags,
				IsEmbargoed:   art.IsEmbargoed,
				FileCount:     len(files),
				Files:         files,
			}
			if view.Tags == nil {
				view.Tags = []string{}
			}
			for _, a := range art.Authors {
				if name := a.DisplayName(); name != "" {
					view.Authors = append(view.Authors, name)
				}
			}
			for _, f := range files {
				view.TotalBytes += f.Size
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s\n", termSafe(view.Title))
			fmt.Fprintf(out, "  DOI:       %s (article %d, v%d)\n", termSafe(view.DOI), view.ArticleID, view.Version)
			fmt.Fprintf(out, "  Type:      %s   Published: %s\n", termSafe(view.ItemType), termSafe(view.PublishedDate))
			lic := view.License
			if lic == "" {
				lic = "(not returned by API)"
			}
			fmt.Fprintf(out, "  License:   %s\n", termSafe(lic))
			fmt.Fprintf(out, "  Authors:   %s\n", termSafe(strings.Join(view.Authors, ", ")))
			fmt.Fprintf(out, "  URL:       %s\n", termSafe(view.URL))
			fmt.Fprintf(out, "  Files:     %d (%s)\n\n", view.FileCount, humanBytes(view.TotalBytes))
			tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tSIZE\tMD5")
			for _, f := range files {
				fmt.Fprintf(tw, "%s\t%s\t%s\n", termSafe(f.Name), humanBytes(f.Size), termSafe(f.MD5()))
			}
			return tw.Flush()
		},
	}
	cmd.Flags().IntVar(&version, "version", 0, "Article version to resolve (default: the DOI's .vN suffix, else latest)")
	return cmd
}

// humanBytes renders a byte count with binary units.
func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
