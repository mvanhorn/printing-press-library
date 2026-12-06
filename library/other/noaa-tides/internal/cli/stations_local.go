// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: stations near / stations find over the cached station catalog.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type stationsNearResult struct {
	Lat           float64          `json:"lat"`
	Lon           float64          `json:"lon"`
	Type          string           `json:"type"`
	CatalogSource string           `json:"catalog_source"`
	Stations      []catalogStation `json:"stations"`
}

func newStationsNearCmd(flags *rootFlags) *cobra.Command {
	var lat, lon float64
	var stationType string
	var limit int
	var refresh bool
	cmd := &cobra.Command{
		Use:   "near",
		Short: "Nearest stations of a type to a latitude/longitude, with distance",
		Long: strings.Trim(`
Rank NOAA stations of one type by great-circle distance from --lat/--lon. The
full station list for that type is fetched from the Metadata API once a week
and cached in the local store (--refresh forces a new fetch).`, "\n"),
		Example: strings.Trim(`
  noaa-tides-pp-cli stations near --lat 37.81 --lon -122.47 --type tidepredictions --limit 5
  noaa-tides-pp-cli stations near --lat 40.70 --lon -74.01 --type currentpredictions`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--lat=37.81;--lon=-122.47;--type=waterlevels;--limit=3",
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
			if limit < 1 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--limit must be at least 1")))
			}
			if err := checkStationType(stationType); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "stations near")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			catalog, source, err := loadStationCatalog(ctx, flags, stationType, refresh)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			res := stationsNearResult{Lat: lat, Lon: lon, Type: stationType, CatalogSource: source, Stations: nearestStations(catalog, lat, lon, limit)}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				for _, s := range res.Stations {
					fmt.Fprintf(cmd.OutOrStdout(), "%-10s %-40s %-3s %7.1f mi\n", sanitizeTerminal(s.ID), sanitizeTerminal(s.Name), sanitizeTerminal(s.State), s.DistanceMi)
				}
				return nil
			}
			return flags.printJSON(cmd, res)
		},
	}
	cmd.Flags().Float64Var(&lat, "lat", 0, "Latitude in decimal degrees (e.g. 37.81)")
	cmd.Flags().Float64Var(&lon, "lon", 0, "Longitude in decimal degrees; west is negative (e.g. -122.47)")
	cmd.Flags().StringVar(&stationType, "type", "tidepredictions", "Station type: tidepredictions, waterlevels, currentpredictions, met, ...")
	cmd.Flags().IntVar(&limit, "limit", 5, "Number of stations to return")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "Fetch the station catalog again instead of using the local copy")
	return cmd
}

func newStationsFindCmd(flags *rootFlags) *cobra.Command {
	var stationType, state string
	var limit int
	var refresh bool
	cmd := &cobra.Command{
		Use:   "find <query>",
		Short: "Find stations by name or ID substring, optionally within a state",
		Example: strings.Trim(`
  noaa-tides-pp-cli stations find "point reyes"
  noaa-tides-pp-cli stations find harbor --state ME --type waterlevels`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "query=san francisco;--type=waterlevels",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			query := strings.ToLower(strings.TrimSpace(strings.Join(args, " ")))
			if query == "" && state == "" {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("<query> or --state is required")))
			}
			if limit < 1 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--limit must be at least 1")))
			}
			if err := checkStationType(stationType); err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "stations find")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			catalog, _, err := loadStationCatalog(ctx, flags, stationType, refresh)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			matches := []catalogStation{}
			for _, s := range catalog {
				if state != "" && !strings.EqualFold(s.State, state) {
					continue
				}
				if query != "" && !strings.Contains(strings.ToLower(s.Name), query) && !strings.Contains(strings.ToLower(s.ID), query) {
					continue
				}
				matches = append(matches, s)
				if len(matches) >= limit {
					break
				}
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				for _, s := range matches {
					fmt.Fprintf(cmd.OutOrStdout(), "%-10s %-40s %-3s %9.4f %10.4f\n", sanitizeTerminal(s.ID), sanitizeTerminal(s.Name), sanitizeTerminal(s.State), s.Lat, s.Lng)
				}
				return nil
			}
			return flags.printJSON(cmd, matches)
		},
	}
	cmd.Flags().StringVar(&stationType, "type", "tidepredictions", "Station type: tidepredictions, waterlevels, currentpredictions, met, ...")
	cmd.Flags().StringVar(&state, "state", "", "Two-letter state filter (e.g. CA)")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum stations to return")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "Fetch the station catalog again instead of using the local copy")
	return cmd
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		if stationsCmd, _, err := root.Find([]string{"stations"}); err == nil && stationsCmd != root {
			addNovelCommandIfAbsent(stationsCmd, newStationsNearCmd(flags))
			addNovelCommandIfAbsent(stationsCmd, newStationsFindCmd(flags))
		}
	})
}
