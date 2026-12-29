// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: estimated credit rollup from local media.
// pp:data-source auto

package cli

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
)

type spendRow struct {
	Group          string `json:"group"`
	Label          string `json:"label,omitempty"`
	Generations    int    `json:"generations"`
	Done           int    `json:"done"`
	FailedOrStuck  int    `json:"failed_or_stuck"`
	InFlight       int    `json:"in_flight"`
	Rerolls        int    `json:"rerolls"`
	Images         int    `json:"images"`
	Unpriced       int    `json:"unpriced"`
	EstCredits     int    `json:"est_credits"`
	EstDone        int    `json:"est_credits_done"`
	EstFailedStuck int    `json:"est_credits_failed_or_stuck"`
	EstRerolls     int    `json:"est_credits_rerolls"`
	PriceBasis     string `json:"price_basis"`
}

type spendOptions struct {
	By     string // project, model, week
	Tier   string
	Now    time.Time
	Stale  time.Duration
	Titles map[string]string
	Basis  string
}

func spendGroupKey(m flowrpc.Media, by string) string {
	switch by {
	case "model":
		if m.Model != "" {
			return m.Model
		}
		return "(" + firstNonEmpty(m.Kind, "unknown") + ", no model key)"
	case "week":
		t, ok := parseFlowTime(m.CreatedAt)
		if !ok {
			return "(no date)"
		}
		y, w := t.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	}
	return firstNonEmpty(m.ProjectID, "(no project)")
}

// rollupSpend groups media and prices each record at current catalog
// prices. A re-roll is a record whose normalized prompt was already
// generated earlier in the same project; its estimate is also counted in
// est_credits_rerolls. Every credit figure is an estimate.
func rollupSpend(media []flowrpc.Media, cat *priceCatalog, opts spendOptions) []spendRow {
	sorted := append([]flowrpc.Media(nil), media...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].CreatedAt < sorted[j].CreatedAt })
	seenPrompt := map[string]bool{}
	groups := map[string]*spendRow{}
	for _, m := range sorted {
		key := spendGroupKey(m, opts.By)
		g := groups[key]
		if g == nil {
			g = &spendRow{Group: key, PriceBasis: opts.Basis}
			if opts.By == "project" {
				g.Label = opts.Titles[m.ProjectID]
			}
			groups[key] = g
		}
		g.Generations++
		if m.Kind == "image" {
			g.Images++
		}
		cost, priced := mediaCost(cat, m.Model, m.Kind, opts.Tier)
		if !priced {
			g.Unpriced++
		}
		g.EstCredits += cost
		switch {
		case statusClass(m.Status) == "done" || (m.Status == "" && m.Kind == "image"):
			g.Done++
			g.EstDone += cost
		case reconcileProblem(m, opts.Now, opts.Stale) != "":
			g.FailedOrStuck++
			g.EstFailedStuck += cost
		default:
			g.InFlight++
		}
		if p := normalizePrompt(mediaPrompt(m)); p != "" {
			k := m.ProjectID + "\x00" + p
			if seenPrompt[k] {
				g.Rerolls++
				g.EstRerolls += cost
			}
			seenPrompt[k] = true
		}
	}
	rows := make([]spendRow, 0, len(groups))
	for _, g := range groups {
		rows = append(rows, *g)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if opts.By == "week" {
			return rows[i].Group < rows[j].Group
		}
		if rows[i].EstCredits != rows[j].EstCredits {
			return rows[i].EstCredits > rows[j].EstCredits
		}
		return rows[i].Group < rows[j].Group
	})
	return rows
}

func newNovelSpendCmd(flags *rootFlags) *cobra.Command {
	var flagBy string
	var flagSince string
	var flagTier string
	var flagStale string

	cmd := &cobra.Command{
		Use:   "spend",
		Short: "Estimated credits by project, model or week from synced media, priced at current catalog prices, with failed attempts and re-rolls broken out.",
		Long: strings.Trim(`
Estimated credits by project, model or week from synced media, priced at
current catalog prices, with failed attempts and re-rolls broken out.

Groups the generations in the local store (run 'flow-pp-cli sync' first) and
prices each one at the CURRENT catalog price of its model key: every credit
figure is an estimate, not a ledger, and prices may have changed since. The
catalog comes from the local cache written by 'credits runway' or 'queue
estimate'; when there is none it is read live (HTrJv) and cached. Pass
--data-source local to forbid that live read (records are then unpriced).
Images cost no credits (they draw on a daily image quota) and are counted in
the images column. A re-roll is a generation whose prompt was already
generated earlier in the same project.

Use this command for an estimated credit rollup by project, model, or week
from synced media. Do NOT use it to audit whether failed generations were
charged; use 'reconcile' instead. Do NOT use it to price a planned batch; use
'queue estimate' instead.`, "\n"),
		Example: strings.Trim(`
  flow-pp-cli spend --by project --since 30d --agent
  flow-pp-cli spend --by week --since 8w
  flow-pp-cli spend --by model --data-source local --json --select group,est_credits,est_credits_rerolls`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "spend")
			}
			if len(args) > 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("spend takes no arguments (got %q)", strings.Join(args, " ")))
			}
			by := strings.ToLower(strings.TrimSpace(flagBy))
			if by != "project" && by != "model" && by != "week" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--by must be project, model or week (got %q)", flagBy))
			}
			now := time.Now().UTC()
			since, err := parseWindowStart(flagSince, now)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			tier, err := normalizeTier(flagTier)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			stale, err := cliDuration("--stale", flagStale)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			// Rows come from the local mirror even when prices are read live.
			flags.agentSource = "local"
			rows := make([]spendRow, 0)
			s, path, exists, err := localStore(cmd.Context())
			if err != nil {
				return err
			}
			if !exists {
				noLocalMirrorHint(cmd.ErrOrStderr(), path, "run: flow-pp-cli sync to mirror projects and media")
				return printSpend(cmd, flags, rows, "")
			}
			defer s.Close()
			media, err := loadLocalMedia(s, mediaFilter{Since: since})
			if err != nil {
				return fmt.Errorf("reading media from %s: %w", path, err)
			}
			if len(media) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "no generations recorded in the window; run `flow-pp-cli sync` to refresh the local mirror")
				return printSpend(cmd, flags, rows, "")
			}
			basis := ""
			var models []flowrpc.Model
			if snap, ok := loadCatalogSnapshot(s); ok && flags.dataSource != "live" {
				models, basis = snap.Models, "cached catalog from "+snap.CapturedAt
			} else if flags.dataSource == "local" {
				basis = "no cached catalog (--data-source local); records unpriced"
				fmt.Fprintln(cmd.ErrOrStderr(), "no cached catalog and --data-source local forbids a live read; run `flow-pp-cli credits runway` once to cache prices")
			} else {
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				if err := flowRPC(cmd.Context(), c, "HTrJv", nil, &models); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				saveCatalogSnapshot(models)
				basis = "live catalog read " + now.Format(time.RFC3339)
			}
			tierNote := "tier " + tier
			if tier == tierMax {
				tierNote = "most expensive offered tier"
			}
			basis = fmt.Sprintf("estimate at current prices, %s (%s)", tierNote, basis)
			rows = rollupSpend(media, newPriceCatalog(models), spendOptions{By: by, Tier: tier, Now: now, Stale: stale, Titles: projectTitles(s), Basis: basis})
			return printSpend(cmd, flags, rows, basis)
		},
	}
	cmd.Flags().StringVar(&flagBy, "by", "project", "Group by project, model or week")
	cmd.Flags().StringVar(&flagSince, "since", "30d", "Only generations created in this window (30d, 8w) or since a date; empty for all")
	cmd.Flags().StringVar(&flagTier, "tier", "max", "Plan tier for prices: 1, 2, 3, or max (most expensive offered tier)")
	cmd.Flags().StringVar(&flagStale, "stale", "30m", "A generation in flight longer than this counts as stuck")
	return cmd
}

func printSpend(cmd *cobra.Command, flags *rootFlags, rows []spendRow, basis string) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
	}
	w := cmd.OutOrStdout()
	if len(rows) == 0 {
		fmt.Fprintln(w, "No generations to roll up.")
		return nil
	}
	fmt.Fprintf(w, "All credit figures are estimates: %s\n", sanitizeTerm(basis))
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "GROUP\tGENS\tDONE\tFAILED/STUCK\tRE-ROLLS\tIMAGES\tEST CREDITS\tEST FAILED\tEST RE-ROLLS\tUNPRICED")
	for _, r := range rows {
		g := r.Group
		if r.Label != "" {
			g = r.Label + " (" + shortText(r.Group, 13) + ")"
		}
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\t~%d\t~%d\t~%d\t%d\n", sanitizeTerm(g), r.Generations, r.Done, r.FailedOrStuck, r.Rerolls, r.Images, r.EstCredits, r.EstFailedStuck, r.EstRerolls, r.Unpriced)
	}
	return tw.Flush()
}
