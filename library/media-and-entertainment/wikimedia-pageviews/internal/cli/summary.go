// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

type summaryResult struct {
	Article string `json:"article"`
	Project string `json:"project"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Agent   string `json:"agent_type"`
	Access  string `json:"access"`
	seriesStats
	PriorTotal *int64   `json:"prior_total,omitempty"`
	ChangePct  *float64 `json:"change_pct,omitempty"`
}

func newNovelSummaryCmd(flags *rootFlags) *cobra.Command {
	var w windowFlags
	var noPrior bool
	cmd := &cobra.Command{
		Use:   "summary <article>",
		Short: "Total, daily average, median, peak day, and change vs the previous window for one article",
		Long: "Headline pageview stats for one article over a window, with days the API omits counted as zero.\n\n" +
			"Use this command for one article's headline stats over a window. Do NOT use this command for several articles side by side; use 'compare' instead. Do NOT use it to find unusual days; use 'spikes' instead.",
		Example:     "  wikimedia-pageviews-pp-cli summary Albert_Einstein --days 30 --agent",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"pp:happy-args": "article=Albert_Einstein;--days=14", "mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			start, end, err := resolveWindow(w.days, w.start, w.end)
			if err != nil {
				return usageErr(err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "summary")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			series, found, err := fetchArticleDailyFound(cmd.Context(), c, w.project, args[0], w.access, w.agent, start, end)
			if err != nil {
				return err
			}
			if !found {
				return errNoArticleData(normalizeTitle(args[0]), w.project, start, end)
			}
			res := summaryResult{Article: normalizeTitle(args[0]), Project: w.project, Start: start.Format("2006-01-02"), End: end.Format("2006-01-02"), Agent: w.agent, Access: w.access, seriesStats: computeStats(series)}
			if !noPrior {
				span := len(series)
				pEnd := start.AddDate(0, 0, -1)
				pStart := pEnd.AddDate(0, 0, -(span - 1))
				prior, err := fetchArticleDaily(cmd.Context(), c, w.project, args[0], w.access, w.agent, pStart, pEnd)
				if err != nil {
					return err
				}
				pt := computeStats(prior).Total
				res.PriorTotal = &pt
				res.ChangePct = pctChange(res.Total, pt)
			}
			priorCell := "skipped"
			if res.PriorTotal != nil {
				priorCell = i64(*res.PriorTotal)
			}
			rows := [][]string{
				{"article", res.Article}, {"window", res.Start + " to " + res.End}, {"total", i64(res.Total)},
				{"daily_avg", fmt.Sprintf("%.2f", res.DailyAvg)}, {"median", fmt.Sprintf("%.1f", res.Median)},
				{"peak", res.PeakDate + " (" + i64(res.PeakViews) + ")"}, {"zero_days", fmt.Sprintf("%d", res.ZeroDays)},
				{"prior_total", priorCell}, {"change", fmtPct(res.ChangePct)},
			}
			return emit(cmd, flags, res, []string{"FIELD", "VALUE"}, rows)
		},
	}
	cmd.Flags().StringVar(&w.project, "project", "en.wikipedia", "Wikimedia project domain, e.g. en.wikipedia or de.wikipedia")
	cmd.Flags().StringVar(&w.access, "access", "all-access", "Access method: all-access, desktop, mobile-app, mobile-web")
	cmd.Flags().StringVar(&w.agent, "agent-type", "user", "Agent type: user (humans), all-agents, spider, automated")
	cmd.Flags().IntVar(&w.days, "days", 30, "Number of days ending at --end (default end is two days ago, the latest reliably loaded day)")
	cmd.Flags().StringVar(&w.start, "start", "", "First day (YYYY-MM-DD); overrides --days")
	cmd.Flags().StringVar(&w.end, "end", "", "Last day (YYYY-MM-DD); default two days ago")
	cmd.Flags().BoolVar(&noPrior, "no-prior", false, "Skip the previous-window comparison (one request instead of two)")
	return cmd
}
