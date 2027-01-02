// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

type citation struct {
	Ref          string `json:"ref"`
	ObjectNumber string `json:"object_number"`
	Style        string `json:"style"`
	Citation     string `json:"citation"`
}

func citeMaker(s ObjectSummary) string {
	if s.Maker == "" {
		return "Unknown maker"
	}
	return s.Maker
}

func permalink(s ObjectSummary) string {
	return firstNonEmpty(s.PID, s.WebURL)
}

func formatCitation(s ObjectSummary, style string) string {
	medium := citationMedium(s.Materials)
	date := firstNonEmpty(s.Date, "n.d.")
	switch style {
	case "mla":
		parts := []string{citeMaker(s) + ".", s.Title + ".", date + "."}
		if medium != "" {
			r, size := utf8.DecodeRuneInString(medium)
			parts = append(parts, string(unicode.ToUpper(r))+medium[size:]+".")
		}
		parts = append(parts, "Rijksmuseum, Amsterdam,", s.ObjectNumber+".", permalink(s)+".")
		return strings.Join(parts, " ")
	case "bibtex":
		key := strings.ToLower(safeFileName(firstNonEmpty(s.ObjectNumber, s.ID)))
		year := ""
		if s.YearStart != 0 {
			year = fmt.Sprint(s.YearStart)
		}
		esc := bibtexEscape
		note := "Rijksmuseum, Amsterdam, " + esc(s.ObjectNumber)
		if medium != "" {
			note = esc(medium) + ". " + note
		}
		return fmt.Sprintf("@misc{rijksmuseum_%s,\n  author = {%s},\n  title = {%s},\n  year = {%s},\n  note = {%s},\n  howpublished = {\\url{%s}}\n}",
			strings.ReplaceAll(key, ".", "_"), esc(citeMaker(s)), esc(s.Title), year, note, permalink(s))
	default: // chicago
		parts := []string{citeMaker(s) + ",", s.Title + ",", date + ","}
		if medium != "" {
			parts = append(parts, medium+",")
		}
		if len(s.Dimensions) > 0 {
			parts = append(parts, strings.Join(s.Dimensions[:min(2, len(s.Dimensions))], " x ")+",")
		}
		parts = append(parts, "Rijksmuseum, Amsterdam,", s.ObjectNumber+",", permalink(s)+".")
		return strings.Join(parts, " ")
	}
}

func newNovelObjectCiteCmd(flags *rootFlags) *cobra.Command {
	var style string
	cmd := &cobra.Command{
		Use:   "cite [object-number-or-id...]",
		Short: "Print a Chicago, MLA, or BibTeX citation for any object with maker, title, date, medium, and permalink",
		Example: strings.Trim(`
  rijksmuseum-pp-cli object cite SK-C-5 --style chicago
  rijksmuseum-pp-cli object cite SK-C-5 SK-A-2344 --style bibtex`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "ref=SK-C-5;--style=chicago"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one object number or ID is required, e.g. SK-C-5"))
			}
			if style != "chicago" && style != "mla" && style != "bibtex" {
				return usageErr(fmt.Errorf("--style must be chicago, mla, or bibtex"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "object cite")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			out := make([]citation, 0, len(args))
			for _, ref := range args {
				id, err := resolveObjectRef(ctx, c, ref)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				s, err := fetchObject(ctx, c, id)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				out = append(out, citation{Ref: ref, ObjectNumber: s.ObjectNumber, Style: style, Citation: formatCitation(s, style)})
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}
			for i, ct := range out {
				if i > 0 {
					fmt.Fprintln(cmd.OutOrStdout())
				}
				fmt.Fprintln(cmd.OutOrStdout(), ct.Citation)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&style, "style", "chicago", "Citation style: chicago, mla, or bibtex")
	return cmd
}

// bibtexEscaper escapes the characters LaTeX treats specially in BibTeX text fields.
var bibtexEscaper = strings.NewReplacer(
	"\\", "\\textbackslash{}",
	"{", "\\{", "}", "\\}",
	"&", "\\&", "%", "\\%", "$", "\\$", "#", "\\#", "_", "\\_",
	"~", "\\textasciitilde{}", "^", "\\textasciicircum{}",
)

func bibtexEscape(v string) string { return bibtexEscaper.Replace(v) }
