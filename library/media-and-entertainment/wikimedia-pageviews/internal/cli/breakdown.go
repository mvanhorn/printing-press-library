// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

type splitRow struct {
	Dimension string  `json:"dimension"`
	Value     string  `json:"value"`
	Views     int64   `json:"views"`
	SharePct  float64 `json:"share_pct"`
}

type breakdownResult struct {
	Article    string     `json:"article"`
	Project    string     `json:"project"`
	Start      string     `json:"start"`
	End        string     `json:"end"`
	Splits     []splitRow `json:"splits"`
	BotSuspect bool       `json:"bot_suspect"`
	BotReasons []string   `json:"bot_reasons"`
}

// botSignals applies two Pageviews-tool style heuristics: a high automated
// share, or human traffic that is almost entirely desktop (real readers are
// mostly mobile on large wikis).
func botSignals(automatedPct, mobilePct float64, humanViews int64) []string {
	out := []string{}
	if automatedPct >= 20 {
		out = append(out, fmt.Sprintf("automated agents are %.1f%% of views", automatedPct))
	}
	if humanViews >= 1000 && mobilePct < 10 {
		out = append(out, fmt.Sprintf("only %.1f%% of views are mobile", mobilePct))
	}
	return out
}

func newNovelBreakdownCmd(flags *rootFlags) *cobra.Command {
	var w windowFlags
	cmd := &cobra.Command{
		Use:         "breakdown <article>",
		Short:       "Desktop vs mobile and human vs automated shares for an article, with a bot-suspect flag",
		Long:        "Makes six requests one at a time: access splits of human (user-agent) views (desktop, mobile-web, mobile-app) and agent splits of all views (user, spider, automated). Flags likely bot traffic when automated views are 20% or more, or when fewer than 10% of human views are mobile.",
		Example:     "  wikimedia-pageviews-pp-cli breakdown Albert_Einstein --days 30 --agent",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"pp:happy-args": "article=Albert_Einstein;--days=7", "mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			start, end, err := resolveWindow(w.days, w.start, w.end)
			if err != nil {
				return usageErr(err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "breakdown")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			res := breakdownResult{Article: normalizeTitle(args[0]), Project: w.project, Start: start.Format("2006-01-02"), End: end.Format("2006-01-02")}
			totals := map[string]int64{}
			var accessSum, agentSum int64
			for _, acc := range []string{"desktop", "mobile-web", "mobile-app"} {
				s, err := fetchArticleDaily(cmd.Context(), c, w.project, args[0], acc, "user", start, end)
				if err != nil {
					return err
				}
				totals["access:"+acc] = computeStats(s).Total
				accessSum += totals["access:"+acc]
			}
			for _, ag := range []string{"user", "spider", "automated"} {
				s, err := fetchArticleDaily(cmd.Context(), c, w.project, args[0], "all-access", ag, start, end)
				if err != nil {
					return err
				}
				totals["agent:"+ag] = computeStats(s).Total
				agentSum += totals["agent:"+ag]
			}
			if accessSum == 0 && agentSum == 0 {
				return notFoundErr(fmt.Errorf("no pageviews for %q on %s between %s and %s (check the title; use underscores for spaces)", res.Article, w.project, res.Start, res.End))
			}
			share := func(v, sum int64) float64 {
				if sum == 0 {
					return 0
				}
				return round2(float64(v) / float64(sum) * 100)
			}
			for _, acc := range []string{"desktop", "mobile-web", "mobile-app"} {
				res.Splits = append(res.Splits, splitRow{"access", acc, totals["access:"+acc], share(totals["access:"+acc], accessSum)})
			}
			for _, ag := range []string{"user", "spider", "automated"} {
				res.Splits = append(res.Splits, splitRow{"agent", ag, totals["agent:"+ag], share(totals["agent:"+ag], agentSum)})
			}
			mobilePct := share(totals["access:mobile-web"]+totals["access:mobile-app"], accessSum)
			res.BotReasons = botSignals(share(totals["agent:automated"], agentSum), mobilePct, totals["agent:user"])
			res.BotSuspect = len(res.BotReasons) > 0
			var rows [][]string
			for _, r := range res.Splits {
				rows = append(rows, []string{r.Dimension, r.Value, i64(r.Views), fmt.Sprintf("%.1f%%", r.SharePct)})
			}
			if err := emit(cmd, flags, res, []string{"DIMENSION", "VALUE", "VIEWS", "SHARE"}, rows); err != nil {
				return err
			}
			if humanTableOutput(cmd, flags) {
				fmt.Fprintf(cmd.OutOrStdout(), "\nbot_suspect: %v\n", res.BotSuspect)
				for _, r := range res.BotReasons {
					fmt.Fprintf(cmd.OutOrStdout(), "  - %s\n", r)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&w.project, "project", "en.wikipedia", "Wikimedia project domain, e.g. en.wikipedia or de.wikipedia")
	cmd.Flags().IntVar(&w.days, "days", 30, "Number of days ending at --end (default end is two days ago, the latest reliably loaded day)")
	cmd.Flags().StringVar(&w.start, "start", "", "First day (YYYY-MM-DD); overrides --days")
	cmd.Flags().StringVar(&w.end, "end", "", "Last day (YYYY-MM-DD); default two days ago")
	return cmd
}
