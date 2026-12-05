// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type notableRow struct {
	Hex        string   `json:"hex"`
	Reasons    []string `json:"reasons"`
	Flight     string   `json:"flight,omitempty"`
	Reg        string   `json:"registration,omitempty"`
	Type       string   `json:"type,omitempty"`
	Squawk     string   `json:"squawk,omitempty"`
	AltBaro    any      `json:"alt_baro,omitempty"`
	DistanceNM *float64 `json:"distance_nm,omitempty"`
	Lat        *float64 `json:"lat,omitempty"`
	Lon        *float64 `json:"lon,omitempty"`
}

// notableReasons explains why an aircraft is worth surfacing.
func notableReasons(a adsbAircraft, types map[string]bool) []string {
	reasons := decodeDBFlags(a.DBFlags)
	if m := squawkMeaning(a.Squawk); m != "" {
		reasons = append(reasons, "squawk "+a.Squawk+" ("+m+")")
	} else if a.Emergency != "" && a.Emergency != "none" {
		reasons = append(reasons, "emergency "+a.Emergency)
	}
	if len(types) > 0 && types[strings.ToUpper(a.Type)] {
		reasons = append(reasons, "type "+strings.ToUpper(a.Type))
	}
	return reasons
}

func newNovelNotableCmd(flags *rootFlags) *cobra.Command {
	var lat, lon float64
	var radius int
	var typesCSV string
	cmd := &cobra.Command{
		Use:   "notable",
		Short: "Find military, privacy-flagged, emergency or chosen-type aircraft near a location.",
		Long: strings.Trim(`
Use this command to find military, privacy-flagged, emergency or chosen-type aircraft near a location.
Do NOT use this command for a global emergency sweep; use 'emergencies' instead.
Do NOT use it to list all traffic at an airport; use 'near-airport' instead.

Makes one point query and keeps aircraft whose adsb.lol database flags mark them
military, interesting, PIA or LADD, that squawk 7500/7600/7700 or declare an
emergency, or whose type matches --types. Coordinates are float flags, so
negative values work: --lon=-77.04.`, "\n"),
		Example: strings.Trim(`
  adsb-lol-pp-cli notable --lat 38.9 --lon=-77.0 --radius 60 --agent
  adsb-lol-pp-cli notable --lat 51.47 --lon=-0.45 --types C17,K35R,B52`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--lat=38.9;--lon=-77.0;--radius=60"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if err := validRadius(radius); err != nil {
				return usageErr(err)
			}
			latSet := cmd.Flags().Changed("lat")
			lonSet := cmd.Flags().Changed("lon")
			if latSet || lonSet || !(dryRunOK(flags) && requiredInputWaived()) {
				if !latSet || !lonSet {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("--lat and --lon are required"))
				}
				if err := validLatLon(lat, lon); err != nil {
					return usageErr(err)
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "notable")
			}
			types := map[string]bool{}
			for _, t := range strings.Split(typesCSV, ",") {
				if t = strings.ToUpper(strings.TrimSpace(t)); t != "" {
					types[t] = true
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			data, err := c.Get(ctx, pointPath("point", lat, lon, radius), nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			resp, err := parseAdsbV2(data)
			if err != nil {
				return err
			}
			rows := make([]notableRow, 0)
			for _, a := range resp.AC {
				reasons := notableReasons(a, types)
				if len(reasons) == 0 {
					continue
				}
				row := notableRow{Hex: a.Hex, Reasons: reasons, Flight: a.Flight, Reg: a.Reg, Type: a.Type,
					Squawk: a.Squawk, AltBaro: a.AltBaro, Lat: a.Lat, Lon: a.Lon}
				if a.Lat != nil && a.Lon != nil {
					d := round1(haversineNM(lat, lon, *a.Lat, *a.Lon))
					row.DistanceNM = &d
				}
				rows = append(rows, row)
			}
			sort.SliceStable(rows, func(i, j int) bool {
				if rows[i].DistanceNM == nil || rows[j].DistanceNM == nil {
					return rows[j].DistanceNM == nil && rows[i].DistanceNM != nil
				}
				return *rows[i].DistanceNM < *rows[j].DistanceNM
			})
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No notable aircraft among %d within %d nm.\n", len(resp.AC), radius)
				return nil
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				dist := any("")
				if r.DistanceNM != nil {
					dist = *r.DistanceNM
				}
				table = append(table, map[string]any{"hex": r.Hex, "reasons": strings.Join(r.Reasons, "; "),
					"flight": r.Flight, "reg": r.Reg, "type": r.Type, "distance_nm": dist})
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().Float64Var(&lat, "lat", 0, "Latitude of the center point in decimal degrees")
	cmd.Flags().Float64Var(&lon, "lon", 0, "Longitude of the center point in decimal degrees (use --lon=-77.0 for west)")
	cmd.Flags().IntVar(&radius, "radius", 50, "Search radius in nautical miles (1-250)")
	cmd.Flags().StringVar(&typesCSV, "types", "", "Comma-separated ICAO type codes to also flag, e.g. C17,B52")
	return cmd
}
