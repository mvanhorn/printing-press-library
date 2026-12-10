// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

type watchSetItem struct {
	ProductID    string         `json:"product_id"`
	ASIN         string         `json:"asin,omitempty"`
	Marketplace  string         `json:"marketplace,omitempty"`
	Title        string         `json:"title,omitempty"`
	Changes      map[string]any `json:"changes"`
	CreditsDelta *float64       `json:"monthly_credits_delta"`
	Status       string         `json:"status"`
	Error        string         `json:"error,omitempty"`
}

type watchSetView struct {
	Applied             bool           `json:"applied"`
	Where               string         `json:"where,omitempty"`
	Items               []watchSetItem `json:"items"`
	Matched             int            `json:"matched"`
	Updated             int            `json:"updated"`
	Unchanged           int            `json:"unchanged"`
	Failed              int            `json:"failed"`
	MonthlyCreditsDelta float64        `json:"monthly_credits_delta"`
	Note                string         `json:"note,omitempty"`
}

var watchWhereValues = []string{"drops", "target", "paused", "out_of_stock", "broken", "all"}

// matchesWhere selects products of the local watchlist for --where.
func matchesWhere(p productDoc, where string) bool {
	switch where {
	case "all":
		return true
	case "paused":
		return p.paused()
	case "out_of_stock":
		return p.InStock != nil && !*p.InStock
	case "broken":
		return p.LastError != nil && *p.LastError != ""
	case "target":
		return p.Price != nil && p.TargetPrice != nil && *p.Price <= *p.TargetPrice
	case "drops":
		return p.Price != nil && p.FirstPrice != nil && *p.Price < *p.FirstPrice
	}
	return false
}

// watchSetChange is what the flags ask for; nil fields stay as they are.
type watchSetChange struct {
	Pause       *bool
	Interval    *int
	Target      *float64
	ClearTarget bool
	AlertOnDrop *bool
	Rule        *targetRule
}

// planChange computes the PATCH body and the monthly credit delta for one
// product. The body leaves out fields that already hold the wanted value.
func planChange(p productDoc, ch watchSetChange) (map[string]any, float64) {
	body := map[string]any{}
	if ch.Pause != nil && *ch.Pause != p.paused() {
		body["paused"] = *ch.Pause
	}
	if ch.Interval != nil && *ch.Interval != p.IntervalMinutes {
		body["interval_minutes"] = *ch.Interval
	}
	if ch.ClearTarget && p.TargetPrice != nil {
		body["target_price"] = nil
	} else if ch.Target != nil && (p.TargetPrice == nil || *p.TargetPrice != *ch.Target) {
		body["target_price"] = *ch.Target
	}
	if ch.AlertOnDrop != nil && *ch.AlertOnDrop != p.AlertOnDrop {
		body["alert_on_drop"] = *ch.AlertOnDrop
	}
	oldInterval, newInterval := p.IntervalMinutes, p.IntervalMinutes
	if v, ok := body["interval_minutes"].(int); ok {
		newInterval = v
	}
	wasActive, nowActive := !p.paused(), !p.paused()
	if v, ok := body["paused"].(bool); ok {
		nowActive = !v
	}
	before, after := 0.0, 0.0
	if wasActive && oldInterval > 0 {
		before = checksPerMonth(oldInterval)
	}
	if nowActive && newInterval > 0 {
		after = checksPerMonth(newInterval)
	}
	return body, round2(after - before)
}

// requestedChange is the full PATCH body the flags ask for, without comparing
// with the local copy (which can be stale). PATCH is free and idempotent.
func requestedChange(ch watchSetChange) map[string]any {
	body := map[string]any{}
	if ch.Pause != nil {
		body["paused"] = *ch.Pause
	}
	if ch.Interval != nil {
		body["interval_minutes"] = *ch.Interval
	}
	if ch.ClearTarget {
		body["target_price"] = nil
	} else if ch.Target != nil {
		body["target_price"] = *ch.Target
	}
	if ch.AlertOnDrop != nil {
		body["alert_on_drop"] = *ch.AlertOnDrop
	}
	return body
}

// resolveWatchRefs maps ids, ASINs and links to products of the local
// watchlist. Unknown non-ASIN refs are kept as bare product ids.
func resolveWatchRefs(refs []string, market string, marketSet bool, products []productDoc) ([]productDoc, []watchSetItem) {
	byID := map[string]productDoc{}
	byASIN := map[string][]productDoc{}
	for _, p := range products {
		byID[p.ProductID] = p
		byASIN[strings.ToUpper(p.ASIN)] = append(byASIN[strings.ToUpper(p.ASIN)], p)
	}
	var found []productDoc
	var missing []watchSetItem
	seen := map[string]bool{}
	add := func(p productDoc) {
		if !seen[p.ProductID] {
			seen[p.ProductID] = true
			found = append(found, p)
		}
	}
	for _, r := range refs {
		if p, ok := byID[r]; ok {
			add(p)
			continue
		}
		ref, err := parseProductRef(r, market)
		if err == nil && ref.ASIN != "" {
			hit := false
			for _, p := range byASIN[strings.ToUpper(ref.ASIN)] {
				// A lone tracked copy on another store matches only a bare
				// ASIN given without --marketplace; a link names its store.
				lone := len(byASIN[strings.ToUpper(ref.ASIN)]) == 1 && !marketSet && asinPattern.MatchString(strings.TrimSpace(r))
				if p.Marketplace == ref.Marketplace || lone {
					add(p)
					hit = true
				}
			}
			if !hit {
				missing = append(missing, watchSetItem{ProductID: "", ASIN: ref.ASIN, Marketplace: ref.Marketplace, Status: "not_tracked",
					Error: "not in the local watchlist; run 'asin-pp-cli sync --resources products' or 'watch add' it first"})
			}
			continue
		}
		if r != "" && !strings.ContainsAny(r, "/ ") {
			add(productDoc{ProductID: r, Status: "unknown"})
			continue
		}
		missing = append(missing, watchSetItem{Status: "invalid", Error: fmt.Sprintf("%q is not a product id, ASIN or Amazon link", r)})
	}
	return found, missing
}

func newNovelWatchSetCmd(flags *rootFlags) *cobra.Command {
	var flagMarketplace, flagWhere, flagTargetRule string
	var flagTarget float64
	var flagInterval int
	var flagPause, flagResume, flagAlertOnDrop, flagClearTarget, flagApply bool

	cmd := &cobra.Command{
		Use:   "set [product-id-or-asin...]",
		Short: "Change target, interval, drop alerts or pause on many tracked products at once, with the monthly credit change shown first.",
		Long: `Use this command to change several tracked products in one go. Do NOT use it
for one product with known settings; 'products update' does that.

Select products by product id, ASIN or link, or with --where on the local
watchlist: drops (price under its first price), target (at or under its
target), paused, out_of_stock, broken (last check failed) or all. Without
--apply it prints the plan: each product's changes and the monthly credit
change (each scheduled check costs 1 credit; pausing saves them). --apply
sends one free PATCH per product that changes. --target-rule reads each
product's free history: pN:Dd is the N-th percentile of D days, -X% is X%
under the latest price. Fields already at the wanted value are not sent.`,
		Example: strings.Trim(`
  asin-pp-cli watch set --where out_of_stock --pause
  asin-pp-cli watch set --where all --interval-minutes 720 --apply
  asin-pp-cli watch set B09DFCB66S --target-rule p10:90d --apply --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":         "false",
			"pp:data-source":        "live",
			"pp:preview-happy-path": "true",
			"pp:happy-args":         "--where=all;--interval-minutes=1440",
			"pp:typed-exit-codes":   "0,2,4,5,7",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			// --dry-run prints the same offline plan as leaving out --apply;
			// with nothing to plan it falls back to the generic preview.
			if flags.dryRun {
				if len(args) == 0 && flagWhere == "" {
					return writeDryRun(cmd.OutOrStdout(), flags, "watch set")
				}
				flagApply = false
			}
			market, err := normalizeMarketplace(flagMarketplace)
			if err != nil {
				return err
			}
			if flagWhere != "" {
				ok := false
				for _, w := range watchWhereValues {
					ok = ok || w == flagWhere
				}
				if !ok {
					return usageErr(fmt.Errorf("invalid --where %q: use %s", flagWhere, strings.Join(watchWhereValues, ", ")))
				}
			}
			if (flagWhere == "") == (len(args) == 0) {
				return usageErr(fmt.Errorf("select products with arguments (ids, ASINs or links) or --where, not both"))
			}
			var ch watchSetChange
			if flagPause && flagResume {
				return usageErr(fmt.Errorf("use --pause or --resume, not both"))
			}
			if flagPause {
				ch.Pause = new(bool)
				*ch.Pause = true
			} else if flagResume {
				ch.Pause = new(bool)
			}
			if cmd.Flags().Changed("interval-minutes") {
				if !validInterval(flagInterval) {
					return usageErr(fmt.Errorf("invalid --interval-minutes %d: use 5, 30, 60, 360, 720 or 1440", flagInterval))
				}
				ch.Interval = &flagInterval
			}
			nTarget := 0
			if cmd.Flags().Changed("target") {
				if flagTarget <= 0 {
					return usageErr(fmt.Errorf("--target must be a positive price; use --clear-target to remove it"))
				}
				ch.Target = &flagTarget
				nTarget++
			}
			if flagClearTarget {
				ch.ClearTarget = true
				nTarget++
			}
			if ch.Rule, err = parseTargetRule(flagTargetRule); err != nil {
				return err
			}
			if ch.Rule != nil {
				nTarget++
			}
			if nTarget > 1 {
				return usageErr(fmt.Errorf("use one of --target, --target-rule and --clear-target"))
			}
			if cmd.Flags().Changed("alert-on-drop") {
				ch.AlertOnDrop = &flagAlertOnDrop
			}
			if ch.Pause == nil && ch.Interval == nil && nTarget == 0 && ch.AlertOnDrop == nil {
				return usageErr(fmt.Errorf("nothing to change: give --pause, --resume, --interval-minutes, --target, --target-rule, --clear-target or --alert-on-drop"))
			}

			var products []productDoc
			if db := asStoreIfPresent(cmd.Context()); db != nil {
				if products, err = localProducts(cmd.Context(), db); err != nil {
					return fmt.Errorf("reading the local watchlist: %w", err)
				}
			}
			v := watchSetView{Where: flagWhere, Items: []watchSetItem{}}
			var selected []productDoc
			if flagWhere != "" {
				for _, p := range products {
					if matchesWhere(p, flagWhere) {
						selected = append(selected, p)
					}
				}
				if len(products) == 0 {
					v.Note = "the local watchlist is empty; run 'asin-pp-cli sync --resources products' first"
				}
			} else {
				var missing []watchSetItem
				selected, missing = resolveWatchRefs(args, market, cmd.Flags().Changed("marketplace"), products)
				v.Items = append(v.Items, missing...)
				v.Failed += len(missing)
			}
			v.Matched = len(selected)

			itemsStart := len(v.Items)
			for _, p := range selected {
				it := watchSetItem{ProductID: p.ProductID, ASIN: p.ASIN, Marketplace: p.Marketplace, Title: p.title(), Status: "planned"}
				if p.Status == "unknown" {
					// Not in the local watchlist: send everything asked for;
					// the credit change is unknown.
					it.Changes = requestedChange(ch)
				} else {
					body, delta := planChange(p, ch)
					it.Changes, it.CreditsDelta = body, f64(delta)
					v.MonthlyCreditsDelta += delta
				}
				if ch.Rule != nil {
					it.Changes["target_price"] = "from " + ch.Rule.Raw
				}
				if len(it.Changes) == 0 {
					it.Status = "unchanged"
					v.Unchanged++
				}
				v.Items = append(v.Items, it)
			}
			v.MonthlyCreditsDelta = round2(v.MonthlyCreditsDelta)

			if !flagApply {
				if v.Note == "" {
					v.Note = fmt.Sprintf("preview only: %d product(s) matched, %d to change, %+.0f credits a month; add --apply to send the changes",
						v.Matched, v.Matched-v.Unchanged, v.MonthlyCreditsDelta)
				}
				return printWatchSet(cmd, flags, v)
			}
			v.Applied = true
			if v.Matched == 0 {
				if v.Note == "" {
					v.Note = "nothing to change"
				}
				if err := printWatchSet(cmd, flags, v); err != nil {
					return err
				}
				// Refs that are not in the watchlist count as failed: nothing
				// was changed for them, so the exit code must say so.
				if v.Failed > 0 {
					return apiErr(fmt.Errorf("%d product(s) could not be updated", v.Failed))
				}
				return nil
			}
			api, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workContext(cmd, flags)
			defer cancel()
			// The local copy can be stale, so every selected product gets the
			// full requested change, not only the ones that look different.
			v.Unchanged = 0
			var stopErr error
			for i := itemsStart; i < len(v.Items); i++ {
				it := &v.Items[i]
				if it.Status != "planned" && it.Status != "unchanged" {
					continue
				}
				it.Status, it.Changes = "planned", requestedChange(ch)
				if stopErr == nil && ctx.Err() != nil {
					stopErr = apiErr(fmt.Errorf("stopped: %w", ctx.Err()))
				}
				if stopErr != nil {
					it.Status = "not_attempted"
					continue
				}
				if ch.Rule != nil {
					delete(it.Changes, "target_price")
					if it.ASIN == "" {
						// Not in the local watchlist: read the product (free) for
						// its ASIN and marketplace.
						if raw, err := api.GetNoCache(ctx, "/products/"+url.PathEscape(it.ProductID), nil); err == nil {
							var p productDoc
							if json.Unmarshal(raw, &p) == nil {
								it.ASIN, it.Marketplace, it.Title = p.ASIN, p.Marketplace, p.title()
							}
						} else if bulkStop(err) {
							stopErr = classifyAPIErrorOnly(err)
							it.Status = "not_attempted"
							continue
						}
					}
					if it.ASIN == "" {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: --target-rule skipped for %s: its ASIN is unknown\n", it.ProductID)
					}
					if it.ASIN != "" {
						t, err := ruleTarget(ctx, api, ch.Rule, it.ASIN, firstNonEmptyStr(it.Marketplace, market))
						if err != nil {
							if bulkStop(err) {
								stopErr = classifyAPIErrorOnly(err)
								it.Status = "not_attempted"
								continue
							}
							fmt.Fprintf(cmd.ErrOrStderr(), "warning: no target for %s: %v\n", it.ASIN, strings.SplitN(err.Error(), "\n", 2)[0])
						} else if t != nil {
							it.Changes["target_price"] = *t
						}
					}
					if len(it.Changes) == 0 {
						it.Status, it.Error = "failed", "no target could be derived from --target-rule"
						v.Failed++
						continue
					}
				}
				raw, _, err := api.Patch(ctx, "/products/"+url.PathEscape(it.ProductID), it.Changes)
				if err != nil {
					if _, code, _ := asinAPIError(err); code == "paused_by_team" {
						it.Status, it.Error = "skipped", "paused by the Asin team; it cannot be changed"
						continue
					}
					it.Status, it.Error = "failed", strings.SplitN(err.Error(), "\n", 2)[0]
					v.Failed++
					if bulkStop(err) || ctx.Err() != nil {
						stopErr = classifyAPIErrorOnly(err)
					}
					continue
				}
				var p productDoc
				if json.Unmarshal(raw, &p) == nil && p.ASIN != "" {
					it.ASIN = p.ASIN
				}
				it.Status = "updated"
				v.Updated++
			}
			var sts []string
			for _, it := range v.Items {
				sts = append(sts, it.Status)
			}
			v.Note = fmt.Sprintf("%d updated, %d unchanged, %d failed", v.Updated, v.Unchanged, v.Failed)
			if n := countStatus(sts, "skipped"); n > 0 {
				v.Note += fmt.Sprintf(", %d skipped (paused by the Asin team)", n)
			}
			if n := countStatus(sts, "not_attempted"); n > 0 {
				v.Note += fmt.Sprintf(", %d not attempted", n)
			}
			if err := printWatchSet(cmd, flags, v); err != nil {
				return err
			}
			if stopErr != nil {
				return stopErr
			}
			if v.Failed > 0 {
				return apiErr(fmt.Errorf("%d product(s) could not be updated", v.Failed))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagMarketplace, "marketplace", "com", "Amazon store for bare ASINs: com, co.uk, de, fr, it, es, ca, co.jp, com.br, com.mx or in")
	cmd.Flags().StringVar(&flagWhere, "where", "", "Select from the local watchlist: drops, target, paused, out_of_stock, broken or all")
	cmd.Flags().BoolVar(&flagPause, "pause", false, "Stop checking (and charging for) the products")
	cmd.Flags().BoolVar(&flagResume, "resume", false, "Resume checking paused products")
	cmd.Flags().IntVar(&flagInterval, "interval-minutes", 1440, "Minutes between checks: 5, 30, 60, 360, 720 or 1440")
	cmd.Flags().Float64Var(&flagTarget, "target", 0, "Set this target price")
	cmd.Flags().StringVar(&flagTargetRule, "target-rule", "", "Target from history: pN:Dd (such as p10:90d) or -X% (such as -10%)")
	cmd.Flags().BoolVar(&flagClearTarget, "clear-target", false, "Remove the target price")
	cmd.Flags().BoolVar(&flagAlertOnDrop, "alert-on-drop", true, "Email on price drops and restocks (sent only when set)")
	cmd.Flags().BoolVar(&flagApply, "apply", false, "Send the changes (without it, only the plan is printed)")
	return cmd
}

func printWatchSet(cmd *cobra.Command, flags *rootFlags, v watchSetView) error {
	if wantsHumanTable(cmd.OutOrStdout(), flags) && !flags.csv && v.Note != "" {
		fmt.Fprintln(cmd.OutOrStdout(), v.Note)
	}
	rows := make([]map[string]any, 0, len(v.Items))
	for _, it := range v.Items {
		parts := make([]string, 0, len(it.Changes))
		for _, k := range []string{"paused", "interval_minutes", "target_price", "alert_on_drop"} {
			if val, ok := it.Changes[k]; ok {
				parts = append(parts, fmt.Sprintf("%s=%v", k, val))
			}
		}
		rows = append(rows, map[string]any{"product_id": it.ProductID, "asin": it.ASIN, "title": truncate(it.Title, 40),
			"changes": strings.Join(parts, " "), "credits_month": nullable(it.CreditsDelta), "status": it.Status, "error": it.Error})
	}
	return emitView(cmd, flags, v, rows, []string{"product_id", "asin", "title", "changes", "credits_month", "status", "error"}, "no product matched")
}
