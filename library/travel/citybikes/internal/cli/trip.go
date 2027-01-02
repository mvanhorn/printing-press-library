// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: pair a pickup station with bikes and a dropoff station with docks.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type tripLeg struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	WalkM      int     `json:"walk_m"`
	FreeBikes  int     `json:"free_bikes"`
	EmptySlots *int    `json:"empty_slots"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
}

type tripView struct {
	Network     string   `json:"network"`
	NetworkName string   `json:"network_name"`
	Pickup      *tripLeg `json:"pickup"`
	Dropoff     *tripLeg `json:"dropoff"`
	RideM       *int     `json:"ride_straight_line_m,omitempty"`
	Note        string   `json:"note,omitempty"`
}

func newNovelTripCmd(flags *rootFlags) *cobra.Command {
	var fromLat, fromLng, toLat, toLng float64
	var minBikes, minDocks int
	var network string

	cmd := &cobra.Command{
		Use:   "trip",
		Short: "Pair the closest pickup station with bikes near your origin and the closest dropoff with free docks near your destination.",
		Long: strings.Trim(`
Pick the closest station with at least --min-bikes free bikes near the origin and
the closest station with at least --min-docks empty docks near the destination,
from a single live fetch of the network nearest the origin. Stations the feed
marks offline or closed are skipped. Distances are
straight-line meters, not routed walking or riding distances.

Use this command when you need both a pickup bike near the origin and a free dock near the destination.
Do NOT use it for a single-point lookup; use 'nearest' instead.`, "\n"),
		Example: strings.Trim(`
  citybikes-pp-cli trip --from-lat 41.3851 --from-lng 2.1734 --to-lat 41.4036 --to-lng 2.1744 --agent
  citybikes-pp-cli trip --from-lat 40.7580 --from-lng -73.9855 --to-lat 40.7061 --to-lng -74.0087 --network citi-bike-nyc --min-docks 2`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--from-lat=41.3851;--from-lng=2.1734;--to-lat=41.4036;--to-lng=2.1744;--network=bicing"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("unexpected argument %q", args[0]))
			}
			for _, f := range []string{"from-lat", "from-lng", "to-lat", "to-lng"} {
				if !cmd.Flags().Changed(f) {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("--from-lat, --from-lng, --to-lat and --to-lng are required (missing --%s)", f))
				}
			}
			if err := validLatLng(fromLat, fromLng); err != nil {
				return usageErr(fmt.Errorf("origin: %w", err))
			}
			if err := validLatLng(toLat, toLng); err != nil {
				return usageErr(fmt.Errorf("destination: %w", err))
			}
			if minBikes < 1 || minDocks < 1 {
				return usageErr(fmt.Errorf("--min-bikes and --min-docks must be at least 1"))
			}
			explicitNet := strings.TrimSpace(network)
			if explicitNet != "" {
				if err := validNetworkID(explicitNet); err != nil {
					return usageErr(err)
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "trip")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			netID, _, _, err := resolveNetworkForPoint(ctx, cmd, flags, explicitNet, fromLat, fromLng)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			d, err := fetchNetworkDetail(ctx, c, netID, cmd.ErrOrStderr())
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			view := tripView{Network: string(d.ID), NetworkName: d.Name}
			bestPick, bestDrop := math.MaxFloat64, math.MaxFloat64
			for _, s := range d.Stations {
				if !s.online() {
					continue
				}
				if s.FreeBikes >= minBikes {
					if dist := haversineMeters(fromLat, fromLng, s.Latitude, s.Longitude); dist < bestPick {
						bestPick = dist
						view.Pickup = &tripLeg{ID: string(s.ID), Name: s.Name, WalkM: roundMeters(dist), FreeBikes: s.FreeBikes, EmptySlots: s.EmptySlots, Latitude: s.Latitude, Longitude: s.Longitude}
					}
				}
				if s.docks() >= minDocks {
					if dist := haversineMeters(toLat, toLng, s.Latitude, s.Longitude); dist < bestDrop {
						bestDrop = dist
						view.Dropoff = &tripLeg{ID: string(s.ID), Name: s.Name, WalkM: roundMeters(dist), FreeBikes: s.FreeBikes, EmptySlots: s.EmptySlots, Latitude: s.Latitude, Longitude: s.Longitude}
					}
				}
			}
			switch {
			case view.Pickup == nil && view.Dropoff == nil:
				view.Note = "no station has enough bikes or docks right now"
			case view.Pickup == nil:
				view.Note = fmt.Sprintf("no station has at least %d free bikes right now", minBikes)
			case view.Dropoff == nil:
				view.Note = fmt.Sprintf("no station has at least %d empty docks right now", minDocks)
			default:
				ride := roundMeters(haversineMeters(view.Pickup.Latitude, view.Pickup.Longitude, view.Dropoff.Latitude, view.Dropoff.Longitude))
				view.RideM = &ride
				if view.Pickup.WalkM > 5000 || view.Dropoff.WalkM > 5000 {
					view.Note = "a walk leg is over 5 km; the points may be outside this network"
				}
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "%s (%s)\n", terminalText(out, d.Name), terminalText(out, string(d.ID)))
				if view.Note != "" {
					fmt.Fprintln(out, terminalText(out, view.Note))
				}
				rows := [][]string{}
				if view.Pickup != nil {
					rows = append(rows, []string{"pickup", view.Pickup.Name, strconv.Itoa(view.Pickup.WalkM), strconv.Itoa(view.Pickup.FreeBikes)})
				}
				if view.Dropoff != nil {
					docks := "-"
					if view.Dropoff.EmptySlots != nil {
						docks = strconv.Itoa(*view.Dropoff.EmptySlots)
					}
					rows = append(rows, []string{"dropoff", view.Dropoff.Name, strconv.Itoa(view.Dropoff.WalkM), docks})
				}
				return flags.printTable(cmd, []string{"LEG", "STATION", "WALK_M", "AVAILABLE"}, rows)
			}
			return flags.printJSON(cmd, view)
		},
	}
	cmd.Flags().Float64Var(&fromLat, "from-lat", 0, "Origin latitude in decimal degrees, e.g. 41.3851")
	cmd.Flags().Float64Var(&fromLng, "from-lng", 0, "Origin longitude in decimal degrees, e.g. 2.1734 or -73.9855")
	cmd.Flags().Float64Var(&toLat, "to-lat", 0, "Destination latitude in decimal degrees, e.g. 41.4036")
	cmd.Flags().Float64Var(&toLng, "to-lng", 0, "Destination longitude in decimal degrees, e.g. 2.1744 or -74.0087")
	cmd.Flags().IntVar(&minBikes, "min-bikes", 1, "Minimum free bikes at the pickup station")
	cmd.Flags().IntVar(&minDocks, "min-docks", 1, "Minimum empty docks at the dropoff station")
	cmd.Flags().StringVar(&network, "network", "", "Network id (default: network whose centre is closest to the origin)")
	return cmd
}
