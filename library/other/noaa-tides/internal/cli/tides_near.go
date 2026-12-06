// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: next highs and lows at the nearest tide station.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type tidesNearResult struct {
	Station       catalogStation   `json:"station"`
	CatalogSource string           `json:"catalog_source"`
	Begin         string           `json:"begin"`
	Days          int              `json:"days"`
	TimeZone      string           `json:"time_zone"`
	Datum         string           `json:"datum"`
	Units         string           `json:"units"`
	Predictions   []noaaRow        `json:"predictions"`
	Alternatives  []catalogStation `json:"alternatives,omitempty"`
}

func newNovelTidesNearCmd(flags *rootFlags) *cobra.Command {
	var lat, lon float64
	var date, tideType, datum, units string
	var days int
	var refresh bool

	cmd := &cobra.Command{
		Use:   "near",
		Short: "Get the next highs and lows at the closest tide station to a coordinate, with station name and distance.",
		Long: strings.Trim(`
Find the closest NOAA tide prediction station to --lat/--lon and return its
high and low tide predictions (local standard/daylight time) for the chosen
day range, with the station name and distance.

Use this command for upcoming highs/lows near a coordinate. Do NOT use it just
to list stations; use 'stations near' instead.

The station catalog is fetched once per week from the NOAA Metadata API and
kept in the local store; --refresh forces a new fetch.`, "\n"),
		Example: strings.Trim(`
  noaa-tides-pp-cli tides near --lat 38.0 --lon -122.97 --date tomorrow --agent
  noaa-tides-pp-cli tides near --lat 40.70 --lon -74.01 --days 3 --type L`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--lat=37.81;--lon=-122.47;--days=1",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if !cmd.Flags().Changed("lat") || !cmd.Flags().Changed("lon") {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--lat and --lon are required")))
			}
			if err := validLatLon(lat, lon); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if days < 1 || days > 31 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--days must be between 1 and 31")))
			}
			tideType = strings.ToUpper(strings.TrimSpace(tideType))
			if tideType != "" && tideType != "H" && tideType != "L" {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--type must be H or L")))
			}
			if err := checkDatum(datum); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if err := checkUnits(units); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			start, err := resolveStartDate(date, time.Now())
			if err != nil {
				return dryRunValidationErr(cmd, flags, usageErr(err))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tides near")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			catalog, source, err := loadStationCatalog(ctx, flags, "tidepredictions", refresh)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(catalog) == 0 {
				return notFoundErr(fmt.Errorf("NOAA returned no tide prediction stations"))
			}
			nearest := nearestStations(catalog, lat, lon, 4)
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			begin, end := dayRange(start, days)
			params := noaaParams("predictions", nearest[0].ID)
			params["begin_date"] = begin
			params["end_date"] = end
			params["interval"] = "hilo"
			params["datum"] = datum
			params["units"] = units
			params["time_zone"] = "lst_ldt"
			rows, _, err := fetchRows(ctx, c, params)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			filtered := make([]noaaRow, 0, len(rows))
			for _, r := range rows {
				if tideType == "" || r.Type == tideType {
					filtered = append(filtered, r)
				}
			}
			res := tidesNearResult{
				Station: nearest[0], CatalogSource: source, Begin: start.Format("2006-01-02"), Days: days,
				TimeZone: "lst_ldt", Datum: datum, Units: units, Predictions: filtered,
			}
			if len(nearest) > 1 {
				res.Alternatives = nearest[1:]
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				unit := "ft"
				if units == "metric" {
					unit = "m"
				}
				fmt.Fprintf(w, "%s (%s) %s, %.1f mi away\n", sanitizeTerminal(res.Station.Name), sanitizeTerminal(res.Station.ID), sanitizeTerminal(res.Station.State), res.Station.DistanceMi)
				for _, r := range filtered {
					label := "High"
					if r.Type == "L" {
						label = "Low "
					}
					fmt.Fprintf(w, "  %s  %s  %s %s (%s)\n", label, sanitizeTerminal(r.T), sanitizeTerminal(r.V), unit, sanitizeTerminal(datum))
				}
				return nil
			}
			return flags.printJSON(cmd, res)
		},
	}
	cmd.Flags().Float64Var(&lat, "lat", 0, "Latitude in decimal degrees (e.g. 37.81)")
	cmd.Flags().Float64Var(&lon, "lon", 0, "Longitude in decimal degrees; west is negative (e.g. -122.47)")
	cmd.Flags().StringVar(&date, "date", "today", "First day: today, tomorrow, YYYY-MM-DD or YYYYMMDD")
	cmd.Flags().IntVar(&days, "days", 1, "Number of days of highs and lows (1-31)")
	cmd.Flags().StringVar(&tideType, "type", "", "Only highs (H) or only lows (L)")
	cmd.Flags().StringVar(&datum, "datum", "MLLW", "Vertical datum for heights (MLLW, MHHW, MSL, NAVD, STND)")
	cmd.Flags().StringVar(&units, "units", "english", "english (feet) or metric (meters)")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "Fetch the station catalog again instead of using the local copy")
	return cmd
}
