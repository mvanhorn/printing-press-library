// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: side-by-side support windows within or across products.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type compareRow struct {
	Input            string `json:"input"`
	Product          string `json:"product"`
	Cycle            string `json:"cycle"`
	ReleaseDate      string `json:"release_date"`
	EoasFrom         string `json:"eoas_from,omitempty"`
	EolFrom          string `json:"eol_from,omitempty"`
	EoesFrom         string `json:"eoes_from,omitempty"`
	IsLts            bool   `json:"is_lts"`
	TotalSupportDays *int   `json:"total_support_days"`
	RemainingDays    *int   `json:"remaining_days"`
	Status           string `json:"status"`
	Latest           string `json:"latest,omitempty"`
	Note             string `json:"note,omitempty"`
}

var compareKeep = []string{"input", "product", "cycle", "release_date", "eol_from", "is_lts", "total_support_days", "remaining_days", "status", "note"}

// compareTargets expands the two accepted shapes into product@cycle pairs:
// "postgresql 13 14 16" (one product, several cycles) or
// "python@3.12 nodejs@22" (explicit pairs, mixable across products).
func compareTargets(args []string) []string {
	if len(args) >= 2 && !strings.Contains(args[0], "@") {
		allBare := true
		for _, a := range args[1:] {
			if strings.Contains(a, "@") {
				allBare = false
				break
			}
		}
		if allBare {
			out := make([]string, 0, len(args)-1)
			for _, v := range args[1:] {
				out = append(out, args[0]+"@"+v)
			}
			return out
		}
	}
	return args
}

func newNovelCompareCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compare <target>...",
		Short: "Show support windows side by side for cycles of one product or across products.",
		Long: `Compare release, active-support, end-of-life and extended-support dates for
several release cycles, with total and remaining support days. Each target is
product@cycle, or give a product followed by bare cycles.

Pass explicit pairs (python@3.12 nodejs@22 ruby@3.3) to compare across
products, or a product followed by cycles (postgresql 13 14 16).`,
		Example: strings.Trim(`
  endoflife-pp-cli compare postgresql@13 postgresql@16 mysql@8.0 --agent
  endoflife-pp-cli compare python 3.11 3.12 3.13`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "<target>=postgresql@13;<target>=postgresql@16",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "compare")
			}
			targets := compareTargets(args)
			if len(targets) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("compare needs at least two cycles, e.g. python@3.12 python@3.13"))
			}
			snap, err := loadEOLSnapshot(cmd, flags)
			if err != nil {
				return err
			}
			today := eolToday()
			rows := make([]compareRow, 0, len(targets))
			matched := 0
			for _, t := range targets {
				name, version := splitProductVersion(t)
				p := snap.product(name)
				if p == nil {
					rows = append(rows, compareRow{Input: t, Product: name, Status: "unknown-product", Note: "no endoflife.date product with this name or alias"})
					continue
				}
				if version == "" {
					rows = append(rows, compareRow{Input: t, Product: p.Name, Status: "unknown-cycle", Note: "no cycle given; use product@cycle"})
					continue
				}
				r := p.matchCycle(version)
				if r == nil {
					rows = append(rows, compareRow{Input: t, Product: p.Name, Status: "unknown-cycle", Note: fmt.Sprintf("no %s release cycle matches %q", p.Name, version)})
					continue
				}
				matched++
				row := compareRow{
					Input: t, Product: p.Name, Cycle: r.Name, ReleaseDate: r.ReleaseDate,
					EoasFrom: strPtrValue(r.EoasFrom), EolFrom: strPtrValue(r.EolFrom), EoesFrom: strPtrValue(r.EoesFrom),
					IsLts: r.IsLts, Latest: latestName(r),
				}
				row.Status, row.RemainingDays = eolStatus(r, today, 90)
				if rel, ok := parseEOLDate(&r.ReleaseDate); ok {
					if eol, ok := parseEOLDate(r.EolFrom); ok {
						total := daysBetween(rel, eol)
						row.TotalSupportDays = &total
					}
				}
				rows = append(rows, row)
			}
			headers := []string{"PRODUCT", "CYCLE", "RELEASED", "EOAS", "EOL", "EOES", "LTS", "TOTAL_DAYS", "REMAINING", "STATUS"}
			var table [][]string
			for _, r := range rows {
				table = append(table, []string{r.Product, r.Cycle, dashIfEmpty(r.ReleaseDate), dashIfEmpty(r.EoasFrom), dashIfEmpty(r.EolFrom), dashIfEmpty(r.EoesFrom), yesNo(r.IsLts), intPtrString(r.TotalSupportDays), intPtrString(r.RemainingDays), r.Status})
			}
			if err := printEOLRows(cmd, flags, rows, headers, table, compareKeep); err != nil {
				return err
			}
			if matched == 0 {
				return notFoundErr(fmt.Errorf("no input matched an endoflife.date product release cycle; use product@cycle with an endoflife.date slug"))
			}
			return nil
		},
	}
	return cmd
}
