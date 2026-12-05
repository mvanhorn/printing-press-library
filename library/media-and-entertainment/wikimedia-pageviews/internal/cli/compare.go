// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

type compareRow struct {
	Article string `json:"article"`
	seriesStats
	SharePct float64 `json:"share_pct"`
	NoData   bool    `json:"no_data,omitempty"`
}

type compareResult struct {
	Project  string       `json:"project"`
	Start    string       `json:"start"`
	End      string       `json:"end"`
	Articles []compareRow `json:"articles"`
}

func newNovelCompareCmd(flags *rootFlags) *cobra.Command {
	var w windowFlags
	cmd := &cobra.Command{
		Use:   "compare <article> <article> [article...]",
		Short: "Compare pageview totals, averages, and peaks for several articles over one window",
		Long: "Fetches each article's daily series one request at a time (AQS throttles bursts), counts omitted days as zero, and ranks the articles by total views.\n\n" +
			"Use this command for several articles side by side. Do NOT use this command for one article's stats and change vs the prior window; use 'summary' instead.",
		Example:     "  wikimedia-pageviews-pp-cli compare Albert_Einstein Marie_Curie Isaac_Newton --days 30",
		Args:        cobra.RangeArgs(2, 10),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			start, end, err := resolveWindow(w.days, w.start, w.end)
			if err != nil {
				return usageErr(err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "compare")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			res := compareResult{Project: w.project, Start: start.Format("2006-01-02"), End: end.Format("2006-01-02")}
			var grand int64
			seen := map[string]bool{}
			for _, a := range args {
				title := normalizeTitle(a)
				if seen[title] {
					continue
				}
				seen[title] = true
				s, found, err := fetchArticleDailyFound(cmd.Context(), c, w.project, title, w.access, w.agent, start, end)
				if err != nil {
					return fmt.Errorf("%s: %w", title, err)
				}
				st := computeStats(s)
				grand += st.Total
				res.Articles = append(res.Articles, compareRow{Article: title, seriesStats: st, NoData: !found})
				if !found {
					fmt.Fprintf(cmd.ErrOrStderr(), "note: no pageviews for %q in this window (titles are case-sensitive)\n", title)
				}
			}
			for i := range res.Articles {
				if grand > 0 {
					res.Articles[i].SharePct = round2(float64(res.Articles[i].Total) / float64(grand) * 100)
				}
			}
			sort.SliceStable(res.Articles, func(i, j int) bool { return res.Articles[i].Total > res.Articles[j].Total })
			var rows [][]string
			for _, r := range res.Articles {
				rows = append(rows, []string{r.Article, i64(r.Total), fmt.Sprintf("%.1f", r.DailyAvg), r.PeakDate, i64(r.PeakViews), fmt.Sprintf("%.1f%%", r.SharePct)})
			}
			return emit(cmd, flags, res, []string{"ARTICLE", "TOTAL", "AVG/DAY", "PEAK_DATE", "PEAK", "SHARE"}, rows)
		},
	}
	cmd.Flags().StringVar(&w.project, "project", "en.wikipedia", "Wikimedia project domain, e.g. en.wikipedia or de.wikipedia")
	cmd.Flags().StringVar(&w.access, "access", "all-access", "Access method: all-access, desktop, mobile-app, mobile-web")
	cmd.Flags().StringVar(&w.agent, "agent-type", "user", "Agent type: user (humans), all-agents, spider, automated")
	cmd.Flags().IntVar(&w.days, "days", 30, "Number of days ending at --end (default end is two days ago, the latest reliably loaded day)")
	cmd.Flags().StringVar(&w.start, "start", "", "First day (YYYY-MM-DD); overrides --days")
	cmd.Flags().StringVar(&w.end, "end", "", "Last day (YYYY-MM-DD); default two days ago")
	return cmd
}
