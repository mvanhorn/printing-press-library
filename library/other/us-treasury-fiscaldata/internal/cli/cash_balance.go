// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

const tgaClosingLabel = "Treasury General Account (TGA) Closing Balance"

type cashBalanceRow struct {
	RecordDate string   `json:"record_date"`
	Millions   float64  `json:"closing_balance_millions"`
	Change     *float64 `json:"change_millions,omitempty"`
}

type cashBalanceView struct {
	Account string           `json:"account"`
	Days    []cashBalanceRow `json:"days"`
}

func newNovelCashBalanceCmd(flags *rootFlags) *cobra.Command {
	var flagOn string
	var flagDays int

	cmd := &cobra.Command{
		Use:   "balance",
		Short: "Treasury General Account closing balance by day with the day-over-day change",
		Long: strings.Trim(`
Treasury General Account (TGA) closing balance from the Daily Treasury
Statement operating cash balance table, newest first, with the change from the
prior published day. Amounts are in millions of dollars.

Use this command for Treasury General Account cash.
Do NOT use this command for debt-limit headroom; use 'debt limit' instead.
`, "\n"),
		Example: strings.Trim(`
  us-treasury-fiscaldata-pp-cli cash balance
  us-treasury-fiscaldata-pp-cli cash balance --days 10 --on 2025-07-15 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cash balance")
			}
			onDate, err := resolveDateFlag("on", flagOn)
			if err != nil {
				return usageErr(err)
			}
			if flagDays < 1 || flagDays > 365 {
				return usageErr(fmt.Errorf("--days must be between 1 and 365, got %d", flagDays))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// One extra day so the oldest row also gets a change value.
			rows, err := fetchFiscalRows(ctx, c, pathDTSCashBalance, map[string]string{
				"filter":     "account_type:eq:" + tgaClosingLabel + ",record_date:lte:" + onDate,
				"sort":       "-record_date",
				"page[size]": strconv.Itoa(flagDays + 1),
			})
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			if len(rows) == 0 {
				return notFoundErr(fmt.Errorf("no TGA closing balance on or before %s (this row label starts in October 2021)", onDate))
			}
			vals := make([]cashBalanceRow, 0, len(rows))
			for _, r := range rows {
				// The DTS publishes the closing balance in open_today_bal for this row.
				amt, ok := parseAmount(r["close_today_bal"])
				if !ok {
					amt, ok = parseAmount(r["open_today_bal"])
				}
				if !ok {
					continue
				}
				vals = append(vals, cashBalanceRow{RecordDate: r["record_date"], Millions: amt})
			}
			for i := 0; i+1 < len(vals); i++ {
				d := vals[i].Millions - vals[i+1].Millions
				vals[i].Change = &d
			}
			if len(vals) > flagDays {
				vals = vals[:flagDays]
			}
			view := cashBalanceView{Account: tgaClosingLabel, Days: vals}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "account", "days")
		},
	}
	cmd.Flags().StringVar(&flagOn, "on", "", "Latest date YYYY-MM-DD to include (default today)")
	cmd.Flags().IntVar(&flagDays, "days", 5, "Number of published days to return, newest first")
	return cmd
}
