// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// distanceSharedFields are the admin areas compared between two postcodes.
var distanceSharedFields = []string{
	"country", "region", "admin_county", "admin_district", "admin_ward",
	"parish", "parliamentary_constituency_2024", "outcode",
}

type distanceView struct {
	From       string            `json:"from"`
	To         string            `json:"to"`
	Distance   float64           `json:"distance"`
	Unit       string            `json:"unit"`
	Km         float64           `json:"km"`
	Miles      float64           `json:"miles"`
	SharedArea map[string]string `json:"shared_areas"`
}

func newNovelDistanceCmd(flags *rootFlags) *cobra.Command {
	var flagUnit string

	cmd := &cobra.Command{
		Use:   "distance <postcode-a> <postcode-b>",
		Short: "Straight-line distance between two postcodes and which admin areas they share.",
		Long: strings.Trim(`
Straight-line (great-circle) distance between two UK postcodes, computed from
their postcodes.io coordinates, plus the admin areas both postcodes fall in
(region, district, ward, parish, constituency, outcode). Not a driving distance.

Use this command for the distance between exactly two postcodes. Do NOT use it
to rank one postcode against a list of locations; use 'closest' instead.`, "\n"),
		Example: strings.Trim(`
  postcodes-io-pp-cli distance "SW1A 2AA" "EH1 2NG" --unit mi
  postcodes-io-pp-cli distance SW1A2AA SW1A1AA --agent --select km,shared_areas`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "a=SW1A2AA;b=EH12NG",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "distance")
			}
			if len(args) != 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("distance takes exactly two postcodes, got %d", len(args)))
			}
			unit := strings.ToLower(flagUnit)
			if unit != "km" && unit != "mi" {
				return usageErr(fmt.Errorf("--unit must be km or mi, got %q", flagUnit))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			found, err := bulkLookup(cmd.Context(), c, args)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			a, b := found[args[0]], found[args[1]]
			for i, rec := range []map[string]any{a, b} {
				if rec == nil {
					return notFoundErr(fmt.Errorf("postcode %q not found; run 'postcodes-io-pp-cli check %s' for details", args[i], args[i]))
				}
			}
			latA, okA1 := floatField(a, "latitude")
			lonA, okA2 := floatField(a, "longitude")
			latB, okB1 := floatField(b, "latitude")
			lonB, okB2 := floatField(b, "longitude")
			for i, ok := range []bool{okA1 && okA2, okB1 && okB2} {
				if !ok {
					return notFoundErr(fmt.Errorf("postcode %q has no coordinates (postcodes.io returns null lat/lon for some non-geographic postcodes)", args[i]))
				}
			}
			km := haversineKm(latA, lonA, latB, lonB)
			view := distanceView{
				From:       fieldString(a, "postcode"),
				To:         fieldString(b, "postcode"),
				Unit:       unit,
				Km:         round2(km),
				Miles:      round2(km / kmPerMile),
				SharedArea: map[string]string{},
			}
			view.Distance = view.Km
			if unit == "mi" {
				view.Distance = view.Miles
			}
			for _, f := range distanceSharedFields {
				va, vb := fieldString(a, f), fieldString(b, f)
				if va != "" && va == vb {
					view.SharedArea[f] = va
				}
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s -> %s: %.2f %s (%.2f km)\n", view.From, view.To, view.Distance, unit, view.Km)
				for _, k := range sortedKeys(view.SharedArea) {
					fmt.Fprintf(cmd.OutOrStdout(), "  shared %s: %s\n", k, view.SharedArea[k])
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&flagUnit, "unit", "km", "Distance unit for the distance field: km or mi")
	return cmd
}
