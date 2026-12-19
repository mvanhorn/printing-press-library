// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type bikesNearView struct {
	Origin     string      `json:"origin"`
	Lat        float64     `json:"lat"`
	Lon        float64     `json:"lon"`
	DocksTotal int         `json:"docks_scanned"`
	Results    []bikePoint `json:"results"`
	Note       string      `json:"note,omitempty"`
}

func newNovelBikesNearCmd(flags *rootFlags) *cobra.Command {
	var flagMinBikes int
	var flagEBike bool
	var flagDocks int
	var flagLimit int
	var flagRadius int

	cmd := &cobra.Command{
		Use:   "near [origin]",
		Short: "Nearest Santander Cycles docks with bikes, e-bikes or free spaces",
		Long: `Use this command to find the nearest dock with bikes, e-bikes or free spaces. Do NOT use it for a bike point's full metadata; use 'bike-point get' instead.

The origin is a "lat,lon" pair or a stop/station name resolved with TfL stop search.`,
		Example: strings.Trim(`
  tfl-pp-cli bikes near 51.5072,-0.1276 --min-bikes 2 --limit 5 --agent
  tfl-pp-cli bikes near "waterloo" --docks 3 --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "origin=51.5072,-0.1276;--min-bikes=1;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "bikes near")
			}
			origin := strings.TrimSpace(strings.Join(args, " "))
			if origin == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("an origin is required: a lat,lon pair like 51.5072,-0.1276 or a station name"))
			}
			if flagDocks > 0 && !cmd.Flags().Changed("min-bikes") {
				// Returning a bike: an empty dock with free spaces is the goal.
				flagMinBikes = 0
			}
			if flagLimit < 1 || flagMinBikes < 0 || flagDocks < 0 {
				return usageErr(fmt.Errorf("--limit must be >= 1 and --min-bikes/--docks must be >= 0"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := bikesNearView{Origin: origin, Results: make([]bikePoint, 0)}
			lat, lon, ok := parseLatLon(origin)
			if !ok {
				matches, err := searchStops(ctx, c, origin, "")
				if err != nil {
					return classifyAPIError(cmd.ErrOrStderr(), err, flags)
				}
				if len(matches) == 0 || (matches[0].Lat == 0 && matches[0].Lon == 0) {
					return notFoundErr(fmt.Errorf("could not resolve %q to a location; pass lat,lon instead", origin))
				}
				lat, lon = matches[0].Lat, matches[0].Lon
			}
			view.Lat, view.Lon = lat, lon
			data, err := c.GetNoCache(ctx, "/BikePoint", nil)
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			points, err := parseBikePoints(data)
			if err != nil {
				return err
			}
			view.DocksTotal = len(points)
			for _, p := range points {
				bikes := p.Bikes
				if flagEBike {
					bikes = p.EBikes
				}
				if bikes < flagMinBikes || p.EmptyDocks < flagDocks {
					continue
				}
				p.DistanceM = int(haversineMeters(lat, lon, p.Lat, p.Lon))
				if flagRadius > 0 && p.DistanceM > flagRadius {
					continue
				}
				view.Results = append(view.Results, p)
			}
			sort.SliceStable(view.Results, func(i, j int) bool { return view.Results[i].DistanceM < view.Results[j].DistanceM })
			if len(view.Results) > flagLimit {
				view.Results = view.Results[:flagLimit]
			}
			if len(view.Results) == 0 {
				view.Note = "no dock met the thresholds; lower --min-bikes/--docks or raise --radius"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Results) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			for _, p := range view.Results {
				fmt.Fprintf(cmd.OutOrStdout(), "%5dm  %-45s bikes %2d (e %2d)  free docks %2d\n", p.DistanceM, truncateText(p.Name, 45), p.Bikes, p.EBikes, p.EmptyDocks)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&flagMinBikes, "min-bikes", 1, "Minimum bikes available at the dock (e-bikes only with --ebike; defaults to 0 when --docks is set)")
	cmd.Flags().BoolVar(&flagEBike, "ebike", false, "Count only e-bikes toward --min-bikes")
	cmd.Flags().IntVar(&flagDocks, "docks", 0, "Minimum free docking spaces (use when you need to return a bike)")
	cmd.Flags().IntVar(&flagLimit, "limit", 5, "Maximum docks to return")
	cmd.Flags().IntVar(&flagRadius, "radius", 0, "Only docks within this many metres (0 = no limit)")
	return cmd
}
