// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type citation struct {
	Num      int    `json:"num"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Date     string `json:"date"`
	Alt      string `json:"alt"`
	Format   string `json:"format"`
	Citation string `json:"citation"`
	Source   string `json:"source"`
}

var citeFormats = []string{"md", "slack", "plain", "html", "bibtex"}

// formatCitation renders one comic in the requested format.
func formatCitation(rec comicRec, format string) string {
	title := rec.SafeTitle
	if title == "" {
		title = rec.Title
	}
	switch format {
	case "md":
		s := fmt.Sprintf("[xkcd #%d: %s](%s)", rec.Num, title, rec.URL)
		if rec.Alt != "" {
			s += "\n> " + strings.ReplaceAll(rec.Alt, "\n", "\n> ")
		}
		return s
	case "slack":
		s := fmt.Sprintf("<%s|xkcd #%d: %s>", rec.URL, rec.Num, title)
		if rec.Alt != "" {
			s += "\n> " + strings.ReplaceAll(rec.Alt, "\n", "\n> ")
		}
		return s
	case "html":
		s := fmt.Sprintf(`<a href="%s">xkcd #%d: %s</a>`, html.EscapeString(rec.URL), rec.Num, html.EscapeString(title))
		if rec.Alt != "" {
			s += "\n<blockquote>" + html.EscapeString(rec.Alt) + "</blockquote>"
		}
		return s
	case "bibtex":
		year, month := rec.Year, rec.Month
		return fmt.Sprintf("@misc{xkcd%d,\n  author = {Randall Munroe},\n  title = {%s},\n  howpublished = {\\url{%s}},\n  year = {%s},\n  month = {%s},\n  note = {xkcd \\#%d}\n}",
			rec.Num, bibtexEscape(title), rec.URL, year, month, rec.Num)
	default: // plain
		s := fmt.Sprintf("xkcd #%d: %s (%s) %s", rec.Num, title, rec.Date, rec.URL)
		if rec.Alt != "" {
			s += "\nAlt text: " + rec.Alt
		}
		return s
	}
}

func bibtexEscape(s string) string {
	r := strings.NewReplacer(`\`, `\textbackslash{}`, "{", `\{`, "}", `\}`, "&", `\&`, "%", `\%`, "$", `\$`, "#", `\#`, "_", `\_`)
	return r.Replace(s)
}

func newNovelCiteCmd(flags *rootFlags) *cobra.Command {
	var format string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "cite [num...]",
		Short: "Ready-to-paste citations for one or more comics in Markdown, Slack, plain text, HTML or BibTeX.",
		Long: strings.Trim(`
Print a citation for each comic number: linked title, permalink, date and the
alt text as a quote. Reads the local archive first and fetches live for any
comic not synced yet.

Use this command to produce a formatted citation for known comic numbers.
Do NOT use it to inspect raw comic fields; use 'comics get' instead.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli cite 927 --format md
  xkcd-pp-cli cite 327 936 --format slack --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "num=927;--format=md"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "format xkcd citations")
			}
			format = strings.ToLower(strings.TrimSpace(format))
			valid := false
			for _, f := range citeFormats {
				if f == format {
					valid = true
				}
			}
			if !valid {
				return usageErr(fmt.Errorf("--format must be one of %s, got %q", strings.Join(citeFormats, ", "), format))
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one comic number is required, e.g. xkcd-pp-cli cite 927"))
			}
			nums := make([]int, 0, len(args))
			for _, a := range args {
				n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(a), "#"))
				if err != nil || n <= 0 {
					return usageErr(fmt.Errorf("comic number must be a positive integer, got %q", a))
				}
				nums = append(nums, n)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			local := map[int]comicRec{}
			if flags.dataSource != "live" {
				db, err := openXkcdStoreIfExists(ctx, xkcdDBPath(dbPath))
				if err != nil {
					return err
				}
				if db != nil {
					for _, n := range nums {
						rec, ok, err := getLocalComic(ctx, db, n)
						if err != nil {
							_ = db.Close()
							return err
						}
						if ok {
							local[n] = rec
						}
					}
					_ = db.Close()
				}
			}
			out := make([]citation, 0, len(nums))
			missing := make([]int, 0)
			for _, n := range nums {
				rec, ok := local[n]
				source := "local"
				if !ok {
					if flags.dataSource == "local" {
						missing = append(missing, n)
						continue
					}
					c, err := flags.newClient()
					if err != nil {
						return err
					}
					fetched, found, err := fetchComic(ctx, c, n)
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					if !found {
						missing = append(missing, n)
						continue
					}
					rec, source = fetched, "live"
				}
				out = append(out, citation{Num: rec.Num, Title: rec.Title, URL: rec.URL, Date: rec.Date, Alt: rec.Alt, Format: format, Citation: formatCitation(rec, format), Source: source})
			}
			if len(missing) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: no comic found for %v\n", missing)
			}
			if len(out) == 0 {
				return notFoundErr(fmt.Errorf("no comics found for %v", missing))
			}
			// An explicit --format asks for paste-ready text, so print it even
			// when piped (cite 927 --format md | pbcopy). --json/--agent and the
			// other machine flags still get the JSON envelope.
			pasteReady := cmd.Flags().Changed("format") && !wantsMachineOutput(flags)
			if !pasteReady && !wantsHumanTable(cmd.OutOrStdout(), flags) {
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
	cmd.Flags().StringVar(&format, "format", "md", "Citation format: md, slack, plain, html, bibtex")
	cmd.Flags().StringVar(&dbPath, "db", "", "Local archive path (default: the CLI data dir)")
	return cmd
}
