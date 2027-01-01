// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type distanceEnd struct {
	Input       string  `json:"input"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	Resolved    bool    `json:"resolved_by_search"`
	DisplayName string  `json:"display_name,omitempty"`
	OSM         string  `json:"osm,omitempty"`
}

type distanceView struct {
	From           distanceEnd `json:"from"`
	To             distanceEnd `json:"to"`
	Distance       float64     `json:"distance"`
	Unit           string      `json:"unit"`
	DistanceMeters float64     `json:"distance_meters"`
	BearingDegrees float64     `json:"bearing_degrees"`
	Compass        string      `json:"compass"`
}

func newNovelDistanceCmd(flags *rootFlags) *cobra.Command {
	var flagUnit string

	cmd := &cobra.Command{
		Use:   "distance <from> <to>",
		Short: "Get the great-circle distance and bearing between two places or coordinates in one command.",
		Long: strings.Trim(`
Get the great-circle distance and initial bearing between two places.

Each side is either a coordinate ("48.8584,2.2945", DMS like 48°51'N 2°17'E)
used as-is, or a place query resolved with one geocode request (top match,
cache-first, 1 request/second). Both resolved places are shown so a wrong
match is easy to spot. A coordinate that starts with a minus sign must come
after "--" so it is not read as a flag.
`, "\n"),
		Example: strings.Trim(`
  nominatim-pp-cli distance "Eiffel Tower" "Louvre Museum" --unit km
  nominatim-pp-cli distance 45.5152,-122.6784 "Mount Hood" --unit mi --agent
  nominatim-pp-cli distance -- -33.8568,151.2153 -37.8136,144.9631
`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "from=Eiffel Tower;to=Louvre Museum;--unit=km"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "distance")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("distance needs two places or coordinates, got %d", len(args)))
			}
			unitFactor := map[string]float64{"km": 1000, "mi": 1609.344, "m": 1}
			factor, ok := unitFactor[flagUnit]
			if !ok {
				return usageErr(fmt.Errorf("invalid --unit %q: use km, mi or m", flagUnit))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ends := make([]distanceEnd, 2)
			for i, in := range args[:2] {
				lat, lon, isCoord, perr := parseCoordinate(in)
				if perr != nil {
					return usageErr(perr)
				}
				if isCoord {
					ends[i] = distanceEnd{Input: in, Lat: lat, Lon: lon}
					continue
				}
				places, err := searchPlaces(ctx, c, in, 1, nil)
				if err != nil {
					return classifyAPIError(cmd.ErrOrStderr(), err, flags)
				}
				if len(places) == 0 {
					return notFoundErr(fmt.Errorf("no place found for %q; try a more specific query", in))
				}
				lat, lon, err = places[0].latLon()
				if err != nil {
					return err
				}
				ends[i] = distanceEnd{Input: in, Lat: lat, Lon: lon, Resolved: true, DisplayName: places[0].DisplayName, OSM: places[0].osmKey()}
			}
			meters := haversineMeters(ends[0].Lat, ends[0].Lon, ends[1].Lat, ends[1].Lon)
			bearing := initialBearing(ends[0].Lat, ends[0].Lon, ends[1].Lat, ends[1].Lon)
			view := distanceView{
				From: ends[0], To: ends[1],
				Distance:       roundTo(meters/factor, 3),
				Unit:           flagUnit,
				DistanceMeters: roundTo(meters, 1),
				BearingDegrees: roundTo(bearing, 1),
				Compass:        compassPoint(bearing),
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&flagUnit, "unit", "km", "Distance unit: km, mi or m")
	return cmd
}
