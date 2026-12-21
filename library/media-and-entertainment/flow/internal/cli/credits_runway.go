// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: what the current balance buys on each model.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
)

type runwayExpiry struct {
	RefreshAt       string `json:"refresh_at,omitempty"`
	RefreshIn       string `json:"refresh_in,omitempty"`
	AtRiskAtRefresh int    `json:"unused_at_refresh"`
	Rollover        string `json:"rollover"`
	Note            string `json:"note"`
}

type runwayReport struct {
	Balance            int          `json:"balance"`
	Tier               string       `json:"tier"`
	TierNote           string       `json:"tier_note,omitempty"`
	EntitlementsKnown  bool         `json:"entitlements_known"`
	Models             []runwayRow  `json:"models"`
	FreeModels         []string     `json:"free_models"`
	RetirementWarnings []string     `json:"retirement_warnings"`
	Expiry             runwayExpiry `json:"expiry"`
	Warnings           []string     `json:"warnings,omitempty"`
}

const runwayRolloverNote = "Flow does not document whether unused credits carry over at refresh. Free accounts get 50 credits a day, and a forum report (discuss.ai.google.dev/t/187021) describes 800 monthly credits expiring unused, so treat the whole balance as at risk at refresh_at."

func newNovelCreditsRunwayCmd(flags *rootFlags) *cobra.Command {
	var flagTier string
	var flagAll bool
	var flagModel string

	cmd := &cobra.Command{
		Use:   "runway",
		Short: "See how many seconds or clips your balance buys on each model you can use and how much is at risk at the next refresh; prices assume the top tier unless --tier is set.",
		Long: strings.Trim(`
See how many seconds or clips your balance buys on each model you can use and
how much is at risk at the next refresh; prices assume the top tier unless
--tier is set.

Reads the live balance (nzlxg), plan entitlements (yBhWQ) and model catalog
(HTrJv). Each row is one price point of one model; variants that share a
duration and price (text, image and reference to video) are folded together.
Your plan tier is not readable, so the default prices every variant at the
most expensive tier it is offered on; --tier picks one tier. Image models that
cost no credits are listed under free_models (they draw on a daily image
quota instead); free upscale steps such as 2K are not models and are left out.
The table hides price points the balance cannot buy even once (0 clips) and
says how many it hid; --all shows them. JSON keeps every row and marks each
with affordable.

Use this command to see what the current balance buys on each available model
and what expires at the next refresh. Do NOT use it to price a specific queue
file; use 'queue estimate' instead.`, "\n"),
		Example: strings.Trim(`
  flow-pp-cli credits runway --agent
  flow-pp-cli credits runway --model omni --tier 1
  flow-pp-cli credits runway --all --json --select models.model,models.duration_s,models.clips`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "credits runway")
			}
			if len(args) > 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("credits runway takes no arguments (got %q)", strings.Join(args, " ")))
			}
			tier, err := normalizeTier(flagTier)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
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
			var models []flowrpc.Model
			if err := flowRPC(ctx, c, "HTrJv", nil, &models); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			saveCatalogSnapshot(models)
			report := runwayReport{Balance: credits.Balance, Tier: tier}
			ent := entitlementSet{}
			var entRows []entitlementRow
			if err := flowRPC(ctx, c, "yBhWQ", nil, &entRows); err != nil {
				report.Warnings = append(report.Warnings, "plan entitlements could not be read ("+err.Error()+"); listing every available model")
			} else {
				ent = newEntitlementSet(entRows)
			}
			report.EntitlementsKnown = ent.known
			if tier == tierMax {
				report.TierNote = tierAssumptionNote
			}
			report.Models, report.FreeModels = buildRunway(credits.Balance, models, ent, runwayOptions{Tier: tier, All: flagAll, ModelFilter: flagModel})
			now := time.Now().UTC()
			report.RetirementWarnings = runwayRetirements(models, now)
			report.Expiry = runwayExpiry{RefreshAt: credits.RefreshAt, AtRiskAtRefresh: credits.Balance, Rollover: "unknown", Note: runwayRolloverNote}
			if t, ok := parseFlowTime(credits.RefreshAt); ok {
				report.Expiry.RefreshIn = humanDuration(t.Sub(now))
			}
			if flagModel != "" && len(report.Models) == 0 && len(report.FreeModels) == 0 {
				report.Warnings = append(report.Warnings, fmt.Sprintf("no usable model matches --model %q; add --all to include models your plan does not unlock", flagModel))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}
			return renderRunway(cmd, report, flagAll)
		},
	}
	cmd.Flags().StringVar(&flagTier, "tier", "max", "Plan tier to price at: 1, 2, 3, or max (most expensive offered tier, the default)")
	cmd.Flags().BoolVar(&flagAll, "all", false, "Include models that are unavailable or not in your plan's entitlements, and show price points above your balance in the table")
	cmd.Flags().StringVar(&flagModel, "model", "", "Only models whose name or family key contains this text (e.g. omni, veo)")
	return cmd
}

// runwayRetirements lists families retired or retiring within 30 days.
func runwayRetirements(models []flowrpc.Model, now time.Time) []string {
	out := make([]string, 0)
	for i := range models {
		m := &models[i]
		switch retirementState(m, now, 30*24*time.Hour) {
		case "retired":
			out = append(out, fmt.Sprintf("%s retired on %s", m.Name, m.RetiresOn))
		case "retiring_soon":
			out = append(out, fmt.Sprintf("%s retires on %s", m.Name, m.RetiresOn))
		}
	}
	return out
}

// runwayVisibleRows drops the rows the balance cannot buy once unless all is
// set, and says how many it dropped. JSON output never filters.
func runwayVisibleRows(rows []runwayRow, all bool) (shown []runwayRow, hidden int) {
	if all {
		return rows, 0
	}
	shown = make([]runwayRow, 0, len(rows))
	for _, row := range rows {
		if row.Affordable {
			shown = append(shown, row)
		} else {
			hidden++
		}
	}
	return shown, hidden
}

func renderRunway(cmd *cobra.Command, r runwayReport, showAll bool) error {
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "Balance: %d credits", r.Balance)
	if r.Expiry.RefreshAt != "" {
		fmt.Fprintf(w, " (next refresh %s, in %s)", sanitizeTerm(r.Expiry.RefreshAt), sanitizeTerm(r.Expiry.RefreshIn))
	}
	fmt.Fprintln(w)
	if r.TierNote != "" {
		fmt.Fprintf(w, "Tier: max (assumption: %s)\n", sanitizeTerm(r.TierNote))
	} else {
		fmt.Fprintf(w, "Tier: %s\n", sanitizeTerm(r.Tier))
	}
	fmt.Fprintln(w)
	shown, hidden := runwayVisibleRows(r.Models, showAll)
	if len(r.Models) == 0 {
		fmt.Fprintln(w, "No paid model variants match.")
	} else if len(shown) == 0 {
		fmt.Fprintln(w, "Your balance does not buy a clip on any paid model variant.")
	} else {
		tw := newTabWriter(w)
		fmt.Fprintln(tw, "MODEL\tDURATION\tRES\tCOST\tCLIPS\tSECONDS\tLEFTOVER")
		for _, row := range shown {
			dur := "-"
			if row.DurationSec > 0 {
				dur = fmt.Sprintf("%ds", row.DurationSec)
			}
			res := row.Resolution
			if res == "" {
				res = "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d\t%d\t%d\n", sanitizeTerm(row.Model), dur, sanitizeTerm(res), row.Cost, row.Clips, row.Seconds, row.Leftover)
		}
		_ = tw.Flush()
	}
	if hidden > 0 {
		noun := "options"
		if hidden == 1 {
			noun = "option"
		}
		fmt.Fprintf(w, "%d %s above your balance hidden (use --all)\n", hidden, noun)
	}
	if len(r.FreeModels) > 0 {
		fmt.Fprintf(w, "\nNo credit cost (daily image quota instead): %s\n", sanitizeTerm(strings.Join(r.FreeModels, ", ")))
	}
	for _, s := range r.RetirementWarnings {
		fmt.Fprintf(w, "warning: %s\n", sanitizeTerm(s))
	}
	for _, s := range r.Warnings {
		fmt.Fprintf(w, "warning: %s\n", sanitizeTerm(s))
	}
	fmt.Fprintf(w, "\nAt the next refresh: %d unused credits; rollover %s. %s\n", r.Expiry.AtRiskAtRefresh, r.Expiry.Rollover, r.Expiry.Note)
	return nil
}
