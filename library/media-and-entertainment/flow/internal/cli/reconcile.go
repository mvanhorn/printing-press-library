// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: were failed or stuck generations charged?
// pp:data-source local

package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"
)

type reconcileSnapshot struct {
	At      string `json:"at"`
	Balance int    `json:"balance"`
}

type reconcileEvidence struct {
	Before           *reconcileSnapshot `json:"before"`
	After            *reconcileSnapshot `json:"after"`
	Delta            *int               `json:"balance_drop"`
	Gap              string             `json:"snapshot_gap,omitempty"`
	OtherGenerations int                `json:"other_generations_in_gap"`
	// UncertainOthers lists other generations in the gap whose own charge
	// is unknown (failed, running, unknown status): "id (status)".
	UncertainOthers   []string `json:"uncertain_other_generations,omitempty"`
	ExpectedOtherCost *int     `json:"expected_other_cost"`
	UnexplainedDrop   *int     `json:"unexplained_drop"`
	RefreshInGap      bool     `json:"refresh_in_gap"`
	LaterRiseAt       string   `json:"later_balance_rise_at,omitempty"`
	LaterRise         int      `json:"later_balance_rise,omitempty"`
}

type reconcileRow struct {
	ID         string            `json:"id"`
	WorkflowID string            `json:"workflow_id,omitempty"`
	ProjectID  string            `json:"project_id,omitempty"`
	Model      string            `json:"model,omitempty"`
	Status     string            `json:"status"`
	Problem    string            `json:"problem"`
	CreatedAt  string            `json:"created_at"`
	Price      *int              `json:"price"`
	Charged    string            `json:"charged"`
	Reason     string            `json:"reason"`
	Evidence   reconcileEvidence `json:"evidence"`
}

type reconcileOptions struct {
	Now    time.Time
	Stale  time.Duration // in-flight longer than this counts as stuck
	MaxGap time.Duration // snapshots further apart than this are too sparse for "yes"
	Tier   string
	// All is every stored generation, regardless of --project/--since: the
	// gap scan must see spend anywhere on the account. nil means the
	// audited set itself.
	All []flowrpc.Media
	// Projects is every project the store knows; Listed is when each one's
	// media listing last succeeded. A "yes" needs every stored project
	// listed after the snapshot that follows the generation: a generation in
	// the gap that was never stored can be in any project, so no subset of
	// projects is safe to skip.
	Projects []string
	Listed   map[string]time.Time
}

type snapPoint struct {
	t time.Time
	s CreditSnapshot
}

// reconcileProblem says why a record is audited: "failed", "stuck" or "".
func reconcileProblem(m flowrpc.Media, now time.Time, stale time.Duration) string {
	switch statusClass(m.Status) {
	case "failed":
		return "failed"
	case "in_flight":
		if t, ok := parseFlowTime(m.CreatedAt); ok && now.Sub(t) > stale {
			return "stuck"
		}
	}
	return ""
}

// reconcileGenerations gives each failed or stuck record a charged verdict
// from the balance snapshots around its created_at. It never invents a
// charge: without a snapshot on both sides, across a refresh, or with other
// generations of unknown price in the gap, the verdict is "maybe".
func reconcileGenerations(media []flowrpc.Media, snaps []CreditSnapshot, cat *priceCatalog, opts reconcileOptions) []reconcileRow {
	rows := make([]reconcileRow, 0)
	points := make([]snapPoint, 0, len(snaps))
	for _, s := range snaps {
		if t, ok := parseFlowTime(s.CapturedAt); ok {
			points = append(points, snapPoint{t, s})
		}
	}
	sort.Slice(points, func(i, j int) bool { return points[i].t.Before(points[j].t) })
	for _, m := range media {
		problem := reconcileProblem(m, opts.Now, opts.Stale)
		if problem == "" {
			continue
		}
		created, ok := parseFlowTime(m.CreatedAt)
		if !ok {
			continue
		}
		row := reconcileRow{ID: m.ID, WorkflowID: m.WorkflowID, ProjectID: m.ProjectID, Model: m.Model,
			Status: displayStatus(m.Status), Problem: problem, CreatedAt: m.CreatedAt}
		price, priced := mediaCost(cat, m.Model, m.Kind, opts.Tier)
		if priced {
			p := price
			row.Price = &p
		}
		var before, after *snapPoint
		for i := range points {
			if !points[i].t.After(created) {
				before = &points[i]
			} else if after == nil {
				after = &points[i]
			}
		}
		if before != nil {
			row.Evidence.Before = &reconcileSnapshot{before.s.CapturedAt, before.s.Balance}
		}
		if after != nil {
			row.Evidence.After = &reconcileSnapshot{after.s.CapturedAt, after.s.Balance}
		}
		switch {
		case priced && price == 0:
			row.Charged, row.Reason = "no", "this model costs no credits"
		case before == nil || after == nil:
			side := "before"
			if before != nil {
				side = "after"
			}
			row.Charged, row.Reason = "maybe", fmt.Sprintf("no balance snapshot %s this generation; run `flow-pp-cli credits` around generations to record one", side)
		default:
			all := opts.All
			if all == nil {
				all = media
			}
			judgeCharge(&row, m, all, before, after, points, cat, opts, price, priced)
		}
		rows = append(rows, row)
	}
	return rows
}

func judgeCharge(row *reconcileRow, m flowrpc.Media, all []flowrpc.Media, before, after *snapPoint, points []snapPoint, cat *priceCatalog, opts reconcileOptions, price int, priced bool) {
	ev := &row.Evidence
	delta := before.s.Balance - after.s.Balance
	ev.Delta = &delta
	gap := after.t.Sub(before.t)
	ev.Gap = humanDuration(gap)
	if before.s.RefreshAt != after.s.RefreshAt {
		ev.RefreshInGap = true
	} else if rt, ok := parseFlowTime(before.s.RefreshAt); ok && rt.After(before.t) && !rt.After(after.t) {
		ev.RefreshInGap = true
	}
	expected, othersKnown := 0, true
	for _, o := range all {
		if o.ID == m.ID {
			continue
		}
		t, ok := parseFlowTime(o.CreatedAt)
		if !ok || !t.After(before.t) || t.After(after.t) {
			continue
		}
		ev.OtherGenerations++
		// Only a finished generation is known to have been charged; a
		// failed, running or unknown one may or may not have cost credits,
		// so subtracting its price could hide (or invent) this charge.
		if !mediaFinished(o) {
			ev.UncertainOthers = append(ev.UncertainOthers, fmt.Sprintf("%s (%s)", mediaKey(o), displayStatus(o.Status)))
			continue
		}
		c, ok := mediaCost(cat, o.Model, o.Kind, opts.Tier)
		if !ok {
			othersKnown = false
			continue
		}
		expected += c
	}
	if othersKnown {
		e := expected
		ev.ExpectedOtherCost = &e
		u := delta - expected
		ev.UnexplainedDrop = &u
	}
	// A later rise in balance without a refresh can be a refund.
	for _, p := range points {
		if !p.t.After(after.t) || p.s.RefreshAt != after.s.RefreshAt {
			continue
		}
		if rise := p.s.Balance - after.s.Balance; rise > 0 && (!priced || rise >= price) {
			ev.LaterRiseAt, ev.LaterRise = p.s.CapturedAt, rise
			break
		}
	}
	switch {
	case ev.RefreshInGap:
		row.Charged, row.Reason = "maybe", "the daily or monthly refresh happened between the two snapshots, so the drop cannot be attributed"
	case len(ev.UncertainOthers) > 0:
		row.Charged, row.Reason = "maybe", fmt.Sprintf("balance dropped by %d, but %d other generation(s) in the gap have an uncertain charge: %s", delta, len(ev.UncertainOthers), strings.Join(ev.UncertainOthers, ", "))
	case delta <= 0 && ev.OtherGenerations == 0:
		row.Charged, row.Reason = "no", fmt.Sprintf("balance did not drop between %s and %s", before.s.CapturedAt, after.s.CapturedAt)
	case !priced:
		row.Charged, row.Reason = "maybe", fmt.Sprintf("balance dropped by %d but the price of model %q is not in the cached catalog; run `flow-pp-cli credits runway` once to cache prices", delta, m.Model)
	case !othersKnown:
		row.Charged, row.Reason = "maybe", fmt.Sprintf("%d other generation(s) in the gap have unknown prices", ev.OtherGenerations)
	case gap > opts.MaxGap:
		row.Charged, row.Reason = "maybe", fmt.Sprintf("snapshots are %s apart (more than --max-gap %s); too sparse to attribute the drop", ev.Gap, humanDuration(opts.MaxGap))
	case *ev.UnexplainedDrop >= price:
		row.Charged, row.Reason = "yes", fmt.Sprintf("balance dropped by %d; other generations in the gap explain %d, leaving %d >= this generation's price %d", delta, expected, *ev.UnexplainedDrop, price)
	case *ev.UnexplainedDrop <= 0:
		row.Charged, row.Reason = "no", fmt.Sprintf("balance dropped by %d, fully explained by %d other generation(s) costing %d", delta, ev.OtherGenerations, expected)
	default:
		row.Charged, row.Reason = "maybe", fmt.Sprintf("unexplained drop of %d is less than this generation's price %d (partial charge or refund)", *ev.UnexplainedDrop, price)
	}
	if ev.LaterRiseAt != "" && row.Charged == "yes" {
		row.Charged = "maybe"
		row.Reason += fmt.Sprintf("; but the balance rose by %d at %s without a refresh, possibly a refund", ev.LaterRise, ev.LaterRiseAt)
	}
	if row.Charged == "yes" {
		var stale int
		for _, p := range opts.Projects {
			if t, ok := opts.Listed[p]; !ok || !t.After(after.t) {
				stale++
			}
		}
		if stale > 0 {
			n := len(opts.Projects)
			if n < defaultSyncMaxProjects {
				n = defaultSyncMaxProjects
			}
			row.Charged = "maybe"
			row.Reason = fmt.Sprintf("%d of %d stored projects were not re-listed after %s, so spend in the gap may be missing (run `flow-pp-cli sync --max-projects %d`): %s",
				stale, len(opts.Projects), after.s.CapturedAt, n, row.Reason)
		}
	}
}

// storedProjectSet is every project id the store knows: the projects table
// plus the project of every stored generation.
func storedProjectSet(s *store.Store, media []flowrpc.Media) []string {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if flowrpc.IsUUID(id) && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for id := range projectTitles(s) {
		add(id)
	}
	for _, m := range media {
		add(m.ProjectID)
	}
	sort.Strings(out)
	return out
}

func newNovelReconcileCmd(flags *rootFlags) *cobra.Command {
	var flagSince string
	var flagStale string
	var flagMaxGap string
	var flagTier string
	var flagProject string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "reconcile",
		Short: "See which failed or stuck generations may have cost you credits, with a charged yes/no/maybe verdict backed by recorded balance snapshots (maybe when there are none).",
		Long: strings.Trim(`
See which failed or stuck generations may have cost you credits, with a
charged yes/no/maybe verdict backed by recorded balance snapshots (maybe when
there are none).

Reads local history only: generation records (synced or seen by media
commands), the balance snapshot recorded on every 'credits' read, and the
catalog prices cached by 'credits runway' or 'queue estimate'. For each
generation in the --since window that failed (missing or an unmeasured
status) or has been in flight longer than --stale, it compares the balance
just before and just after the generation was created with its price and
with the other generations in that gap. The evidence (snapshot times,
balances, drop, other generations) is in every row. When snapshots are
missing, too far apart, or a refresh falls in between, the verdict is
"maybe", never a guess.

Use this command to audit whether failed or stuck generations were charged,
by comparing credit-balance snapshots with media status in a time window. Do
NOT use it to total estimated spend per project or model; use 'spend'
instead. Do NOT use it to wait on generations still running; use 'watch'
instead.`, "\n"),
		Example: strings.Trim(`
  flow-pp-cli reconcile --since 7d --agent
  flow-pp-cli reconcile --since 2026-12-01 --stale 1h --json --select charged,reason,workflow_id`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "reconcile")
			}
			if len(args) > 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("reconcile takes no arguments (got %q)", strings.Join(args, " ")))
			}
			now := time.Now().UTC()
			since, err := parseWindowStart(flagSince, now)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			stale, err := cliDuration("--stale", flagStale)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			maxGap, err := cliDuration("--max-gap", flagMaxGap)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			tier, err := normalizeTier(flagTier)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			if flagLimit <= 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--limit must be positive"))
			}
			rows := make([]reconcileRow, 0)
			s, path, exists, err := localStore(cmd.Context())
			if err != nil {
				return err
			}
			if !exists {
				noLocalMirrorHint(cmd.ErrOrStderr(), path, "run: flow-pp-cli sync, and flow-pp-cli credits around generations, to record media and balance snapshots")
				return printReconcile(cmd, flags, rows, "no local history")
			}
			defer s.Close()
			media, err := loadLocalMedia(s, mediaFilter{ProjectID: flagProject, Since: since})
			if err != nil {
				return fmt.Errorf("reading media from %s: %w", path, err)
			}
			// The gap scan sees every stored generation, not just the
			// filtered ones: spend in another project still moves the balance.
			all, err := loadLocalMedia(s, mediaFilter{})
			if err != nil {
				return fmt.Errorf("reading media from %s: %w", path, err)
			}
			listed, err := loadMediaListings(s)
			if err != nil {
				return fmt.Errorf("reading media listing times from %s: %w", path, err)
			}
			snaps, err := loadCreditSnapshots(s)
			if err != nil && !missingTable(err) {
				return fmt.Errorf("reading credit snapshots from %s: %w", path, err)
			}
			var cat *priceCatalog
			if snap, ok := loadCatalogSnapshot(s); ok {
				cat = newPriceCatalog(snap.Models)
			}
			rows = reconcileGenerations(media, snaps, cat, reconcileOptions{Now: now, Stale: stale, MaxGap: maxGap, Tier: tier,
				All: all, Projects: storedProjectSet(s, all), Listed: listed})
			rows = newestReconcileRows(rows, flagLimit, cmd.ErrOrStderr())
			note := ""
			switch {
			case len(media) == 0:
				note = "no generations recorded in the window"
				fmt.Fprintln(cmd.ErrOrStderr(), "no generations recorded in the window; run `flow-pp-cli sync` to refresh the local mirror")
			case len(rows) == 0:
				note = fmt.Sprintf("none of %d generations in the window failed or got stuck", len(media))
			}
			if len(snaps) == 0 && len(rows) > 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "no balance snapshots recorded yet; every verdict is maybe until `flow-pp-cli credits` has been run around generations")
			}
			return printReconcile(cmd, flags, rows, note)
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "7d", "Audit generations created in this window (7d, 24h, 2w) or since a date (2026-12-01)")
	cmd.Flags().StringVar(&flagStale, "stale", "30m", "A generation in flight longer than this counts as stuck")
	cmd.Flags().StringVar(&flagMaxGap, "max-gap", "6h", "Balance snapshots further apart than this are too sparse for a yes/no verdict")
	cmd.Flags().StringVar(&flagTier, "tier", "max", "Plan tier for prices: 1, 2, 3, or max (most expensive offered tier)")
	cmd.Flags().StringVar(&flagProject, "project", "", "Only audit generations of this project id")
	cmd.Flags().IntVar(&flagLimit, "limit", 100, "Most audited generations to return")
	return cmd
}

// newestReconcileRows keeps the newest limit rows (rows are oldest first).
func newestReconcileRows(rows []reconcileRow, limit int, warn io.Writer) []reconcileRow {
	if len(rows) <= limit {
		return rows
	}
	fmt.Fprintf(warn, "showing the newest %d of %d audited generations; raise --limit for more\n", limit, len(rows))
	return rows[len(rows)-limit:]
}

func printReconcile(cmd *cobra.Command, flags *rootFlags, rows []reconcileRow, note string) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
	}
	w := cmd.OutOrStdout()
	if len(rows) == 0 {
		fmt.Fprintf(w, "No failed or stuck generations to audit (%s).\n", sanitizeTerm(firstNonEmpty(note, "empty window")))
		return nil
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "WORKFLOW\tPROBLEM\tCREATED\tPRICE\tDROP\tCHARGED\tREASON")
	for _, r := range rows {
		price, drop := "?", "?"
		if r.Price != nil {
			price = fmt.Sprint(*r.Price)
		}
		if r.Evidence.Delta != nil {
			drop = fmt.Sprint(*r.Evidence.Delta)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", sanitizeTerm(firstNonEmpty(r.WorkflowID, r.ID)), r.Problem, sanitizeTerm(r.CreatedAt), price, drop, r.Charged, sanitizeTerm(r.Reason))
	}
	return tw.Flush()
}
