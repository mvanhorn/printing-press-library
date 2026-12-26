// Copyright 2026 mikesnowbie and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// Validates the plan against the YNAB API, then saves its id locally.

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/other/ynab/internal/cliutil"
)

type plansUseResult struct {
	PlanID    string `json:"plan_id"`
	Validated bool   `json:"validated"`
	Saved     bool   `json:"saved"`
	SavedTo   string `json:"saved_to,omitempty"`
	Note      string `json:"note,omitempty"`
}

func newNovelPlansUseCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "use <plan-id>",
		Short: "Store a validated default plan so commands stop guessing with last-used when you have several plans.",
		Long: `Validate a plan id against YNAB and save it as the default for the commands
that take --plan (export balances, accounts reconcile, payees profile,
categories spending, transactions triage). Pass "last-used" to pin whichever
plan YNAB last opened. Only the plan id is stored, never the plan name.`,
		Example: "  ynab-pp-cli plans use 00000000-0000-0000-0000-000000000000",
		Annotations: map[string]string{
			"pp:data-source":       "live",
			"mcp:read-only":        "false",
			"pp:happy-args":        "plan-id=last-used",
			"pp:verified-by-proof": "plans-use-lifecycle.md",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "plans use")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("missing required argument <plan-id>\nUsage: %s <plan-id>", cmd.CommandPath()))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.GetWithHeadersNoCache(ctx, replacePathParam("/plans/{plan_id}", "plan_id", strings.TrimSpace(args[0])), nil, nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var env struct {
				Data struct {
					Plan struct {
						ID string `json:"id"`
					} `json:"plan"`
				} `json:"data"`
			}
			if err := json.Unmarshal(ynabAsEnvelope(raw), &env); err != nil || env.Data.Plan.ID == "" {
				return fmt.Errorf("YNAB returned no plan id for %q", args[0])
			}
			res := plansUseResult{PlanID: env.Data.Plan.ID, Validated: true}
			if cliutil.IsDogfoodEnv() {
				res.Note = "dogfood run: validated only, nothing saved"
			} else {
				path, err := writeStoredPlanID(env.Data.Plan.ID)
				if err != nil {
					return fmt.Errorf("saving default plan: %w", err)
				}
				res.Saved = true
				res.SavedTo = path
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			if res.Saved {
				fmt.Fprintf(cmd.OutOrStdout(), "Default plan saved: %s\n", res.PlanID)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "Plan %s is valid (%s)\n", res.PlanID, res.Note)
			}
			return nil
		},
	}
	return cmd
}
