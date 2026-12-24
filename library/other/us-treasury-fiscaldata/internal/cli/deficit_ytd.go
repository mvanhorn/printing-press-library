// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var fiscalMonths = map[string]bool{
	"october": true, "november": true, "december": true, "january": true,
	"february": true, "march": true, "april": true, "may": true, "june": true,
	"july": true, "august": true, "september": true,
}

type fyTotals struct {
	FiscalYear string   `json:"fiscal_year"`
	Months     []string `json:"months"`
	Receipts   float64  `json:"receipts"`
	Outlays    float64  `json:"outlays"`
	Deficit    float64  `json:"deficit"`
}

type deficitYTDView struct {
	RecordDate     string   `json:"record_date"`
	Current        fyTotals `json:"current"`
	PriorSameSpan  fyTotals `json:"prior_same_span"`
	DeficitChange  float64  `json:"deficit_change"`
	ReceiptsChange float64  `json:"receipts_change"`
	OutlaysChange  float64  `json:"outlays_change"`
	Note           string   `json:"note,omitempty"`
}

type mtsSection struct {
	fy   string
	rows []map[string]string
}

func newNovelDeficitYtdCmd(flags *rootFlags) *cobra.Command {
	var flagFY int

	cmd := &cobra.Command{
		Use:   "ytd",
		Short: "Fiscal year-to-date receipts, outlays and deficit next to the same months of the prior fiscal year",
		Long: strings.Trim(`
Reads Monthly Treasury Statement table 1 for the latest month published in the
fiscal year (federal fiscal years start October 1), sums receipts, outlays and
the deficit from October through that month, and compares them with the same
months of the prior fiscal year. Deficit is outlays minus receipts (negative
means a surplus). Amounts are in dollars.
`, "\n"),
		Example: strings.Trim(`
  us-treasury-fiscaldata-pp-cli deficit ytd
  us-treasury-fiscaldata-pp-cli deficit ytd --fy 2025 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "deficit ytd")
			}
			if cmd.Flags().Changed("fy") && (flagFY < 2016 || flagFY > 2100) {
				return usageErr(fmt.Errorf("--fy must be a fiscal year from 2016 on, got %d", flagFY))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			latestParams := map[string]string{"fields": "record_date,record_fiscal_year", "sort": "-record_date", "page[size]": "1"}
			if cmd.Flags().Changed("fy") {
				latestParams["filter"] = "record_fiscal_year:eq:" + strconv.Itoa(flagFY)
			}
			latest, err := fetchFiscalRows(ctx, c, pathMTSTable1, latestParams)
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			if len(latest) == 0 {
				if cmd.Flags().Changed("fy") {
					return notFoundErr(fmt.Errorf("no Monthly Treasury Statement published for fiscal year %d yet", flagFY))
				}
				return notFoundErr(fmt.Errorf("no Monthly Treasury Statement published yet"))
			}
			recordDate, fy := latest[0]["record_date"], latest[0]["record_fiscal_year"]
			rows, err := fetchFiscalRows(ctx, c, pathMTSTable1, map[string]string{
				"filter":     "record_date:eq:" + recordDate,
				"page[size]": "500",
			})
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			sort.SliceStable(rows, func(i, j int) bool {
				a, _ := strconv.Atoi(rows[i]["line_code_nbr"])
				b, _ := strconv.Atoi(rows[j]["line_code_nbr"])
				return a < b
			})
			var sections []mtsSection
			for _, r := range rows {
				desc := strings.TrimSpace(r["classification_desc"])
				if strings.HasPrefix(desc, "FY ") && r["sequence_level_nbr"] == "1" {
					sections = append(sections, mtsSection{fy: strings.TrimPrefix(desc, "FY ")})
					continue
				}
				if len(sections) > 0 && fiscalMonths[strings.ToLower(desc)] {
					sections[len(sections)-1].rows = append(sections[len(sections)-1].rows, r)
				}
			}
			priorFY := ""
			if n, err := strconv.Atoi(fy); err == nil {
				priorFY = strconv.Itoa(n - 1)
			}
			var cur, prior *mtsSection
			for i := range sections {
				switch sections[i].fy {
				case fy:
					cur = &sections[i]
				case priorFY:
					prior = &sections[i]
				}
			}
			if cur == nil || len(cur.rows) == 0 {
				return apiErr(fmt.Errorf("Monthly Treasury Statement table 1 for %s has no FY %s month rows; the table layout may have changed", recordDate, fy))
			}
			sum := func(fyLabel string, rs []map[string]string) fyTotals {
				t := fyTotals{FiscalYear: fyLabel, Months: []string{}}
				for _, r := range rs {
					rec, _ := parseAmount(r["current_month_gross_rcpt_amt"])
					out, _ := parseAmount(r["current_month_gross_outly_amt"])
					t.Receipts += rec
					t.Outlays += out
					t.Months = append(t.Months, r["classification_desc"])
				}
				t.Receipts, t.Outlays = round2(t.Receipts), round2(t.Outlays)
				t.Deficit = round2(t.Outlays - t.Receipts)
				return t
			}
			view := deficitYTDView{RecordDate: recordDate, Current: sum(fy, cur.rows)}
			if prior != nil {
				n := len(cur.rows)
				if n > len(prior.rows) {
					n = len(prior.rows)
				}
				view.PriorSameSpan = sum(priorFY, prior.rows[:n])
				view.DeficitChange = round2(view.Current.Deficit - view.PriorSameSpan.Deficit)
				view.ReceiptsChange = round2(view.Current.Receipts - view.PriorSameSpan.Receipts)
				view.OutlaysChange = round2(view.Current.Outlays - view.PriorSameSpan.Outlays)
			} else {
				view.PriorSameSpan = fyTotals{FiscalYear: priorFY, Months: []string{}}
				view.Note = "prior fiscal year months not present in this statement; comparison omitted"
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "record_date", "current", "prior_same_span", "deficit_change", "receipts_change", "outlays_change", "note")
		},
	}
	cmd.Flags().IntVar(&flagFY, "fy", 0, "Fiscal year (e.g. 2026 = Oct 2025 to Sep 2026); default is the latest published")
	return cmd
}
