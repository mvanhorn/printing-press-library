// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

type rxStrengthRow struct {
	DisplayName  string `json:"display_name"`
	StrengthForm string `json:"strength_form"`
	RXCUI        string `json:"rxcui"`
	SXDGRXCUI    string `json:"sxdg_rxcui,omitempty"`
}

type rxExpandView struct {
	Drug        string          `json:"drug"`
	Rows        []rxStrengthRow `json:"rows"`
	Ingredients []nlm.Item      `json:"ingredients"`
	Note        string          `json:"note,omitempty"`
}

func newNovelRxtermsExpandCmd(flags *rootFlags) *cobra.Command {
	var max int
	cmd := &cobra.Command{
		Use:   "expand <query>",
		Short: "Get one row per strength and form with its RXCUI for a drug name.",
		Long: "Search RxTerms for a drug and turn its parallel strength/form and RXCUI lists into one row per strength, " +
			"plus matching prescribable ingredients from the drug_ingredients table (generic names match; brand names usually do not).",
		Example: strings.Trim(`
  nlm-clinical-tables-pp-cli rxterms expand lipitor --agent
  nlm-clinical-tables-pp-cli rxterms expand metformin --max 3`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "query=lipitor"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rxterms expand")
			}
			drug := strings.TrimSpace(strings.Join(args, " "))
			if drug == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<drug> is required"))
			}
			if max < 1 || max > 100 {
				return usageErr(fmt.Errorf("--max must be between 1 and 100"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			rx, _ := nlm.Lookup("rxterms")
			res, err := nlmSearch(ctx, c, rx, map[string]string{"terms": drug, "maxList": itoa(max), "ef": "STRENGTHS_AND_FORMS,RXCUIS,SXDG_RXCUI"})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			view := rxExpandView{Drug: drug, Rows: expandRxRows(res.Items), Ingredients: make([]nlm.Item, 0)}
			ing, _ := nlm.Lookup("drug-ingredients")
			if ires, err := nlmSearch(ctx, c, ing, map[string]string{"terms": drug, "maxList": "5"}); err == nil {
				view.Ingredients = ires.Items
				if len(view.Ingredients) == 0 && len(view.Rows) > 0 {
					view.Note = "no ingredient matched the name as typed; brand names (e.g. Lipitor) do not match the ingredient table, so search the generic name (e.g. atorvastatin)"
				}
			} else {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: ingredient lookup failed: %v\n", err)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Rows) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No RxTerms entries found for %q.\n", drug)
				return nil
			}
			for _, r := range view.Rows {
				fmt.Fprintf(cmd.OutOrStdout(), "%-40s %-24s %s\n", r.DisplayName, r.StrengthForm, r.RXCUI)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&max, "max", 5, "Maximum RxTerms drug/route entries to expand (1-100)")
	return cmd
}

// expandRxRows zips each item's STRENGTHS_AND_FORMS and RXCUIS lists into rows.
func expandRxRows(items []nlm.Item) []rxStrengthRow {
	rows := make([]rxStrengthRow, 0)
	for _, it := range items {
		name, _ := it["DISPLAY_NAME"].(string)
		if name == "" {
			name = it.Code()
		}
		strengths := toStrings(it["STRENGTHS_AND_FORMS"])
		cuis := toStrings(it["RXCUIS"])
		sxdg := fmt.Sprint(firstNonNil(it["SXDG_RXCUI"]))
		for i, s := range strengths {
			row := rxStrengthRow{DisplayName: name, StrengthForm: strings.TrimSpace(s), SXDGRXCUI: sxdg}
			if i < len(cuis) {
				row.RXCUI = cuis[i]
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func toStrings(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

func firstNonNil(v any) any {
	if v == nil {
		return ""
	}
	return v
}
