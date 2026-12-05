// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/mvanhorn/printing-press-library/library/other/figshare/internal/cliutil"

	"github.com/spf13/cobra"
)

type reuseRow struct {
	ArticleID      int64    `json:"article_id"`
	Title          string   `json:"title"`
	License        string   `json:"license"`
	IsEmbargoed    bool     `json:"is_embargoed"`
	EmbargoDate    string   `json:"embargo_date,omitempty"`
	IsConfidential bool     `json:"is_confidential"`
	OK             bool     `json:"ok"`
	Problems       []string `json:"problems"`
}

type reuseView struct {
	Target          string           `json:"target"`
	TargetID        int64            `json:"target_id"`
	Allowed         []string         `json:"allowed_licenses"`
	ArticlesChecked int              `json:"articles_checked"`
	Violations      int              `json:"violations"`
	Truncated       bool             `json:"truncated"`
	Complete        bool             `json:"complete"`
	Items           []reuseRow       `json:"items"`
	FetchFailures   []fsFetchFailure `json:"fetch_failures,omitempty"`
}

var errReuseViolations = errors.New("reuse policy violations found")

// licenseAliases maps common spellings to Figshare license names.
var licenseAliases = map[string]string{
	"cc-by": "cc by 4.0", "cc by": "cc by 4.0", "ccby": "cc by 4.0", "cc-by-4.0": "cc by 4.0",
	"cc0": "cc0", "cc-0": "cc0", "public domain": "cc0",
	"apache": "apache 2.0", "apache-2.0": "apache 2.0", "mit": "mit", "gpl": "gpl",
}

func normalizeLicense(s string) string {
	n := strings.ToLower(strings.TrimSpace(s))
	if a, ok := licenseAliases[n]; ok {
		return a
	}
	return n
}

func newNovelReuseCheckCmd(flags *rootFlags) *cobra.Command {
	var require string
	var maxArticles int
	var fail bool
	cmd := &cobra.Command{
		Use:   "reuse-check [article|collection|project] [id]",
		Short: "Audit licenses, embargoes and confidentiality across a collection or project; exits 6 on violations with --fail.",
		Long: strings.Trim(`
Use this command to check licenses and access restrictions across items.
Do NOT use this command for file sizes; use 'manifest' instead.

For every article in the target, reports the license, embargo and confidentiality
flags. An item is flagged when it is embargoed or confidential, or when --require
is set and its license is not in the allowlist. Items whose license Figshare's
public API does not return are reported as "unknown" and fail an allowlist.
Exit code is 0 unless --fail is set, in which case any flagged item, any item
that could not be checked, or an audit cut short by --max-articles (complete:
false) exits 6.`, "\n"),
		Example: strings.Trim(`
  figshare-pp-cli reuse-check article 33458047
  figshare-pp-cli reuse-check collection 8887841 --require "CC BY 4.0,CC0" --agent
  figshare-pp-cli reuse-check project 285754 --require cc-by --fail`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:data-source":      "live",
			"pp:happy-args":       "kind=article;id=33458047",
			"pp:typed-exit-codes": "0,6",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "reuse-check")
			}
			kind, rawID, err := parseTargetArgs(args)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			if maxArticles <= 0 {
				return usageErr(fmt.Errorf("--max-articles must be positive"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			var targetID int64
			version := 0
			if kind == "article" {
				ref, rerr := resolveFigshareRef(ctx, c, rawID)
				if rerr != nil {
					return rerr
				}
				targetID, version = ref.ArticleID, ref.Version
			} else if targetID, err = parsePositiveID(rawID, kind+" id"); err != nil {
				return usageErr(err)
			}
			allowed := map[string]bool{}
			view := reuseView{Target: kind, TargetID: targetID, Allowed: make([]string, 0), Items: make([]reuseRow, 0)}
			for _, l := range strings.Split(require, ",") {
				if strings.TrimSpace(l) == "" {
					continue
				}
				allowed[normalizeLicense(l)] = true
				view.Allowed = append(view.Allowed, strings.TrimSpace(l))
			}
			if cliutil.IsDogfoodEnv() && maxArticles > 10 {
				maxArticles = 10
			}
			articles, truncated, err := listFigshareContainer(ctx, c, kind, targetID, maxArticles)
			if err != nil {
				return err
			}
			view.Truncated = truncated
			for _, a := range articles {
				art, ferr := fetchFigshareArticle(ctx, c, a.ID, version)
				if ferr != nil {
					if kind == "article" {
						return ferr
					}
					view.FetchFailures = append(view.FetchFailures, fsFetchFailure{ArticleID: a.ID, Error: ferr.Error()})
					continue
				}
				row := evaluateReuse(art, allowed)
				view.Items = append(view.Items, row)
				view.ArticlesChecked++
				if !row.OK {
					view.Violations++
				}
			}
			view.Complete = !view.Truncated && len(view.FetchFailures) == 0
			if view.Truncated {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: audit incomplete: stopped after %d articles; raise --max-articles to check the rest\n", maxArticles)
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d article lookups failed; checked the remaining %d\n",
					len(view.FetchFailures), len(articles), view.ArticlesChecked)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
				fmt.Fprintln(tw, "OK\tARTICLE\tLICENSE\tPROBLEMS\tTITLE")
				for _, r := range view.Items {
					mark := "yes"
					if !r.OK {
						mark = "NO"
					}
					fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\n", mark, r.ArticleID, termSafe(r.License),
						termSafe(strings.Join(r.Problems, "; ")), termSafe(truncateRunes(r.Title, 60)))
				}
				_ = tw.Flush()
				fmt.Fprintf(cmd.OutOrStdout(), "\n%d of %d items flagged\n", view.Violations, view.ArticlesChecked)
				if view.Truncated {
					fmt.Fprintf(cmd.OutOrStdout(), "Audit incomplete: stopped after %d articles (raise --max-articles)\n", maxArticles)
				}
				if len(view.FetchFailures) > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "%d items could not be checked (see fetch_failures in --json)\n", len(view.FetchFailures))
				}
			} else if err := printJSONFiltered(cmd.OutOrStdout(), view, flags); err != nil {
				return err
			}
			if len(articles) > 0 && view.ArticlesChecked == 0 {
				return apiErr(fmt.Errorf("all %d article lookups failed: %s", len(articles), view.FetchFailures[0].Error))
			}
			if fail && reuseGateFails(view) {
				return &cliError{code: 6, err: errReuseViolations}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&require, "require", "", "Comma-separated allowed licenses (e.g. \"CC BY 4.0,CC0\" or cc-by,cc0)")
	cmd.Flags().IntVar(&maxArticles, "max-articles", 200, "Maximum container articles to check")
	cmd.Flags().BoolVar(&fail, "fail", false, "Exit 6 when any item is flagged, could not be checked, or the audit stopped at --max-articles")
	return cmd
}

// evaluateReuse applies the reuse policy to one article. Pure function for testing.
func evaluateReuse(a fsArticle, allowed map[string]bool) reuseRow {
	row := reuseRow{
		ArticleID: a.ID, Title: a.Title, License: a.LicenseName(),
		IsEmbargoed: a.IsEmbargoed, EmbargoDate: a.EmbargoDate, IsConfidential: a.IsConfidential,
		Problems: make([]string, 0),
	}
	if row.License == "" {
		row.License = "unknown"
	}
	if a.IsEmbargoed {
		p := "embargoed"
		if a.EmbargoDate != "" {
			p += " until " + a.EmbargoDate
		}
		row.Problems = append(row.Problems, p)
	}
	if a.IsConfidential {
		row.Problems = append(row.Problems, "confidential")
	}
	if len(allowed) > 0 && !allowed[normalizeLicense(row.License)] {
		row.Problems = append(row.Problems, "license "+row.License+" not in allowlist")
	}
	row.OK = len(row.Problems) == 0
	return row
}

// reuseGateFails reports whether --fail must exit non-zero: any flagged item, any
// item that could not be checked, or an audit cut short by --max-articles.
func reuseGateFails(v reuseView) bool {
	return v.Violations > 0 || len(v.FetchFailures) > 0 || !v.Complete
}
