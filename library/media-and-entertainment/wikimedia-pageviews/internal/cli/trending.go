// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"time"

	"github.com/spf13/cobra"
)

type mover struct {
	Article   string   `json:"article"`
	Rank      int      `json:"rank"`
	PrevRank  *int     `json:"prev_rank"`
	Views     int64    `json:"views"`
	PrevViews *int64   `json:"prev_views"`
	Delta     int64    `json:"views_delta"`
	DeltaMin  bool     `json:"delta_is_lower_bound,omitempty"`
	ChangePct *float64 `json:"change_pct"`
	New       bool     `json:"new_entry"`
}

type trendingResult struct {
	Project    string   `json:"project"`
	Date       string   `json:"date"`
	Baseline   string   `json:"baseline_date"`
	Movers     []mover  `json:"movers"`
	DroppedOut []string `json:"dropped_out"`
}

// diffTop ranks articles in cur by views gained against prev. Articles absent
// from prev were below the top 1000 there, so their previous views are
// unknown (prev_views null): their delta is measured from the baseline list's
// lowest views and flagged as an upper bound on prior views (lower bound on
// the delta).
func diffTop(cur, prev []topArticle, limit int) ([]mover, []string) {
	prevBy := map[string]topArticle{}
	for _, a := range prev {
		prevBy[a.Article] = a
	}
	var floor int64
	for i, a := range prev {
		if i == 0 || a.Views < floor {
			floor = a.Views
		}
	}
	curSet := map[string]bool{}
	out := []mover{}
	for _, a := range cur {
		curSet[a.Article] = true
		m := mover{Article: a.Article, Rank: a.Rank, Views: a.Views}
		if p, ok := prevBy[a.Article]; ok {
			r := p.Rank
			pv := p.Views
			m.PrevRank, m.PrevViews = &r, &pv
			m.Delta = a.Views - p.Views
			m.ChangePct = pctChange(a.Views, p.Views)
		} else {
			m.New = true
			m.Delta = a.Views - floor
			m.DeltaMin = true
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Delta > out[j].Delta })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	dropped := []string{}
	for _, a := range prev {
		if !curSet[a.Article] && a.Rank <= 100 {
			dropped = append(dropped, a.Article)
		}
	}
	return out, dropped
}

func newNovelTrendingCmd(flags *rootFlags) *cobra.Command {
	var project, date, access string
	var baseline, limit int
	var includeNoise, noSave bool
	cmd := &cobra.Command{
		Use:   "trending",
		Short: "Biggest risers and new entries in a project's daily top list versus a baseline day",
		Long: "Diffs the daily top-1000 list against the list --baseline days earlier, with Main_Page, Special: and other non-article pages removed (English namespace names). dropped_out lists baseline top-100 articles missing from the day's list. Both lists are saved locally for top-history unless --no-save or WIKIMEDIA_PAGEVIEWS_NO_LOCAL_DATA=1 is set.\n\n" +
			"Use this command for today's movers in a project's top list. Do NOT use this command for one article's history in top lists; use 'top-history' instead.",
		Example:     "  wikimedia-pageviews-pp-cli trending --project en.wikipedia --date 2026-12-02 --agent",
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			day := defaultEndDay()
			if date != "" {
				t, err := parseAQSDate(date)
				if err != nil {
					return usageErr(err)
				}
				day = t
			}
			if baseline < 1 {
				return usageErr(fmt.Errorf("--baseline must be at least 1"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "trending")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			base := day.AddDate(0, 0, -baseline)
			cur, ok, err := fetchTop(cmd.Context(), c, project, access, day)
			if err != nil {
				return err
			}
			if !ok {
				return notFoundErr(fmt.Errorf("no top list for %s on %s yet (AQS loads a day's list after it ends; try an earlier --date)", project, day.Format("2006-01-02")))
			}
			prev, ok, err := fetchTop(cmd.Context(), c, project, access, base)
			if err != nil {
				return err
			}
			if !ok {
				return notFoundErr(fmt.Errorf("no top list for %s on %s", project, base.Format("2006-01-02")))
			}
			if shouldSaveTopLists(noSave) {
				if db, err := openTopStore(cmd.Context()); err == nil {
					for _, snap := range []struct {
						d time.Time
						l []topArticle
					}{{day, cur}, {base, prev}} {
						if err := saveTopSnapshot(cmd.Context(), db.DB(), project, access, snap.d, snap.l); err != nil {
							fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not save the %s top list locally: %v\n", snap.d.Format("2006-01-02"), err)
						}
					}
					db.Close()
				} else {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not save top lists locally: %v\n", err)
				}
			}
			movers, dropped := diffTop(filterNoise(cur, includeNoise), filterNoise(prev, includeNoise), limit)
			res := trendingResult{Project: project, Date: day.Format("2006-01-02"), Baseline: base.Format("2006-01-02"), Movers: movers, DroppedOut: dropped}
			var rows [][]string
			for _, m := range movers {
				prevRank := "new"
				if m.PrevRank != nil {
					prevRank = fmt.Sprintf("%d", *m.PrevRank)
				}
				rows = append(rows, []string{m.Article, fmt.Sprintf("%d", m.Rank), prevRank, i64(m.Views), fmt.Sprintf("%+d", m.Delta), fmtPct(m.ChangePct)})
			}
			return emit(cmd, flags, res, []string{"ARTICLE", "RANK", "PREV_RANK", "VIEWS", "DELTA", "CHANGE"}, rows)
		},
	}
	cmd.Flags().StringVar(&project, "project", "en.wikipedia", "Wikimedia project domain")
	cmd.Flags().StringVar(&date, "date", "", "Day to analyze (YYYY-MM-DD); default two days ago")
	cmd.Flags().StringVar(&access, "access", "all-access", "Access method: all-access, desktop, mobile-app, mobile-web")
	cmd.Flags().IntVar(&baseline, "baseline", 1, "Compare against the list this many days earlier")
	cmd.Flags().IntVar(&limit, "limit", 25, "Number of movers to show (0 for all)")
	cmd.Flags().BoolVar(&includeNoise, "include-noise", false, "Keep Main_Page, Special: and other non-article pages")
	cmd.Flags().BoolVar(&noSave, "no-save", false, "Do not save the fetched top lists to the local store")
	return cmd
}
