// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/internal/cliutil"
)

type gapRow struct {
	Article      string   `json:"article"`
	Views        int64    `json:"views"`
	Edits        int64    `json:"edits"`
	ViewsPerEdit *float64 `json:"views_per_edit"`
}

type gapResult struct {
	Project  string   `json:"project"`
	Start    string   `json:"start"`
	End      string   `json:"end"`
	Articles []gapRow `json:"articles"`
}

// rankGaps orders by views per edit, highest first; articles with zero edits
// rank above all others, ordered by views.
func rankGaps(rows []gapRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if (a.Edits == 0) != (b.Edits == 0) {
			return a.Edits == 0
		}
		if a.Edits == 0 {
			return a.Views > b.Views
		}
		return *a.ViewsPerEdit > *b.ViewsPerEdit
	})
}

func newNovelAttentionGapCmd(flags *rootFlags) *cobra.Command {
	var w windowFlags
	cmd := &cobra.Command{
		Use:         "attention-gap <article> [article...]",
		Short:       "Rank articles by views per edit to find popular pages that get little editing",
		Long:        "For each article, totals human pageviews and edits (all editor types) over the window, one request at a time. Edit data loads monthly, so the window is cut at the end of the last complete month, then ranks by views per edit. Pages with zero edits rank first.",
		Example:     "  wikimedia-pageviews-pp-cli attention-gap Albert_Einstein Marie_Curie --days 90 --agent",
		Args:        cobra.RangeArgs(1, 10),
		Annotations: map[string]string{"pp:happy-args": "article=Albert_Einstein;--days=60", "mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			start, end, err := resolveWindow(w.days, w.start, w.end)
			if err != nil {
				return usageErr(err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "attention-gap")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Edits load monthly, so both totals stop at the last complete month;
			// otherwise recent pageviews would be divided by missing edits.
			if cut := lastCompleteMonthEnd(time.Now().UTC()); end.After(cut) {
				end = cut
				if !start.Before(end) {
					return usageErr(fmt.Errorf("edit data is only loaded through %s; use an earlier --start or a longer --days", cut.Format("2006-01-02")))
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "note: window ends %s, the last month with loaded edit data\n", cut.Format("2006-01-02"))
			}
			res := gapResult{Project: w.project, Start: start.Format("2006-01-02"), End: end.Format("2006-01-02")}
			for _, a := range args {
				title := normalizeTitle(a)
				s, err := fetchArticleDaily(cmd.Context(), c, w.project, title, w.access, w.agent, start, end)
				if err != nil {
					return fmt.Errorf("%s: %w", title, err)
				}
				row := gapRow{Article: title, Views: computeStats(s).Total}
				path := "/metrics/edits/per-page/" + cliutil.EscapePathParam(w.project) + "/" + cliutil.EscapePathParam(title) + "/all-editor-types/daily/" + start.Format(aqsDay) + "/" + end.AddDate(0, 0, 1).Format(aqsDay)
				raw, err := c.Get(cmd.Context(), path, nil)
				if err != nil && !isNotFound(err) {
					return fmt.Errorf("%s edits: %w", title, err)
				}
				if err == nil {
					var resp struct {
						Items []struct {
							Results []struct {
								Edits int64 `json:"edits"`
							} `json:"results"`
						} `json:"items"`
					}
					if jerr := json.Unmarshal(raw, &resp); jerr != nil {
						return fmt.Errorf("parsing edits response: %w", jerr)
					}
					for _, it := range resp.Items {
						for _, r := range it.Results {
							row.Edits += r.Edits
						}
					}
				}
				if row.Views == 0 && row.Edits == 0 {
					fmt.Fprintf(cmd.ErrOrStderr(), "note: skipped %q: no pageviews or edits in this window (titles are case-sensitive)\n", title)
					continue
				}
				if row.Edits > 0 {
					v := round2(float64(row.Views) / float64(row.Edits))
					row.ViewsPerEdit = &v
				}
				res.Articles = append(res.Articles, row)
			}
			if len(res.Articles) == 0 {
				return notFoundErr(fmt.Errorf("no pageviews or edits for any article on %s between %s and %s (titles are case-sensitive; use underscores)", w.project, res.Start, res.End))
			}
			rankGaps(res.Articles)
			var rows [][]string
			for _, r := range res.Articles {
				vpe := "no edits"
				if r.ViewsPerEdit != nil {
					vpe = fmt.Sprintf("%.1f", *r.ViewsPerEdit)
				}
				rows = append(rows, []string{r.Article, i64(r.Views), i64(r.Edits), vpe})
			}
			return emit(cmd, flags, res, []string{"ARTICLE", "VIEWS", "EDITS", "VIEWS/EDIT"}, rows)
		},
	}
	cmd.Flags().StringVar(&w.project, "project", "en.wikipedia", "Wikimedia project domain, e.g. en.wikipedia or de.wikipedia")
	cmd.Flags().StringVar(&w.access, "access", "all-access", "Access method: all-access, desktop, mobile-app, mobile-web")
	cmd.Flags().StringVar(&w.agent, "agent-type", "user", "Agent type: user (humans), all-agents, spider, automated")
	cmd.Flags().IntVar(&w.days, "days", 90, "Number of days ending at --end (default end is two days ago, the latest reliably loaded day)")
	cmd.Flags().StringVar(&w.start, "start", "", "First day (YYYY-MM-DD); overrides --days")
	cmd.Flags().StringVar(&w.end, "end", "", "Last day (YYYY-MM-DD); default two days ago")
	return cmd
}
