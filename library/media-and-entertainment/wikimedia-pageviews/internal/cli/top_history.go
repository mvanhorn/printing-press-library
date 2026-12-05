// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// Mixed-mode command (local reads, live --fetch-days): intentionally
// unannotated for pp:data-source; RunE validates --data-source itself.

package cli

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

type topAppearance struct {
	Date  string `json:"date"`
	Rank  int    `json:"rank"`
	Views int64  `json:"views"`
}

type topHistoryResult struct {
	Article       string          `json:"article"`
	Project       string          `json:"project"`
	DaysCovered   int             `json:"days_covered"`
	CoveredFrom   string          `json:"covered_from"`
	CoveredTo     string          `json:"covered_to"`
	DaysInTop     int             `json:"days_in_top"`
	BestRank      *int            `json:"best_rank"`
	FirstSeen     string          `json:"first_seen"`
	LastSeen      string          `json:"last_seen"`
	CurrentStreak int             `json:"current_streak"` // consecutive covered days ending at covered_to
	Appearances   []topAppearance `json:"appearances"`
}

// buildTopHistory summarizes appearances against the days actually saved.
// Coverage gaps are not assumed absent: streak counts back from the most
// recent covered day and stops at the first covered day without the article.
func buildTopHistory(covered []string, apps []topAppearance) topHistoryResult {
	res := topHistoryResult{DaysCovered: len(covered), DaysInTop: len(apps), Appearances: apps}
	if len(covered) > 0 {
		res.CoveredFrom, res.CoveredTo = covered[0], covered[len(covered)-1]
	}
	seen := map[string]bool{}
	for _, a := range apps {
		seen[a.Date] = true
		if res.BestRank == nil || a.Rank < *res.BestRank {
			r := a.Rank
			res.BestRank = &r
		}
	}
	if len(apps) > 0 {
		res.FirstSeen, res.LastSeen = apps[0].Date, apps[len(apps)-1].Date
	}
	// The streak only spans consecutive calendar days ending at the newest
	// covered day; a gap in coverage ends it rather than bridging it.
	for i := len(covered) - 1; i >= 0 && seen[covered[i]]; i-- {
		if i < len(covered)-1 {
			cur, err1 := time.Parse("2006-01-02", covered[i])
			next, err2 := time.Parse("2006-01-02", covered[i+1])
			if err1 != nil || err2 != nil || !next.Equal(cur.AddDate(0, 0, 1)) {
				break
			}
		}
		res.CurrentStreak++
	}
	return res
}

func loadTopHistory(ctx context.Context, db *sql.DB, project, access, article string) ([]string, []topAppearance, error) {
	rows, err := db.QueryContext(ctx, "SELECT day FROM top_snapshot_days WHERE project=? AND access=? ORDER BY day", project, access)
	if err != nil {
		return nil, nil, err
	}
	var covered []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			rows.Close()
			return nil, nil, err
		}
		covered = append(covered, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	rows, err = db.QueryContext(ctx, "SELECT day, rank, views FROM top_snapshots WHERE project=? AND access=? AND article=? ORDER BY day", project, access, article)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	apps := []topAppearance{}
	for rows.Next() {
		var a topAppearance
		if err := rows.Scan(&a.Date, &a.Rank, &a.Views); err != nil {
			return nil, nil, err
		}
		apps = append(apps, a)
	}
	return covered, apps, rows.Err()
}

func newNovelTopHistoryCmd(flags *rootFlags) *cobra.Command {
	var project, access string
	var fetchDays int
	cmd := &cobra.Command{
		Use:   "top-history <article>",
		Short: "Days an article appeared in saved daily top lists, best rank, and current streak",
		Long: "Reads daily top-1000 lists saved locally by 'trending' or by --fetch-days, and reports only against the days actually saved (days_covered). --fetch-days N downloads any of the last N days not saved yet, one request at a time.\n\n" +
			"Use this command for one article's record in saved top lists. Do NOT use this command for today's movers; use 'trending' instead.",
		Example:     "  wikimedia-pageviews-pp-cli top-history Albert_Einstein --project en.wikipedia --fetch-days 7 --agent",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"pp:happy-args": "article=Albert_Einstein;--fetch-days=2", "mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if fetchDays < 0 || fetchDays > 90 {
				return usageErr(fmt.Errorf("--fetch-days must be between 0 and 90"))
			}
			if err := topHistorySourceErr(flags.dataSource, cmd.Flags().Changed("data-source"), fetchDays); err != nil {
				return usageErr(err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "top-history")
			}
			article := normalizeTitle(args[0])
			db, err := openTopStore(cmd.Context())
			if err != nil {
				return fmt.Errorf("opening local store: %w", err)
			}
			defer db.Close()
			if fetchDays > 0 {
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				end := defaultEndDay()
				for i := 0; i < fetchDays; i++ {
					day := end.AddDate(0, 0, -i)
					if hasTopSnapshot(cmd.Context(), db.DB(), project, access, day) {
						continue
					}
					list, ok, err := fetchTop(cmd.Context(), c, project, access, day)
					if err != nil {
						return err
					}
					if !ok {
						fmt.Fprintf(cmd.ErrOrStderr(), "note: no top list for %s on %s yet; skipped\n", project, day.Format("2006-01-02"))
						continue
					}
					if err := saveTopSnapshot(cmd.Context(), db.DB(), project, access, day, list); err != nil {
						return fmt.Errorf("saving top list: %w", err)
					}
				}
			}
			covered, apps, err := loadTopHistory(cmd.Context(), db.DB(), project, access, article)
			if err != nil {
				return err
			}
			if len(covered) == 0 {
				return notFoundErr(fmt.Errorf("no saved top lists for %s (%s); run with --fetch-days 7 or run 'trending' first", project, access))
			}
			if len(apps) == 0 {
				return notFoundErr(fmt.Errorf("%s did not appear in any of the %d saved %s top lists (%s to %s); titles are case-sensitive", article, len(covered), project, covered[0], covered[len(covered)-1]))
			}
			res := buildTopHistory(covered, apps)
			res.Article, res.Project = article, project
			best := "-"
			if res.BestRank != nil {
				best = fmt.Sprintf("%d", *res.BestRank)
			}
			rows := [][]string{
				{"article", res.Article}, {"days_covered", fmt.Sprintf("%d (%s to %s)", res.DaysCovered, res.CoveredFrom, res.CoveredTo)},
				{"days_in_top", fmt.Sprintf("%d", res.DaysInTop)}, {"best_rank", best},
				{"first_seen", res.FirstSeen}, {"last_seen", res.LastSeen}, {"current_streak", fmt.Sprintf("%d", res.CurrentStreak)},
			}
			return emit(cmd, flags, res, []string{"FIELD", "VALUE"}, rows)
		},
	}
	cmd.Flags().StringVar(&project, "project", "en.wikipedia", "Wikimedia project domain")
	cmd.Flags().StringVar(&access, "access", "all-access", "Access method of the saved lists")
	cmd.Flags().IntVar(&fetchDays, "fetch-days", 0, "Download and save any of the last N days' top lists not saved yet (max 90)")
	return cmd
}
