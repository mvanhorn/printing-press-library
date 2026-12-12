// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type citeEntry struct {
	ArticleID int64  `json:"article_id"`
	DOI       string `json:"doi"`
	Format    string `json:"format"`
	Citation  string `json:"citation"`
}

func newNovelCiteCmd(flags *rootFlags) *cobra.Command {
	var format string
	cmd := &cobra.Command{
		Use:   "cite [doi-or-article-id...]",
		Short: "BibTeX, RIS, APA or CSL-JSON citations for one or many articles or DOIs.",
		Long: strings.Trim(`
Build citations from Figshare article metadata (authors, title, year, DOI,
version, item type). Accepts article ids, Figshare DOIs, other DOIs that resolve
to a Figshare record, and figshare.com URLs. Formats: bibtex (default), ris, apa,
csl-json. Formatting is local; no citation service is called.`, "\n"),
		Example: strings.Trim(`
  figshare-pp-cli cite 33458047 --format bibtex
  figshare-pp-cli cite 10.6084/m9.figshare.33458047.v1 35232034 --format apa
  figshare-pp-cli cite 33458047 --format csl-json --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "ref=33458047",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cite")
			}
			format = strings.ToLower(strings.TrimSpace(format))
			switch format {
			case "bibtex", "ris", "apa", "csl-json":
			default:
				return usageErr(fmt.Errorf("--format must be one of: bibtex, ris, apa, csl-json"))
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one DOI or article id is required"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			entries := make([]citeEntry, 0, len(args))
			for _, raw := range args {
				ref, err := resolveFigshareRef(ctx, c, raw)
				if err != nil {
					return err
				}
				art, err := fetchFigshareArticle(ctx, c, ref.ArticleID, ref.Version)
				if err != nil {
					return err
				}
				text, err := formatCitation(art, format)
				if err != nil {
					return err
				}
				entries = append(entries, citeEntry{ArticleID: art.ID, DOI: art.DOI, Format: format, Citation: text})
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), entries, flags)
			}
			for i, e := range entries {
				if i > 0 {
					fmt.Fprintln(cmd.OutOrStdout())
				}
				fmt.Fprintln(cmd.OutOrStdout(), termSafeBlock(e.Citation))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "bibtex", "Citation format: bibtex, ris, apa, csl-json")
	return cmd
}

// termSafeBlock keeps newlines but strips other control characters.
func termSafeBlock(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = termSafe(l)
	}
	return strings.Join(lines, "\n")
}

func citationYear(a fsArticle) string {
	if len(a.PublishedDate) >= 4 {
		return a.PublishedDate[:4]
	}
	return "n.d."
}

type citedAuthor struct {
	family string
	given  string
}

func splitAuthorName(full string) (family, given string) {
	full = strings.TrimSpace(full)
	if i := strings.LastIndex(full, " "); i > 0 {
		return full[i+1:], full[:i]
	}
	return full, ""
}

// resolveAuthorName prefers Figshare's structured first_name/last_name fields
// (preserving multi-word family names like "van Beethoven"), collapsing
// whitespace to prevent line injection and falling back to splitting full_name
// only when structured fields are missing.
func resolveAuthorName(au fsAuthor) (family, given string) {
	first := strings.Join(strings.Fields(au.FirstName), " ")
	last := strings.Join(strings.Fields(au.LastName), " ")
	full := strings.Join(strings.Fields(au.FullName), " ")
	if last != "" {
		if first != "" {
			return last, first
		}
		if strings.HasSuffix(full, " "+last) {
			return last, strings.TrimSpace(strings.TrimSuffix(full, last))
		}
		return last, ""
	}
	if full != "" {
		return splitAuthorName(full)
	}
	if first != "" {
		return splitAuthorName(first)
	}
	return "", ""
}

func bibtexEscape(s string) string {
	r := strings.NewReplacer(`\`, `\textbackslash{}`, "{", `\{`, "}", `\}`, "&", `\&`, "%", `\%`, "$", `\$`, "#", `\#`, "_", `\_`)
	return r.Replace(s)
}

// formatCitation renders one article citation. Pure function for testing.
func formatCitation(a fsArticle, format string) (string, error) {
	authors := make([]citedAuthor, 0, len(a.Authors))
	for _, au := range a.Authors {
		fam, giv := resolveAuthorName(au)
		if fam != "" {
			authors = append(authors, citedAuthor{family: fam, given: giv})
		}
	}
	year := citationYear(a)
	itemType := a.DefinedTypeName
	if itemType == "" {
		itemType = "dataset"
	}
	title := strings.Join(strings.Fields(a.Title), " ")
	switch format {
	case "bibtex":
		bibAuthors := make([]string, 0, len(authors))
		for _, au := range authors {
			if au.given != "" {
				bibAuthors = append(bibAuthors, bibtexEscape(au.family)+", "+bibtexEscape(au.given))
			} else {
				bibAuthors = append(bibAuthors, bibtexEscape(au.family))
			}
		}
		var b strings.Builder
		fmt.Fprintf(&b, "@misc{figshare_%d_v%d,\n", a.ID, a.Version)
		if len(bibAuthors) > 0 {
			fmt.Fprintf(&b, "  author = {%s},\n", strings.Join(bibAuthors, " and "))
		}
		fmt.Fprintf(&b, "  title = {{%s}},\n", bibtexEscape(title))
		fmt.Fprintf(&b, "  year = {%s},\n", year)
		fmt.Fprintf(&b, "  publisher = {figshare},\n")
		fmt.Fprintf(&b, "  howpublished = {%s},\n", bibtexEscape(itemType))
		if a.Version > 0 {
			fmt.Fprintf(&b, "  version = {%d},\n", a.Version)
		}
		if a.DOI != "" {
			fmt.Fprintf(&b, "  doi = {%s},\n", bibtexEscape(a.DOI))
			fmt.Fprintf(&b, "  url = {https://doi.org/%s}\n", bibtexEscape(a.DOI))
		} else {
			fmt.Fprintf(&b, "  url = {%s}\n", bibtexEscape(strings.Join(strings.Fields(a.PageURL()), "")))
		}
		b.WriteString("}")
		return b.String(), nil
	case "ris":
		var b strings.Builder
		risType := "DATA"
		switch strings.ToLower(itemType) {
		case "figure", "media":
			risType = "FIGURE"
		case "software":
			risType = "COMP"
		case "thesis":
			risType = "THES"
		case "preprint", "journal contribution":
			risType = "JOUR"
		}
		fmt.Fprintf(&b, "TY  - %s\n", risType)
		for _, au := range authors {
			if au.given != "" {
				fmt.Fprintf(&b, "AU  - %s, %s\n", au.family, au.given)
			} else {
				fmt.Fprintf(&b, "AU  - %s\n", au.family)
			}
		}
		fmt.Fprintf(&b, "TI  - %s\n", title)
		fmt.Fprintf(&b, "PY  - %s\n", year)
		fmt.Fprintf(&b, "PB  - figshare\n")
		if a.DOI != "" {
			fmt.Fprintf(&b, "DO  - %s\n", a.DOI)
			fmt.Fprintf(&b, "UR  - https://doi.org/%s\n", a.DOI)
		}
		b.WriteString("ER  - ")
		return b.String(), nil
	case "apa":
		apaAuthors := make([]string, 0, len(authors))
		for _, au := range authors {
			initials := make([]string, 0)
			for _, part := range strings.Fields(au.given) {
				r := []rune(part)
				initials = append(initials, strings.ToUpper(string(r[0]))+".")
			}
			if len(initials) > 0 {
				apaAuthors = append(apaAuthors, au.family+", "+strings.Join(initials, " "))
			} else {
				apaAuthors = append(apaAuthors, au.family)
			}
		}
		typeLabel := apaTypeLabel(itemType)
		apaTitle := strings.TrimRight(title, ". ")
		var s string
		switch len(apaAuthors) {
		case 0:
			// APA with no author: the title moves to the author position.
			s = fmt.Sprintf("%s [%s]. (%s). figshare.", apaTitle, typeLabel, year)
		case 1:
			s = fmt.Sprintf("%s (%s). %s [%s]. figshare.", apaAuthors[0], year, apaTitle, typeLabel)
		default:
			authorText := strings.Join(apaAuthors[:len(apaAuthors)-1], ", ") + ", & " + apaAuthors[len(apaAuthors)-1]
			s = fmt.Sprintf("%s (%s). %s [%s]. figshare.", authorText, year, apaTitle, typeLabel)
		}
		if a.DOI != "" {
			s += " https://doi.org/" + a.DOI
		}
		return s, nil
	case "csl-json":
		type cslName struct {
			Family string `json:"family"`
			Given  string `json:"given,omitempty"`
		}
		names := make([]cslName, 0, len(authors))
		for _, au := range authors {
			names = append(names, cslName{Family: au.family, Given: au.given})
		}
		cslType := "dataset"
		switch strings.ToLower(itemType) {
		case "figure", "media":
			cslType = "figure"
		case "software":
			cslType = "software"
		case "thesis":
			cslType = "thesis"
		case "preprint", "journal contribution":
			cslType = "article"
		}
		item := map[string]any{
			"id":        fmt.Sprintf("figshare_%d_v%d", a.ID, a.Version),
			"type":      cslType,
			"title":     title,
			"author":    names,
			"publisher": "figshare",
			"URL":       a.PageURL(),
			"version":   fmt.Sprintf("%d", a.Version),
		}
		if a.DOI != "" {
			item["DOI"] = a.DOI
		}
		if y, err := strconv.Atoi(year); err == nil {
			item["issued"] = map[string]any{"date-parts": [][]int{{y}}}
		}
		out, err := json.MarshalIndent(item, "", "  ")
		if err != nil {
			return "", err
		}
		return string(out), nil
	}
	return "", fmt.Errorf("unsupported citation format %q", format)
}

// apaTypeLabel maps a Figshare item type to the APA 7 bracketed description.
func apaTypeLabel(itemType string) string {
	if strings.EqualFold(itemType, "dataset") {
		return "Data set"
	}
	r := []rune(itemType)
	if len(r) == 0 {
		return "Data set"
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}
