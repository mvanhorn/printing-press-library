// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// whereLevels maps a label level to the /reverse zoom that returns it and the
// address-field fallback chains (most specific first) used to build the label.
var whereLevels = map[string]struct {
	zoom   int
	chains [][]string
}{
	"street":       {17, [][]string{{"road", "pedestrian", "footway", "path"}, {"neighbourhood", "suburb", "quarter", "city_district"}, {"city", "town", "village", "hamlet", "municipality"}, {"state", "region", "province"}, {"country"}}},
	"neighborhood": {14, [][]string{{"neighbourhood", "suburb", "quarter", "city_district", "borough"}, {"city", "town", "village", "hamlet", "municipality"}, {"state", "region", "province"}, {"country"}}},
	"city":         {10, [][]string{{"city", "town", "village", "hamlet", "municipality", "county"}, {"state", "region", "province"}, {"country"}}},
	"region":       {5, [][]string{{"state", "region", "province", "state_district"}, {"country"}}},
	"country":      {3, [][]string{{"country"}}},
}

type whereView struct {
	Input       string  `json:"input"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	Level       string  `json:"level"`
	Label       string  `json:"label"`
	DisplayName string  `json:"display_name"`
	CountryCode string  `json:"country_code,omitempty"`
	OSM         string  `json:"osm,omitempty"`
}

// buildWhereLabel picks the first present field from each chain and joins them,
// skipping repeats (e.g. a city-state whose city and state names match).
func buildWhereLabel(addr map[string]string, chains [][]string) string {
	var parts []string
	seen := map[string]bool{}
	for _, chain := range chains {
		for _, key := range chain {
			if v := strings.TrimSpace(addr[key]); v != "" {
				if !seen[v] {
					parts = append(parts, v)
					seen[v] = true
				}
				break
			}
		}
	}
	return strings.Join(parts, ", ")
}

func newNovelWhereCmd(flags *rootFlags) *cobra.Command {
	var flagLevel string
	var flagLat, flagLon float64

	cmd := &cobra.Command{
		Use:   "where [coordinate]",
		Short: "Turn a coordinate into a short label like 'Pearl District, Portland, Oregon, United States' at the level you choose.",
		Long: strings.Trim(`
Use this command to get a short human-readable place label for a coordinate.
Do NOT use it when you need the full address object or a specific zoom/layer;
use 'reverse' instead.

The coordinate can be "45.5152,-122.6784", "45.5152 -122.6784", DMS such as
45°30'55"N 122°40'42"W, or --lat/--lon flags. A coordinate that starts with
a minus sign must use the flags (--lat=-33.8568 --lon=151.2153) or come
after "--". One reverse-geocode request per call.
`, "\n"),
		Example: strings.Trim(`
  nominatim-pp-cli where 45.5152,-122.6784 --level city
  nominatim-pp-cli where --lat=-33.8568 --lon=151.2153 --level neighborhood --agent
  nominatim-pp-cli where "48°51'30\"N 2°17'40\"E" --level street
`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "coordinate=45.5152,-122.6784;--level=city"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "where")
			}
			level, ok := whereLevels[flagLevel]
			if !ok {
				return usageErr(fmt.Errorf("invalid --level %q: use street, neighborhood, city, region or country", flagLevel))
			}
			var lat, lon float64
			input := strings.Join(args, " ")
			switch {
			case len(args) > 0:
				var isCoord bool
				var err error
				lat, lon, isCoord, err = parseCoordinate(input)
				if err != nil {
					return usageErr(err)
				}
				if !isCoord {
					return usageErr(fmt.Errorf("%q is not a coordinate; pass lat,lon (e.g. 45.5152,-122.6784) or use 'geocode' for place names", input))
				}
			case cmd.Flags().Changed("lat") && cmd.Flags().Changed("lon"):
				lat, lon = flagLat, flagLon
				if err := validateLatLon(lat, lon); err != nil {
					return usageErr(err)
				}
				input = fmt.Sprintf("%g,%g", lat, lon)
			default:
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a coordinate is required: positional lat,lon or both --lat and --lon"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			p, err := reversePlace(ctx, c, lat, lon, level.zoom)
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			label := buildWhereLabel(p.Address, level.chains)
			if label == "" {
				label = p.DisplayName
			}
			view := whereView{
				Input: input, Lat: lat, Lon: lon, Level: flagLevel, Label: label,
				DisplayName: p.DisplayName, CountryCode: p.Address["country_code"], OSM: p.osmKey(),
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&flagLevel, "level", "neighborhood", "Label detail: street, neighborhood, city, region or country")
	cmd.Flags().Float64Var(&flagLat, "lat", 0, "Latitude, for values that start with a minus sign (--lat=-33.8568)")
	cmd.Flags().Float64Var(&flagLon, "lon", 0, "Longitude, for values that start with a minus sign (--lon=-122.6784)")
	return cmd
}
