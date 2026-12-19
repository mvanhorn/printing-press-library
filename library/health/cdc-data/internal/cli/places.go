// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: PLACES county health card (swc5-untb).
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type placesMeasure struct {
	MeasureID       string   `json:"measure_id"`
	Measure         string   `json:"measure"`
	Category        string   `json:"category"`
	Value           *float64 `json:"value"`
	Unit            string   `json:"unit"`
	LowCI           *float64 `json:"low_ci"`
	HighCI          *float64 `json:"high_ci"`
	RankInState     int      `json:"rank_in_state,omitempty"`
	CountiesInState int      `json:"counties_in_state,omitempty"`
	Year            string   `json:"year"`
}

func newNovelPlacesCmd(flags *rootFlags) *cobra.Command {
	var flagCounty, flagState, flagCategory, flagValueType string

	cmd := &cobra.Command{
		Use:   "places",
		Short: "Get one county's PLACES health measures as a single card, with its rank among counties in the same state.",
		Long: "Use this command for county-level health risk and outcome measures such as obesity, diabetes and smoking, from CDC PLACES\n" +
			"county data (swc5-untb). rank_in_state 1 means the highest value among the state's counties.\n" +
			"Do NOT use this command for death counts; use 'overdose' or 'covid' instead.",
		Example:     "  cdc-data-pp-cli places --county King --state WA --category 'Health Outcomes'",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if flagCounty == "" || flagState == "" {
				if dryRunOK(flags) && requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "places")
				}
				return usageErr(fmt.Errorf("--county and --state are required (e.g. --county King --state WA)"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "places")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			st := strings.ToUpper(flagState)
			base := "stateabbr=" + soqlString(st) + " AND datavaluetypeid=" + soqlString(flagValueType)
			if flagCategory != "" {
				base += " AND upper(category)=" + soqlString(strings.ToUpper(flagCategory))
			}
			county := strings.TrimSpace(flagCounty)
			if strings.HasSuffix(strings.ToLower(county), " county") {
				county = county[:len(county)-len(" county")]
			}
			rows, err := sodaRows(ctx, flags, datasetPlaces, map[string]string{
				"$where": base + " AND upper(locationname)=" + soqlString(strings.ToUpper(county)),
				"$limit": "500",
			})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(rows) == 0 {
				return notFoundErr(fmt.Errorf("no PLACES rows for county %q in %s; check spelling with: cdc-data-pp-cli values %s --column locationname", county, st, datasetPlaces))
			}
			locations := map[string]bool{}
			for _, r := range rows {
				locations[cellString(r["locationid"])] = true
			}
			if len(locations) > 1 {
				return usageErr(fmt.Errorf("county name %q matches %d places in %s (e.g. a county and an independent city); PLACES cannot disambiguate by name", county, len(locations), st))
			}
			all, err := sodaRows(ctx, flags, datasetPlaces, map[string]string{
				"$select": "measureid,locationname,data_value",
				"$where":  base + " AND data_value IS NOT NULL",
				"$limit":  "50000",
			})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			byMeasure := map[string][]float64{}
			for _, r := range all {
				if v, ok := cellFloat(r["data_value"]); ok {
					m := cellString(r["measureid"])
					byMeasure[m] = append(byMeasure[m], v)
				}
			}
			out := make([]placesMeasure, 0, len(rows))
			for _, r := range rows {
				m := placesMeasure{
					MeasureID: cellString(r["measureid"]), Measure: cellString(r["short_question_text"]), Category: cellString(r["category"]),
					Value: optFloat(r["data_value"]), Unit: cellString(r["data_value_unit"]), LowCI: optFloat(r["low_confidence_limit"]),
					HighCI: optFloat(r["high_confidence_limit"]), Year: cellString(r["year"]),
				}
				if m.Value != nil {
					vals := byMeasure[m.MeasureID]
					rank := 1
					for _, v := range vals {
						if v > *m.Value {
							rank++
						}
					}
					m.RankInState, m.CountiesInState = rank, len(vals)
				}
				out = append(out, m)
			}
			sort.Slice(out, func(a, b int) bool {
				if out[a].Category != out[b].Category {
					return out[a].Category < out[b].Category
				}
				return out[a].MeasureID < out[b].MeasureID
			})
			return emitNovel(cmd, flags, out)
		},
	}
	cmd.Flags().StringVar(&flagCounty, "county", "", "County name, e.g. King (the word County is optional)")
	cmd.Flags().StringVar(&flagState, "state", "", "Two-letter state code, e.g. WA")
	cmd.Flags().StringVar(&flagCategory, "category", "", "Measure category, e.g. 'Health Outcomes', 'Prevention', 'Health Risk Behaviors', 'Disability'")
	cmd.Flags().StringVar(&flagValueType, "value-type", "CrdPrv", "Estimate type: CrdPrv (crude prevalence) or AgeAdjPrv (age-adjusted)")
	return cmd
}
