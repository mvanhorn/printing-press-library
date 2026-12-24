// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

type spike struct {
	Date       string  `json:"date"`
	Views      int64   `json:"views"`
	Baseline   float64 `json:"baseline_median"`
	Multiplier float64 `json:"multiplier"`
}

type spikesResult struct {
	Article   string  `json:"article"`
	Project   string  `json:"project"`
	Start     string  `json:"start"`
	End       string  `json:"end"`
	Threshold float64 `json:"threshold"`
	Window    int     `json:"baseline_days"`
	Spikes    []spike `json:"spikes"`
}

// findSpikes flags days whose views are at least threshold x the median of
// the preceding window days. Days under minViews are ignored, so a quiet
// article's first few views are not a "spike"; a zero baseline counts as 1.
func findSpikes(s []dayPoint, window int, threshold float64, minViews int64) []spike {
	out := []spike{}
	for i := window; i < len(s); i++ {
		vals := make([]float64, 0, window)
		for _, p := range s[i-window : i] {
			vals = append(vals, float64(p.Views))
		}
		base := median(vals)
		v := s[i].Views
		if v < minViews {
			continue
		}
		if base < 1 {
			base = 1 // AQS omits zero days, so a quiet article has a zero median
		}
		mult := float64(v) / base
		if mult >= threshold {
			out = append(out, spike{Date: s[i].Date, Views: v, Baseline: base, Multiplier: round2(mult)})
		}
	}
	return out
}

func newNovelSpikesCmd(flags *rootFlags) *cobra.Command {
	var w windowFlags
	var threshold float64
	var window int
	var minViews int64
	cmd := &cobra.Command{
		Use:   "spikes <article>",
		Short: "Days where an article's views jumped well above its trailing median",
		Long: "Flags each day whose views are at least --threshold times the median of the previous --baseline-days days (missing days count as zero).\n\n" +
			"Use this command to find unusual days for an article. Do NOT use this command for totals or averages; use 'summary' instead.",
		Example:     "  wikimedia-pageviews-pp-cli spikes Albert_Einstein --days 90 --threshold 3 --agent",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"pp:happy-args": "article=Albert_Einstein;--days=60", "mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if threshold <= 1 {
				return usageErr(fmt.Errorf("--threshold must be greater than 1"))
			}
			if window < 3 {
				return usageErr(fmt.Errorf("--baseline-days must be at least 3"))
			}
			start, end, err := resolveWindow(w.days, w.start, w.end)
			if err != nil {
				return usageErr(err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "spikes")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Fetch the baseline window before start so the first day can be scored.
			series, found, err := fetchArticleDailyFound(cmd.Context(), c, w.project, args[0], w.access, w.agent, start.AddDate(0, 0, -window), end)
			if err != nil {
				return err
			}
			if !found {
				return errNoArticleData(normalizeTitle(args[0]), w.project, start, end)
			}
			res := spikesResult{Article: normalizeTitle(args[0]), Project: w.project, Start: start.Format("2006-01-02"), End: end.Format("2006-01-02"), Threshold: threshold, Window: window, Spikes: findSpikes(series, window, threshold, minViews)}
			var rows [][]string
			for _, s := range res.Spikes {
				rows = append(rows, []string{s.Date, i64(s.Views), fmt.Sprintf("%.1f", s.Baseline), fmt.Sprintf("%.2fx", s.Multiplier)})
			}
			if humanTableOutput(cmd, flags) && len(rows) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No spikes >= %.1fx in %s to %s.\n", threshold, res.Start, res.End)
				return nil
			}
			return emit(cmd, flags, res, []string{"DATE", "VIEWS", "BASELINE", "MULTIPLIER"}, rows)
		},
	}
	cmd.Flags().StringVar(&w.project, "project", "en.wikipedia", "Wikimedia project domain, e.g. en.wikipedia or de.wikipedia")
	cmd.Flags().StringVar(&w.access, "access", "all-access", "Access method: all-access, desktop, mobile-app, mobile-web")
	cmd.Flags().StringVar(&w.agent, "agent-type", "user", "Agent type: user (humans), all-agents, spider, automated")
	cmd.Flags().IntVar(&w.days, "days", 90, "Number of days ending at --end (default end is two days ago, the latest reliably loaded day)")
	cmd.Flags().StringVar(&w.start, "start", "", "First day (YYYY-MM-DD); overrides --days")
	cmd.Flags().StringVar(&w.end, "end", "", "Last day (YYYY-MM-DD); default two days ago")
	cmd.Flags().Float64Var(&threshold, "threshold", 3, "Minimum multiple of the trailing median that counts as a spike")
	cmd.Flags().IntVar(&window, "baseline-days", 14, "Trailing days used for the median baseline")
	cmd.Flags().Int64Var(&minViews, "min-views", 100, "Ignore days with fewer views than this")
	return cmd
}
