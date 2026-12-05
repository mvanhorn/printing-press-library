// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type adsbAirport struct {
	ICAO     string  `json:"icao"`
	IATA     string  `json:"iata,omitempty"`
	Name     string  `json:"name"`
	Location string  `json:"location,omitempty"`
	Country  string  `json:"countryiso2,omitempty"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	AltFeet  float64 `json:"alt_feet"`
}

type nearAirportRow struct {
	Hex        string   `json:"hex"`
	Flight     string   `json:"flight,omitempty"`
	Reg        string   `json:"registration,omitempty"`
	Type       string   `json:"type,omitempty"`
	AltBaro    any      `json:"alt_baro,omitempty"`
	AboveField *float64 `json:"ft_above_field,omitempty"`
	State      string   `json:"state"`
	DistanceNM *float64 `json:"distance_nm,omitempty"`
	Squawk     string   `json:"squawk,omitempty"`
	Flags      []string `json:"flags"`
}

type nearAirportResult struct {
	Airport  adsbAirport      `json:"airport"`
	RadiusNM int              `json:"radius_nm"`
	Count    int              `json:"count"`
	Aircraft []nearAirportRow `json:"aircraft"`
}

func newNovelNearAirportCmd(flags *rootFlags) *cobra.Command {
	var radius int
	var airborneOnly bool
	cmd := &cobra.Command{
		Use:   "near-airport <ICAO>",
		Short: "List traffic around an airport by ICAO code, with distance from the field and airborne or ground state.",
		Long: strings.Trim(`
Use this command to list all traffic around an airport by its ICAO code.
Do NOT use this command to filter for only military, privacy-flagged or emergency aircraft; use 'notable' instead.

Resolves the airport with the adsb.lol airport lookup, then queries aircraft
within --radius nautical miles of the field. Costs two API requests.`, "\n"),
		Example: strings.Trim(`
  adsb-lol-pp-cli near-airport KJFK --radius 15 --agent
  adsb-lol-pp-cli near-airport EGLL --airborne`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "icao=KJFK"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if err := validRadius(radius); err != nil {
				return usageErr(err)
			}
			if len(args) > 0 || !(dryRunOK(flags) && requiredInputWaived()) {
				if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("airport ICAO code is required, e.g. KJFK"))
				}
				if err := validateLookupArg("icao", args[0]); err != nil {
					return usageErr(err)
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "near-airport")
			}
			icao := strings.ToUpper(strings.TrimSpace(args[0]))
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			raw, err := c.Get(ctx, "/api/0/airport/"+url.PathEscape(icao), nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var ap adsbAirport
			if err := json.Unmarshal(raw, &ap); err != nil || (ap.Name == "" && ap.Lat == 0 && ap.Lon == 0) {
				return notFoundErr(fmt.Errorf("airport %q not found in adsb.lol airport data", icao))
			}
			ap.ICAO, ap.IATA, ap.Name = cleanRemote(ap.ICAO), cleanRemote(ap.IATA), cleanRemote(ap.Name)
			ap.Location, ap.Country = cleanRemote(ap.Location), cleanRemote(ap.Country)
			data, err := c.Get(ctx, pointPath("point", ap.Lat, ap.Lon, radius), nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			resp, err := parseAdsbV2(data)
			if err != nil {
				return err
			}
			rows := make([]nearAirportRow, 0, len(resp.AC))
			for _, a := range resp.AC {
				row := nearAirportRow{Hex: a.Hex, Flight: a.Flight, Reg: a.Reg, Type: a.Type, AltBaro: a.AltBaro,
					Squawk: a.Squawk, Flags: decodeDBFlags(a.DBFlags), State: "unknown"}
				if a.Lat != nil && a.Lon != nil {
					d := round1(haversineNM(ap.Lat, ap.Lon, *a.Lat, *a.Lon))
					row.DistanceNM = &d
				} else if a.Dst != nil {
					d := round1(*a.Dst)
					row.DistanceNM = &d
				}
				if alt, ground, ok := altitudeFeet(a.AltBaro); ok {
					if ground {
						row.State = "ground"
					} else {
						above := alt - ap.AltFeet
						row.AboveField = &above
						row.State = "airborne"
					}
				}
				if airborneOnly && row.State != "airborne" {
					continue
				}
				rows = append(rows, row)
			}
			sort.SliceStable(rows, func(i, j int) bool {
				if rows[i].DistanceNM == nil || rows[j].DistanceNM == nil {
					return rows[j].DistanceNM == nil && rows[i].DistanceNM != nil
				}
				return *rows[i].DistanceNM < *rows[j].DistanceNM
			})
			result := nearAirportResult{Airport: ap, RadiusNM: radius, Count: len(rows), Aircraft: rows}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), result, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s (%s), %d aircraft within %d nm\n", ap.ICAO, ap.Name, ap.Location, len(rows), radius)
			if len(rows) == 0 {
				return nil
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				dist := any("")
				if r.DistanceNM != nil {
					dist = *r.DistanceNM
				}
				table = append(table, map[string]any{"hex": r.Hex, "flight": r.Flight, "type": r.Type,
					"state": r.State, "alt_baro": r.AltBaro, "distance_nm": dist})
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().IntVar(&radius, "radius", 10, "Search radius around the airport in nautical miles (1-250)")
	cmd.Flags().BoolVar(&airborneOnly, "airborne", false, "Only list aircraft that report an airborne altitude")
	return cmd
}
