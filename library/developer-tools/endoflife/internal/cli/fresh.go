// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: new release cycles and patch releases in the last N days.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type freshRow struct {
	Product  string `json:"product"`
	Category string `json:"category"`
	Cycle    string `json:"cycle"`
	Kind     string `json:"kind"`
	Version  string `json:"version"`
	Date     string `json:"date"`
	DaysAgo  int    `json:"days_ago"`
	IsLts    bool   `json:"is_lts"`
}

type freshReport struct {
	From     string     `json:"from"`
	To       string     `json:"to"`
	DataAsOf string     `json:"data_as_of"`
	Total    int        `json:"total"`
	Returned int        `json:"returned"`
	Results  []freshRow `json:"results"`
}

var freshKeep = []string{"product", "cycle", "kind", "version", "date", "days_ago", "is_lts"}

func newNovelFreshCmd(flags *rootFlags) *cobra.Command {
	var days int
	var category string
	var tag string
	var kind string
	var limit int

	cmd := &cobra.Command{
		Use:   "fresh",
		Short: "List new release cycles and patch releases from the last N days across every product.",
		Long: `List what shipped recently: new release cycles (kind new-cycle, from the
cycle's release date) and new patch releases (kind patch, from the latest
release date of a cycle). Results are sorted newest first.`,
		Example: strings.Trim(`
  endoflife-pp-cli fresh --days 14 --category lang --agent
  endoflife-pp-cli fresh --days 30 --kind new-cycle`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "fresh")
			}
			if days <= 0 {
				return usageErr(fmt.Errorf("--days must be a positive number of days"))
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be zero (no limit) or positive"))
			}
			switch kind {
			case "all", "new-cycle", "patch":
			default:
				return usageErr(fmt.Errorf("--kind must be all, new-cycle or patch (got %q)", kind))
			}
			snap, err := loadEOLSnapshot(cmd, flags)
			if err != nil {
				return err
			}
			if err := validateProductFilters(snap, category, tag); err != nil {
				return err
			}
			today := eolToday()
			start := today.AddDate(0, 0, -days)
			var rows []freshRow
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
					rel, relOK := parseEOLDate(&r.ReleaseDate)
					newCycle := relOK && !rel.Before(start) && !rel.After(today)
					if newCycle && kind != "patch" {
						rows = append(rows, freshRow{Product: p.Name, Category: p.Category, Cycle: r.Name, Kind: "new-cycle", Version: r.Name, Date: r.ReleaseDate, DaysAgo: daysBetween(rel, today), IsLts: r.IsLts})
					}
					if r.Latest == nil || kind == "new-cycle" {
						continue
					}
					ld := r.Latest.Date
					d, ok := parseEOLDate(&ld)
					if !ok || d.Before(start) || d.After(today) {
						continue
					}
					// The first release of a brand-new cycle is already reported as new-cycle.
					if newCycle && ld == r.ReleaseDate {
						continue
					}
					rows = append(rows, freshRow{Product: p.Name, Category: p.Category, Cycle: r.Name, Kind: "patch", Version: r.Latest.Name, Date: ld, DaysAgo: daysBetween(d, today), IsLts: r.IsLts})
				}
			}
			sort.SliceStable(rows, func(a, b int) bool {
				if rows[a].Date != rows[b].Date {
					return rows[a].Date > rows[b].Date
				}
				if rows[a].Product != rows[b].Product {
					return rows[a].Product < rows[b].Product
				}
				return rows[a].Cycle < rows[b].Cycle
			})
			report := freshReport{From: start.Format(eolDateLayout), To: today.Format(eolDateLayout), DataAsOf: snap.GeneratedAt, Total: len(rows)}
			if limit > 0 && len(rows) > limit {
				rows = rows[:limit]
			}
			if rows == nil {
				rows = []freshRow{}
			}
			report.Results = rows
			report.Returned = len(rows)
			headers := []string{"DATE", "DAYS_AGO", "KIND", "PRODUCT", "CYCLE", "VERSION", "LTS"}
			var table [][]string
			for _, r := range rows {
				table = append(table, []string{r.Date, fmt.Sprintf("%d", r.DaysAgo), r.Kind, r.Product, r.Cycle, r.Version, yesNo(r.IsLts)})
			}
			return printEOLRows(cmd, flags, report, headers, table, freshKeep)
		},
	}
	cmd.Flags().IntVar(&days, "days", 14, "Look back this many days from today")
	cmd.Flags().StringVar(&category, "category", "", "Only products in this category (lang, framework, database, os, ...)")
	cmd.Flags().StringVar(&tag, "tag", "", "Only products with this tag")
	cmd.Flags().StringVar(&kind, "kind", "all", "Release kinds to include: all, new-cycle or patch")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum rows to return (0 = all)")
	return cmd
}
