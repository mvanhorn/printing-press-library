// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/internal/client"
)

type debtPoint struct {
	RequestedDate         string  `json:"requested_date,omitempty"`
	RecordDate            string  `json:"record_date"`
	TotalPublicDebt       float64 `json:"total_public_debt"`
	DebtHeldByPublic      float64 `json:"debt_held_by_public"`
	IntragovernmentalHold float64 `json:"intragovernmental_holdings"`
}

type debtChangeView struct {
	From          *debtPoint `json:"from,omitempty"`
	To            debtPoint  `json:"to"`
	Change        *float64   `json:"change,omitempty"`
	ChangePercent *float64   `json:"change_percent,omitempty"`
	Note          string     `json:"note,omitempty"`
}

// debtOnOrBefore returns the debt_to_penny row for the latest record_date
// on or before date (weekends and holidays have no row).
func debtOnOrBefore(ctx context.Context, c *client.Client, date string) (*debtPoint, error) {
	rows, err := fetchFiscalRows(ctx, c, pathDebtToPenny, map[string]string{
		"filter":     "record_date:lte:" + date,
		"sort":       "-record_date",
		"page[size]": "1",
	})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, notFoundErr(fmt.Errorf("no Debt to the Penny record on or before %s (data starts 1993-04-01)", date))
	}
	r := rows[0]
	p := &debtPoint{RequestedDate: date, RecordDate: r["record_date"]}
	var ok bool
	if p.TotalPublicDebt, ok = parseAmount(r["tot_pub_debt_out_amt"]); !ok {
		return nil, apiErr(fmt.Errorf("Debt to the Penny record %s has no total public debt value", p.RecordDate))
	}
	p.DebtHeldByPublic, _ = parseAmount(r["debt_held_public_amt"])
	p.IntragovernmentalHold, _ = parseAmount(r["intragov_hold_amt"])
	return p, nil
}

func newNovelDebtChangeCmd(flags *rootFlags) *cobra.Command {
	var flagFrom string
	var flagTo string

	cmd := &cobra.Command{
		Use:   "change",
		Short: "Total public debt on one or two dates, with weekends and holidays snapped to the prior business day",
		Long: strings.Trim(`
Total public debt outstanding (Debt to the Penny) on one or two dates, with the
dollar and percent change between them. Dates that fall on weekends or holidays
snap to the latest published record on or before that date. With no flags it
reports the latest figure; --to defaults to today.

Use this command for total public debt outstanding on or between dates.
Do NOT use this command for the statutory limit or headroom; use 'debt limit' instead.
`, "\n"),
		Example: strings.Trim(`
  us-treasury-fiscaldata-pp-cli debt change
  us-treasury-fiscaldata-pp-cli debt change --from 2025-01-01 --to 2025-12-31 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--from=2025-01-01;--to=2025-12-31"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "debt change")
			}
			toDate, err := resolveDateFlag("to", flagTo)
			if err != nil {
				return usageErr(err)
			}
			var fromDate string
			if strings.TrimSpace(flagFrom) != "" {
				if fromDate, err = resolveDateFlag("from", flagFrom); err != nil {
					return usageErr(err)
				}
				if fromDate > toDate {
					return usageErr(fmt.Errorf("--from (%s) is after --to (%s)", fromDate, toDate))
				}
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			to, err := debtOnOrBefore(ctx, c, toDate)
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			view := debtChangeView{To: *to}
			if fromDate == "" {
				view.Note = "latest figure only; pass --from YYYY-MM-DD to compute a change"
			} else {
				from, err := debtOnOrBefore(ctx, c, fromDate)
				if err != nil {
					return classifyAPIErrorOnly(err)
				}
				view.From = from
				change := round2(to.TotalPublicDebt - from.TotalPublicDebt)
				view.Change = &change
				if from.TotalPublicDebt != 0 {
					pct := round2((to.TotalPublicDebt - from.TotalPublicDebt) / from.TotalPublicDebt * 100)
					view.ChangePercent = &pct
				}
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "from", "to", "change", "change_percent", "note")
		},
	}
	cmd.Flags().StringVar(&flagFrom, "from", "", "Start date YYYY-MM-DD (snaps back to the latest record on or before it)")
	cmd.Flags().StringVar(&flagTo, "to", "", "End date YYYY-MM-DD (default today; snaps back to the latest record)")
	return cmd
}
