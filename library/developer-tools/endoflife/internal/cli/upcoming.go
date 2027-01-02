// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: cross-product radar of lifecycle events in the next N days.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type upcomingRow struct {
	Product  string `json:"product"`
	Label    string `json:"label"`
	Category string `json:"category"`
	Cycle    string `json:"cycle"`
	Event    string `json:"event"`
	Date     string `json:"date"`
	DaysLeft int    `json:"days_left"`
	IsLts    bool   `json:"is_lts"`
	Latest   string `json:"latest,omitempty"`
}

type upcomingReport struct {
	From     string        `json:"from"`
	To       string        `json:"to"`
	Events   []string      `json:"events"`
	DataAsOf string        `json:"data_as_of"`
	Total    int           `json:"total"`
	Returned int           `json:"returned"`
	Results  []upcomingRow `json:"results"`
}

var upcomingKeep = []string{"product", "cycle", "event", "date", "days_left", "is_lts", "latest"}

// eventDates returns the lifecycle dates of one release keyed by event name.
func eventDates(r *eolRelease) map[string]*string {
	return map[string]*string{"eol": r.EolFrom, "eoas": r.EoasFrom, "eoes": r.EoesFrom}
}

func parseEventList(s string) ([]string, error) {
	if s == "" || s == "all" {
		return []string{"eoas", "eol", "eoes"}, nil
	}
	var out []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(strings.ToLower(part))
		switch part {
		case "eol", "eoas", "eoes":
			out = append(out, part)
		default:
			return nil, fmt.Errorf("--event values must be eol, eoas, eoes or all (got %q)", part)
		}
	}
	return out, nil
}

func newNovelUpcomingCmd(flags *rootFlags) *cobra.Command {
	var days int
	var category string
	var tag string
	var event string
	var limit int

	cmd := &cobra.Command{
		Use:   "upcoming",
		Short: "List every release cycle reaching end-of-life (or end of active or extended support) in the next N days.",
		Long: `Use this command for upcoming lifecycle events across all products. Do NOT use it to check specific versions you run; use 'stack check' instead.

Events: eol (end of life, the default), eoas (end of active support), eoes
(end of extended support). Results are sorted by date, soonest first.`,
		Example: strings.Trim(`
  endoflife-pp-cli upcoming --days 180 --category database --agent
  endoflife-pp-cli upcoming --days 90 --tag javascript-runtime --event eol,eoas`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "upcoming")
			}
			if days <= 0 {
				return usageErr(fmt.Errorf("--days must be a positive number of days"))
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be zero (no limit) or positive"))
			}
			events, err := parseEventList(event)
			if err != nil {
				return usageErr(err)
			}
			snap, err := loadEOLSnapshot(cmd, flags)
			if err != nil {
				return err
			}
			if err := validateProductFilters(snap, category, tag); err != nil {
				return err
			}
			today := eolToday()
			end := today.AddDate(0, 0, days)
			var rows []upcomingRow
			for i := range snap.Products {
				p := &snap.Products[i]
				if category != "" && !strings.EqualFold(p.Category, category) {
					continue
				}
				if tag != "" && !hasTag(p.Tags, tag) {
					continue
				}
				for j := range p.Releases {
					r := &p.Releases[j]
					dates := eventDates(r)
					for _, ev := range events {
						d, ok := parseEOLDate(dates[ev])
						if !ok || d.Before(today) || d.After(end) {
							continue
						}
						rows = append(rows, upcomingRow{
							Product: p.Name, Label: p.Label, Category: p.Category,
							Cycle: r.Name, Event: ev, Date: d.Format(eolDateLayout),
							DaysLeft: daysBetween(today, d), IsLts: r.IsLts, Latest: latestName(r),
						})
					}
				}
			}
			sort.SliceStable(rows, func(a, b int) bool {
				if rows[a].Date != rows[b].Date {
					return rows[a].Date < rows[b].Date
				}
				if rows[a].Product != rows[b].Product {
					return rows[a].Product < rows[b].Product
				}
				return rows[a].Cycle < rows[b].Cycle
			})
			report := upcomingReport{
				From: today.Format(eolDateLayout), To: end.Format(eolDateLayout),
				Events: events, DataAsOf: snap.GeneratedAt, Total: len(rows),
			}
			if limit > 0 && len(rows) > limit {
				rows = rows[:limit]
			}
			report.Results = rows
			if report.Results == nil {
				report.Results = []upcomingRow{}
			}
			report.Returned = len(report.Results)
			headers := []string{"DATE", "DAYS", "EVENT", "PRODUCT", "CYCLE", "LTS", "CATEGORY"}
			var table [][]string
			for _, r := range report.Results {
				table = append(table, []string{r.Date, fmt.Sprintf("%d", r.DaysLeft), r.Event, r.Product, r.Cycle, yesNo(r.IsLts), r.Category})
			}
			return printEOLRows(cmd, flags, report, headers, table, upcomingKeep)
		},
	}
	cmd.Flags().IntVar(&days, "days", 180, "Look this many days ahead from today")
	cmd.Flags().StringVar(&category, "category", "", "Only products in this category (lang, framework, database, os, server-app, ...)")
	cmd.Flags().StringVar(&tag, "tag", "", "Only products with this tag (e.g. javascript-runtime, linux-distribution)")
	cmd.Flags().StringVar(&event, "event", "eol", "Events to include: eol, eoas, eoes, a comma list, or all")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum rows to return (0 = all)")
	return cmd
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
