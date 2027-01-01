// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// refPattern matches xkcd.com/NNN, xkcd #NNN, xkcd NNN and xkcd:NNN.
var refPattern = regexp.MustCompile(`(?i)(?:xkcd\.com/(\d{1,5})\b|\bxkcd\s*[#:]?\s*(\d{1,5})\b)`)

// claimPattern captures a title written right after a reference:
// "Title", (Title) or “Title” after an optional ':' or '-', or an unquoted
// Title-Cased phrase after ':' that ends the clause, so "xkcd 927: It
// explains why" and "(see also 1000)" are not treated as claimed titles.
var claimPattern = regexp.MustCompile(`^\s*(?:[:\-–—]\s*)?(?:"([^"\n]{1,80})"|“([^”\n]{1,80})”|\(([^)a-z\n][^)\n]{0,79})\)|:\s*((?:[A-Z0-9][\w'’&-]*)(?:\s+(?:[A-Z0-9][\w'’&-]*|of|the|a|an|and|in|on|to|for|with|vs))*)\s*(?:[.;,!?)]|\n|$))`)

type refFinding struct {
	Ref          string `json:"ref"`
	Num          int    `json:"num"`
	Line         int    `json:"line"`
	Status       string `json:"status"`
	Title        string `json:"title,omitempty"`
	URL          string `json:"url,omitempty"`
	ClaimedTitle string `json:"claimed_title,omitempty"`
	TitleMatches *bool  `json:"title_matches,omitempty"`
	Source       string `json:"source,omitempty"`
}

type rawRef struct {
	text    string
	num     int
	line    int
	claimed string
}

// extractRefs finds xkcd references (and an optional claimed title) in text.
func extractRefs(text string) []rawRef {
	out := make([]rawRef, 0)
	for _, m := range refPattern.FindAllStringSubmatchIndex(text, -1) {
		numStr := ""
		if m[2] >= 0 {
			numStr = text[m[2]:m[3]]
		} else if m[4] >= 0 {
			numStr = text[m[4]:m[5]]
		}
		n, err := strconv.Atoi(numStr)
		if err != nil {
			continue
		}
		r := rawRef{text: text[m[0]:m[1]], num: n, line: strings.Count(text[:m[0]], "\n") + 1}
		rest := text[m[1]:]
		if cm := claimPattern.FindStringSubmatch(rest); cm != nil {
			for _, g := range cm[1:] {
				if strings.TrimSpace(g) != "" {
					r.claimed = strings.Trim(strings.TrimSpace(g), `"“”' `)
					break
				}
			}
		}
		out = append(out, r)
	}
	return out
}

var titleNormRe = regexp.MustCompile(`[^a-z0-9]+`)

func normTitle(s string) string {
	return strings.Trim(titleNormRe.ReplaceAllString(strings.ToLower(s), " "), " ")
}

func newNovelRefsCmd(flags *rootFlags) *cobra.Command {
	var claim bool
	var text string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "refs [file|-]",
		Short: "Find xkcd references in text and check each number exists and, with --claim, that the nearby title matches.",
		Long: strings.Trim(`
Scan text for xkcd references (xkcd.com/927, xkcd #927, xkcd 927) and
check each one: out_of_range (above the current comic or 0), missing (#404,
which does not exist), or ok with the real title and permalink. --claim also
compares a title written right after the reference ("Title", (Title) or
: Title) with the real one. Reads a file, stdin ("-"), or --text.

Numbers are checked against the local archive first; anything not synced is
fetched live.`, "\n"),
		Example: strings.Trim(`
  xkcd-pp-cli refs notes.md --claim
  xkcd-pp-cli refs --text 'see xkcd 927 ("Standards") and xkcd.com/99999' --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "--text=see xkcd 927 (Standards);--claim"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "check xkcd references")
			}
			input := text
			if input == "" {
				if len(args) == 0 {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("give a file, '-' for stdin, or --text"))
				}
				var data []byte
				var err error
				if args[0] == "-" {
					data, err = io.ReadAll(io.LimitReader(cmd.InOrStdin(), 10<<20))
				} else {
					var f *os.File
					f, err = os.Open(args[0])
					if err == nil {
						data, err = io.ReadAll(io.LimitReader(f, 10<<20))
						_ = f.Close()
					}
				}
				if err != nil {
					return usageErr(fmt.Errorf("reading %s: %w", args[0], err))
				}
				input = string(data)
			}
			raw := extractRefs(input)
			findings := make([]refFinding, 0, len(raw))
			if len(raw) == 0 {
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), findings, flags)
				}
				fmt.Fprintln(cmd.OutOrStdout(), "No xkcd references found.")
				return nil
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			// Resolve each distinct number: local first, then live.
			distinct := map[int]bool{}
			for _, r := range raw {
				distinct[r.num] = true
			}
			nums := make([]int, 0, len(distinct))
			for n := range distinct {
				nums = append(nums, n)
			}
			sort.Ints(nums)
			resolved := map[int]comicRec{}
			source := map[int]string{}
			maxLocal := 0
			if flags.dataSource != "live" {
				db, err := openXkcdStoreIfExists(ctx, xkcdDBPath(dbPath))
				if err != nil {
					return err
				}
				if db != nil {
					_, maxLocal, err = localComicStats(ctx, db)
					if err == nil {
						for _, n := range nums {
							rec, ok, gerr := getLocalComic(ctx, db, n)
							if gerr != nil {
								err = gerr
								break
							}
							if ok {
								resolved[n], source[n] = rec, "local"
							}
						}
					}
					_ = db.Close()
					if err != nil {
						return err
					}
				}
			}
			latestNum := maxLocal
			liveLatest := false // only a live latest number proves "out of range"
			needLive := false
			for _, n := range nums {
				if _, ok := resolved[n]; !ok && n != xkcdMissingComic && n > 0 {
					needLive = true
				}
			}
			if needLive && flags.dataSource != "local" {
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				latest, ok, err := fetchComic(ctx, c, 0)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if ok {
					latestNum = latest.Num
					liveLatest = true
				}
				fetched := 0
				for _, n := range nums {
					if _, ok := resolved[n]; ok || n == xkcdMissingComic || n <= 0 || n > latestNum {
						continue
					}
					if fetched >= 25 {
						break
					}
					rec, found, err := fetchComic(ctx, c, n)
					fetched++
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					if found {
						resolved[n], source[n] = rec, "live"
					}
				}
			}
			bad := 0
			for _, r := range raw {
				f := refFinding{Ref: r.text, Num: r.num, Line: r.line, ClaimedTitle: r.claimed}
				rec, ok := resolved[r.num]
				switch {
				case ok:
					f.Status, f.Title, f.URL, f.Source = "ok", rec.Title, rec.URL, source[r.num]
					if claim && r.claimed != "" {
						match := normTitle(r.claimed) == normTitle(rec.Title) || normTitle(r.claimed) == normTitle(rec.SafeTitle)
						f.TitleMatches = &match
						if !match {
							f.Status = "title_mismatch"
						}
					}
				case r.num == xkcdMissingComic:
					f.Status = "missing"
				case r.num <= 0 || (liveLatest && r.num > latestNum):
					f.Status = "out_of_range"
				default:
					f.Status = "unverified"
				}
				if !claim {
					f.ClaimedTitle = ""
				}
				if f.Status != "ok" {
					bad++
				}
				findings = append(findings, f)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), findings, flags)
			}
			for _, f := range findings {
				line := fmt.Sprintf("line %d  %-14s %s", f.Line, f.Status, f.Ref)
				if f.Title != "" {
					line += fmt.Sprintf("  -> #%d %s", f.Num, f.Title)
				}
				if f.Status == "title_mismatch" {
					line += fmt.Sprintf(" (text says %q)", f.ClaimedTitle)
				}
				fmt.Fprintln(cmd.OutOrStdout(), line)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%d reference(s), %d need attention\n", len(findings), bad)
			return nil
		},
	}
	cmd.Flags().BoolVar(&claim, "claim", false, "Also check a title written right after each reference")
	cmd.Flags().StringVar(&text, "text", "", "Text to scan instead of a file")
	cmd.Flags().StringVar(&dbPath, "db", "", "Local archive path (default: the CLI data dir)")
	return cmd
}
