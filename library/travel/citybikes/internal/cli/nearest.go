// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: rank stations by distance from a point with availability filters.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type nearestRow struct {
	Kind       string  `json:"kind"`
	ID         string  `json:"id"`
	Name       string  `json:"name,omitempty"`
	DistanceM  int     `json:"distance_m"`
	FreeBikes  int     `json:"free_bikes"`
	EmptySlots *int    `json:"empty_slots,omitempty"`
	EBikes     int     `json:"ebikes"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
	Timestamp  string  `json:"timestamp,omitempty"`
}

type nearestView struct {
	Network          string       `json:"network"`
	NetworkName      string       `json:"network_name"`
	NetworkCentroidM *int         `json:"network_centroid_distance_m,omitempty"`
	Mode             string       `json:"mode"`
	Min              int          `json:"min"`
	RadiusM          int          `json:"radius_m,omitempty"`
	NearbyNetworks   []string     `json:"nearby_networks,omitempty"`
	Results          []nearestRow `json:"results"`
	Note             string       `json:"note,omitempty"`
}

func newNovelNearestCmd(flags *rootFlags) *cobra.Command {
	var lat, lng float64
	var minAvail, limit, radius int
	var dock, ebike, vehicles bool
	var network string

	cmd := &cobra.Command{
		Use:   "nearest",
		Short: "Rank the closest stations with a free bike (or a free dock) to any coordinates, using the network whose centre is closest unless you pass --network.",
		Long: strings.Trim(`
Rank stations by straight-line distance from --lat/--lng. The network is
chosen automatically by centroid distance (from the synced catalog when
available, so only one live call is made), or set it with --network. Cities
served by several systems list the others in nearby_networks; re-run with
--network to use one. Use --dock to look for free docks instead of bikes,
--ebike to require e-bikes, and --vehicles to include free-floating vehicles
for networks that publish them.

Use this command to rank stations by distance from a point.
Do NOT use it to list a known network's stations sorted by availability; use 'stations' instead.`, "\n"),
		Example: strings.Trim(`
  citybikes-pp-cli nearest --lat 41.3851 --lng 2.1734 --min 2 --agent
  citybikes-pp-cli nearest --lat 40.7580 --lng -73.9855 --network citi-bike-nyc --dock --min 1
  citybikes-pp-cli nearest --lat 48.8566 --lng 2.3522 --network velib --radius 500`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--lat=41.3851;--lng=2.1734;--network=bicing;--limit=3"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("unexpected argument %q", args[0]))
			}
			if !cmd.Flags().Changed("lat") || !cmd.Flags().Changed("lng") {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--lat and --lng are required, e.g. --lat 41.3851 --lng 2.1734"))
			}
			if err := validLatLng(lat, lng); err != nil {
				return usageErr(err)
			}
			if minAvail < 0 || radius < 0 || limit < 0 {
				return usageErr(fmt.Errorf("--min, --radius, and --limit must be zero or positive"))
			}
			if ebike && dock {
				return usageErr(fmt.Errorf("--ebike cannot be combined with --dock (it filters on bikes, not docks)"))
			}
			if vehicles && dock {
				return usageErr(fmt.Errorf("--vehicles cannot be combined with --dock (free-floating vehicles have no docks)"))
			}
			explicitNet := strings.TrimSpace(network)
			if explicitNet != "" {
				if err := validNetworkID(explicitNet); err != nil {
					return usageErr(err)
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "nearest")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			netID, centroidM, others, err := resolveNetworkForPoint(ctx, cmd, flags, explicitNet, lat, lng)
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
			mode := "bikes"
			if dock {
				mode = "docks"
			}
			rows := make([]nearestRow, 0, len(d.Stations))
			for _, s := range d.Stations {
				if !s.online() {
					continue
				}
				if dock {
					if s.docks() < minAvail {
						continue
					}
				} else if s.FreeBikes < minAvail {
					continue
				}
				if ebike && s.ebikes() < 1 {
					continue
				}
				dist := haversineMeters(lat, lng, s.Latitude, s.Longitude)
				if radius > 0 && dist > float64(radius) {
					continue
				}
				rows = append(rows, nearestRow{Kind: "station", ID: string(s.ID), Name: s.Name, DistanceM: roundMeters(dist), FreeBikes: s.FreeBikes, EmptySlots: s.EmptySlots, EBikes: s.ebikes(), Latitude: s.Latitude, Longitude: s.Longitude, Timestamp: displayTimestamp(s.Timestamp)})
			}
			// Each free-floating vehicle is one bike, so it only satisfies --min 1.
			if vehicles && minAvail <= 1 {
				for _, v := range d.Vehicles {
					if ebike && v.Kind != "ebike" {
						continue
					}
					dist := haversineMeters(lat, lng, v.Latitude, v.Longitude)
					if radius > 0 && dist > float64(radius) {
						continue
					}
					eb := 0
					if v.Kind == "ebike" {
						eb = 1
					}
					rows = append(rows, nearestRow{Kind: "vehicle:" + v.Kind, ID: string(v.ID), DistanceM: roundMeters(dist), FreeBikes: 1, EBikes: eb, Latitude: v.Latitude, Longitude: v.Longitude, Timestamp: displayTimestamp(v.Timestamp)})
				}
			}
			sort.SliceStable(rows, func(i, j int) bool { return rows[i].DistanceM < rows[j].DistanceM })
			if limit > 0 && len(rows) > limit {
				rows = rows[:limit]
			}
			view := nearestView{Network: string(d.ID), NetworkName: d.Name, NearbyNetworks: others, Mode: mode, Min: minAvail, RadiusM: radius, Results: rows}
			if centroidM >= 0 {
				m := roundMeters(centroidM)
				view.NetworkCentroidM = &m
				if centroidM > 50000 {
					view.Note = fmt.Sprintf("closest network centre is %s km away; CityBikes may not cover this location", formatKM(m))
				}
			}
			if len(rows) == 0 && view.Note == "" {
				view.Note = "no stations matched; lower --min, widen --radius, or drop --ebike"
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "%s (%s), nearest with %s >= %d\n", terminalText(out, d.Name), terminalText(out, string(d.ID)), mode, minAvail)
				if view.Note != "" {
					fmt.Fprintln(out, terminalText(out, view.Note))
				}
				if len(others) > 0 {
					fmt.Fprintf(out, "other networks nearby: %s (use --network)\n", terminalText(out, strings.Join(others, ", ")))
				}
				table := make([][]string, 0, len(rows))
				for _, r := range rows {
					docks := "-"
					if r.EmptySlots != nil {
						docks = strconv.Itoa(*r.EmptySlots)
					}
					label := r.Name
					if label == "" {
						label = r.Kind
					}
					table = append(table, []string{label, strconv.Itoa(r.DistanceM), strconv.Itoa(r.FreeBikes), docks})
				}
				return flags.printTable(cmd, []string{"STATION", "METERS", "BIKES", "DOCKS"}, table)
			}
			return flags.printJSON(cmd, view)
		},
	}
	cmd.Flags().Float64Var(&lat, "lat", 0, "Latitude of your position in decimal degrees, e.g. 41.3851")
	cmd.Flags().Float64Var(&lng, "lng", 0, "Longitude of your position in decimal degrees, e.g. 2.1734 or -73.9855")
	cmd.Flags().IntVar(&minAvail, "min", 1, "Minimum free bikes (or free docks with --dock) a station must have")
	cmd.Flags().BoolVar(&dock, "dock", false, "Look for free docks instead of bikes")
	cmd.Flags().BoolVar(&ebike, "ebike", false, "Only stations reporting at least one e-bike")
	cmd.Flags().BoolVar(&vehicles, "vehicles", false, "Also rank free-floating vehicles for networks that publish them (only with --min 1)")
	cmd.Flags().IntVar(&radius, "radius", 0, "Only results within this many meters (0 for no limit)")
	cmd.Flags().StringVar(&network, "network", "", "Network id to search (default: network whose centre is closest)")
	cmd.Flags().IntVar(&limit, "limit", 5, "Maximum results to return (0 for all)")
	return cmd
}
