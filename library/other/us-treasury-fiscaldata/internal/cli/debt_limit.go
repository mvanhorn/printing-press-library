// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type debtLimitLine struct {
	Category    string  `json:"category"`
	Description string  `json:"description,omitempty"`
	Millions    float64 `json:"amount_millions"`
}

type debtLimitView struct {
	RequestedDate        string          `json:"requested_date"`
	RecordDate           string          `json:"record_date"`
	StatutoryLimit       *float64        `json:"statutory_limit_millions,omitempty"`
	DebtSubjectToLimit   float64         `json:"debt_subject_to_limit_millions"`
	Headroom             *float64        `json:"headroom_millions,omitempty"`
	HeadroomPercentLimit *float64        `json:"headroom_percent_of_limit,omitempty"`
	Lines                []debtLimitLine `json:"lines"`
	Note                 string          `json:"note,omitempty"`
}

func newNovelDebtLimitCmd(flags *rootFlags) *cobra.Command {
	var flagOn string

	cmd := &cobra.Command{
		Use:   "limit",
		Short: "Statutory debt limit, debt subject to it, and remaining headroom from the Daily Treasury Statement",
		Long: strings.Trim(`
Statutory debt limit, total public debt subject to the limit, and the remaining
headroom, from the Daily Treasury Statement "Debt Subject to Limit" table.
Debt subject to limit = debt held by the public + intragovernmental holdings
- debt not subject to limit + other debt subject to limit. Amounts are in
millions of dollars, as the Daily Treasury Statement publishes them.

Use this command for the statutory debt limit and remaining headroom.
Do NOT use this command for total public debt outstanding; use 'debt change' instead.
`, "\n"),
		Example: strings.Trim(`
  us-treasury-fiscaldata-pp-cli debt limit
  us-treasury-fiscaldata-pp-cli debt limit --on 2025-06-30 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "debt limit")
			}
			onDate, err := resolveDateFlag("on", flagOn)
			if err != nil {
				return usageErr(err)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			rows, err := fetchFiscalRows(ctx, c, pathDTSDebtLimit, map[string]string{
				"filter":     "record_date:lte:" + onDate,
				"sort":       "-record_date,src_line_nbr",
				"page[size]": "40",
			})
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			if len(rows) == 0 {
				return notFoundErr(fmt.Errorf("no Daily Treasury Statement debt-limit record on or before %s", onDate))
			}
			view := debtLimitView{RequestedDate: onDate, RecordDate: rows[0]["record_date"], Lines: []debtLimitLine{}}
			var public, intragov, notSubject, otherSubject float64
			sawLimit := false
			var unknown []string
			var limit float64
			for _, r := range rows {
				if r["record_date"] != view.RecordDate {
					break
				}
				amt, ok := parseAmount(r["close_today_bal"])
				if !ok {
					continue
				}
				desc := r["debt_catg_desc"]
				if strings.EqualFold(desc, "null") {
					desc = ""
				}
				label := r["debt_catg"]
				if desc != "" {
					label += ": " + desc
				}
				view.Lines = append(view.Lines, debtLimitLine{Category: label, Description: desc, Millions: amt})
				catg := strings.ToLower(strings.TrimSpace(r["debt_catg"]))
				catg = strings.TrimPrefix(strings.TrimPrefix(catg, "less "), "plus ")
				switch catg {
				case "debt held by the public":
					public += amt
				case "intragovernmental holdings":
					intragov += amt
				case "debt not subject to limit":
					notSubject += amt
				case "other debt subject to limit":
					otherSubject += amt
				case "statutory debt limit":
					limit = amt
					sawLimit = true
				default:
					unknown = append(unknown, r["debt_catg"])
				}
			}
			if len(unknown) > 0 {
				return apiErr(fmt.Errorf("unrecognized debt-limit categories on %s: %s; headroom not computed", view.RecordDate, strings.Join(unknown, ", ")))
			}
			view.DebtSubjectToLimit = public + intragov - notSubject + otherSubject
			if sawLimit {
				headroom := limit - view.DebtSubjectToLimit
				view.StatutoryLimit, view.Headroom = &limit, &headroom
				if limit != 0 {
					pct := round2(headroom / limit * 100)
					view.HeadroomPercentLimit = &pct
				}
			} else {
				view.Note = "no Statutory Debt Limit row on this date (the limit may have been suspended); headroom not computed"
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "record_date", "statutory_limit_millions", "debt_subject_to_limit_millions", "headroom_millions", "headroom_percent_of_limit", "note")
		},
	}
	cmd.Flags().StringVar(&flagOn, "on", "", "Date YYYY-MM-DD (default today; snaps back to the latest Daily Treasury Statement)")
	return cmd
}
