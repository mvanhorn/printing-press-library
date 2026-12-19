// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: rank newer supported cycles by remaining support runway.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/endoflife/internal/cliutil"
)

type upgradeCandidate struct {
	Cycle         string `json:"cycle"`
	ReleaseDate   string `json:"release_date"`
	IsLts         bool   `json:"is_lts"`
	EolFrom       string `json:"eol_from,omitempty"`
	RemainingDays *int   `json:"remaining_days"`
	Latest        string `json:"latest,omitempty"`
	Recommended   bool   `json:"recommended"`
}

type upgradeFrom struct {
	Cycle     string `json:"cycle"`
	Status    string `json:"status"`
	EolFrom   string `json:"eol_from,omitempty"`
	DaysToEOL *int   `json:"days_to_eol"`
}

type upgradeReport struct {
	Input       string             `json:"input"`
	Product     string             `json:"product"`
	From        upgradeFrom        `json:"from"`
	LtsOnly     bool               `json:"lts_only"`
	Recommended string             `json:"recommended,omitempty"`
	Candidates  []upgradeCandidate `json:"candidates"`
	Note        string             `json:"note,omitempty"`
}

var upgradeKeep = []string{"input", "product", "from", "recommended", "candidates", "cycle", "is_lts", "eol_from", "remaining_days", "latest", "note"}

// remainingKey sorts open-ended support (no published EOL date) ahead of any
// dated cycle, then by days remaining.
func remainingKey(p *int) int {
	if p == nil {
		return int(^uint(0) >> 1)
	}
	return *p
}

func newNovelUpgradePathCmd(flags *rootFlags) *cobra.Command {
	var ltsOnly bool

	cmd := &cobra.Command{
		Use:   "upgrade-path <product@version>",
		Short: "Rank the newer supported cycles of a product by remaining support runway, preferring LTS.",
		Long: `Use this command to choose what to upgrade to. Do NOT use it to audit current versions; use 'stack check' instead.

Lists cycles released after the one you run that are not past end of life,
sorted by remaining support days (cycles with no published end-of-life date
first). The recommended target is the LTS cycle with the most runway when the
product marks LTS cycles, otherwise the cycle with the most runway.`,
		Example: strings.Trim(`
  endoflife-pp-cli upgrade-path nodejs@18 --lts-only --agent
  endoflife-pp-cli upgrade-path postgresql@13`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "<target>=nodejs@18",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "upgrade-path")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("give exactly one product@version, e.g. nodejs@18"))
			}
			name, version := splitProductVersion(args[0])
			if version == "" {
				return usageErr(fmt.Errorf("missing version in %q; use product@version", args[0]))
			}
			snap, err := loadEOLSnapshot(cmd, flags)
			if err != nil {
				return err
			}
			p := snap.product(name)
			if p == nil {
				return notFoundErr(fmt.Errorf("no endoflife.date product named %q", name))
			}
			cur := p.matchCycle(version)
			if cur == nil {
				return notFoundErr(fmt.Errorf("no %s release cycle matches %q", p.Name, version))
			}
			today := eolToday()
			status, days := eolStatus(cur, today, 90)
			report := upgradeReport{
				Input: args[0], Product: p.Name, LtsOnly: ltsOnly,
				From: upgradeFrom{Cycle: cur.Name, Status: status, EolFrom: strPtrValue(cur.EolFrom), DaysToEOL: days},
			}
			productHasLTS := false
			for i := range p.Releases {
				if p.Releases[i].IsLts {
					productHasLTS = true
					break
				}
			}
			for i := range p.Releases {
				r := &p.Releases[i]
				if r == cur || r.ReleaseDate <= cur.ReleaseDate {
					continue
				}
				st, rem := eolStatus(r, today, 0)
				if st == "eol" || st == "extended" {
					continue
				}
				if ltsOnly && !r.IsLts {
					continue
				}
				report.Candidates = append(report.Candidates, upgradeCandidate{
					Cycle: r.Name, ReleaseDate: r.ReleaseDate, IsLts: r.IsLts,
					EolFrom: strPtrValue(r.EolFrom), RemainingDays: rem, Latest: latestName(r),
				})
			}
			sort.SliceStable(report.Candidates, func(a, b int) bool {
				ka, kb := remainingKey(report.Candidates[a].RemainingDays), remainingKey(report.Candidates[b].RemainingDays)
				if ka != kb {
					return ka > kb
				}
				return report.Candidates[a].ReleaseDate > report.Candidates[b].ReleaseDate
			})
			for i := range report.Candidates {
				c := &report.Candidates[i]
				if !productHasLTS || c.IsLts {
					c.Recommended = true
					report.Recommended = c.Cycle
					break
				}
			}
			if report.Recommended == "" && len(report.Candidates) > 0 {
				report.Candidates[0].Recommended = true
				report.Recommended = report.Candidates[0].Cycle
			}
			if report.Candidates == nil {
				report.Candidates = []upgradeCandidate{}
				report.Note = fmt.Sprintf("no newer supported %s cycle than %s", p.Name, cur.Name)
				if ltsOnly {
					report.Note += " marked LTS; retry without --lts-only"
				}
			}
			headers := []string{"CYCLE", "RELEASED", "LTS", "EOL", "REMAINING", "LATEST", "PICK"}
			var table [][]string
			for _, c := range report.Candidates {
				pick := ""
				if c.Recommended {
					pick = "recommended"
				}
				table = append(table, []string{c.Cycle, c.ReleaseDate, yesNo(c.IsLts), dashIfEmpty(c.EolFrom), intPtrString(c.RemainingDays), dashIfEmpty(c.Latest), pick})
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintln(cmd.OutOrStdout(), cliutil.ScrubTerminal(fmt.Sprintf("%s %s: %s (eol %s)", p.Name, cur.Name, status, dashIfEmpty(report.From.EolFrom))))
				if report.Note != "" {
					fmt.Fprintln(cmd.OutOrStdout(), cliutil.ScrubTerminal(report.Note))
					return nil
				}
			}
			return printEOLRows(cmd, flags, report, headers, table, upgradeKeep)
		},
	}
	cmd.Flags().BoolVar(&ltsOnly, "lts-only", false, "Only consider cycles the product marks as LTS")
	return cmd
}
