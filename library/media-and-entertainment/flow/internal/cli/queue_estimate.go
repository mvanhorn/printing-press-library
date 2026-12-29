// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: price and validate a queue file before handoff.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
)

type queueEstimateReport struct {
	File              string `json:"file"`
	ProjectID         string `json:"project_id,omitempty"`
	Tier              string `json:"tier"`
	TierNote          string `json:"tier_note,omitempty"`
	RefreshAt         string `json:"refresh_at,omitempty"`
	EntitlementsKnown bool   `json:"entitlements_known"`
	estimateSummary
	PricedItems  int            `json:"priced_items"`
	SkippedItems int            `json:"skipped_items"`
	Items        []estimateItem `json:"items"`
	Notes        []string       `json:"notes,omitempty"`
}

// readQueueForCommand loads a queue file, turning a missing or unreadable
// file into a usage error (exit 2).
func readQueueForCommand(cmd *cobra.Command, path string) (*QueueFile, error) {
	q, err := loadQueueFile(path)
	if err == nil {
		return q, nil
	}
	_ = cmd.Usage()
	if errors.Is(err, os.ErrNotExist) {
		return nil, usageErr(fmt.Errorf("queue file %s not found: pass the path of a queue file (create one with `flow-pp-cli queue add`)", path))
	}
	return nil, usageErr(fmt.Errorf("reading queue file %s: %w", path, err))
}

func newNovelQueueEstimateCmd(flags *rootFlags) *cobra.Command {
	var flagFile string
	var flagTier string
	var flagAllItems bool

	cmd := &cobra.Command{
		Use:   "estimate [file]",
		Short: "Price a prepared batch (queue file) against your live balance and catch retired models, plan gaps and bad durations before spending; prices assume the top tier unless --tier is set.",
		Long: strings.Trim(`
Price a prepared batch (queue file) against your live balance and catch
retired models, plan gaps and bad durations before spending; prices assume the
top tier unless --tier is set.

Takes the queue file as the first argument (or --file; default flow-queue.json).
Each pending item's model (a variant key such as macaron_cookie_t2v_6s, a
family key such as veo_3_1_lite, or a model name) and duration are resolved
against the live catalog (HTrJv) and priced as count x variant price. Items
are checked against plan entitlements (yBhWQ), retirement dates, offered
durations and the live balance (nzlxg). A model that matches several variants
at different prices (for example 720p and 360p) is reported as ambiguous with
its candidates rather than guessed. Findings never fail the command: it exits
0 with the report; only a missing or unreadable queue file is a usage error.

Use this command to price and validate a specific prepared queue file before
handing it off. Do NOT use it to see what the current balance buys in
general; use 'credits runway' instead.`, "\n"),
		Example: strings.Trim(`
  flow-pp-cli queue estimate shots.json --agent
  flow-pp-cli queue estimate shots.json --tier 1 --json --select affordable,total_credits,items_over_budget
  flow-pp-cli queue estimate --file flow-queue.json --all-items`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "file=testdata/dogfood-fixtures/queue-sample.json",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "queue estimate")
			}
			path, err := novelQueuePath(args, flagFile)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			tier, err := normalizeTier(flagTier)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			q, err := readQueueForCommand(cmd, path)
			if err != nil {
				return err
			}
			report := queueEstimateReport{File: path, ProjectID: q.ProjectID, Tier: tier, Items: make([]estimateItem, 0)}
			if tier == tierMax {
				report.TierNote = tierAssumptionNote
			}
			planned := make([]QueueItem, 0, len(q.Items))
			for _, it := range q.Items {
				if flagAllItems || it.Status == QueuePending {
					planned = append(planned, it)
				}
			}
			report.SkippedItems = len(q.Items) - len(planned)
			if report.SkippedItems > 0 {
				report.Notes = append(report.Notes, fmt.Sprintf("%d item(s) are not pending (already handed off or collected) and were not priced; add --all-items to price them too", report.SkippedItems))
			}

			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			var credits flowrpc.Credits
			if err := flowRPC(ctx, c, "nzlxg", nil, &credits); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			report.RefreshAt = credits.RefreshAt
			var models []flowrpc.Model
			if err := flowRPC(ctx, c, "HTrJv", nil, &models); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			saveCatalogSnapshot(models)
			ent := entitlementSet{}
			var entRows []entitlementRow
			if err := flowRPC(ctx, c, "yBhWQ", nil, &entRows); err != nil {
				report.Notes = append(report.Notes, "plan entitlements could not be read: "+err.Error())
			} else {
				ent = newEntitlementSet(entRows)
			}
			report.EntitlementsKnown = ent.known

			report.Items, report.estimateSummary = estimateQueue(planned, newPriceCatalog(models), ent, credits.Balance, tier, time.Now().UTC())
			report.PricedItems = len(planned) - report.UnpricedItems
			if len(q.Items) == 0 {
				report.Notes = append(report.Notes, "the queue file has no items")
			} else if len(planned) == 0 {
				report.Notes = append(report.Notes, "no pending items to price")
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}
			return renderQueueEstimate(cmd, report)
		},
	}
	cmd.Flags().StringVar(&flagFile, "file", "", "Queue file to price (alternative to the positional; default flow-queue.json)")
	cmd.Flags().StringVar(&flagTier, "tier", "max", "Plan tier to price at: 1, 2, 3, or max (most expensive offered tier, the default)")
	cmd.Flags().BoolVar(&flagAllItems, "all-items", false, "Also price items that are already handed off or collected")
	return cmd
}

func renderQueueEstimate(cmd *cobra.Command, r queueEstimateReport) error {
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "Queue %s: %d item(s) priced, %d unpriced, %d skipped\n", sanitizeTerm(r.File), r.PricedItems, r.UnpricedItems, r.SkippedItems)
	if r.TierNote != "" {
		fmt.Fprintf(w, "Tier: max (assumption: %s)\n", r.TierNote)
	} else {
		fmt.Fprintf(w, "Tier: %s\n", r.Tier)
	}
	if len(r.Items) > 0 {
		tw := newTabWriter(w)
		fmt.Fprintln(tw, "ITEM\tVARIANT\tCOUNT\tCOST\tRUNNING\tFINDINGS")
		for _, it := range r.Items {
			cost := "?"
			if it.Cost != nil {
				cost = fmt.Sprint(*it.Cost)
			} else if len(it.CostRange) == 2 {
				cost = fmt.Sprintf("%d-%d?", it.CostRange[0], it.CostRange[1])
			}
			variant := it.Variant
			if variant == "" {
				variant = it.Model
			}
			codes := make([]string, 0, len(it.Findings))
			for _, f := range it.Findings {
				if f.Severity != "info" {
					codes = append(codes, f.Code)
				}
			}
			fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%d\t%s\n", sanitizeTerm(it.ID), sanitizeTerm(variant), it.Count, cost, it.Running, strings.Join(codes, ","))
		}
		_ = tw.Flush()
		for _, it := range r.Items {
			for _, f := range it.Findings {
				if f.Severity != "info" {
					fmt.Fprintf(w, "  %s %s: %s\n", sanitizeTerm(it.ID), f.Severity, sanitizeTerm(f.Message))
				}
			}
		}
	}
	verdict := "unknown (" + r.AffordableReason + ")"
	if r.Affordable != nil {
		verdict = "fits"
		if !*r.Affordable {
			verdict = "does NOT fit"
		}
	}
	fmt.Fprintf(w, "\nTotal %d credits (upper bound %d) vs balance %d: %s; %d left after.\n", r.TotalCredits, r.TotalUpperBound, r.Balance, verdict, r.RemainingAfter)
	for _, n := range r.Notes {
		fmt.Fprintf(w, "note: %s\n", sanitizeTerm(n))
	}
	return nil
}
