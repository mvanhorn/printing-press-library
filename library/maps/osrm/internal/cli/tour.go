// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/spf13/cobra"
)

type osrmLeg struct {
	Distance float64    `json:"distance"`
	Duration float64    `json:"duration"`
	Steps    []osrmStep `json:"steps"`
}

type osrmRouteObj struct {
	Distance float64   `json:"distance"`
	Duration float64   `json:"duration"`
	Legs     []osrmLeg `json:"legs"`
}

type osrmTripResp struct {
	Trips     []osrmRouteObj `json:"trips"`
	Waypoints []osrmWaypoint `json:"waypoints"`
}

type tourStop struct {
	Order       int     `json:"order"`
	Input       int     `json:"input_index"`
	Coordinate  string  `json:"coordinate"`
	Name        string  `json:"name"`
	LegS        float64 `json:"leg_duration_s"`
	LegM        float64 `json:"leg_distance_m"`
	CumulativeS float64 `json:"cumulative_duration_s"`
	CumulativeM float64 `json:"cumulative_distance_m"`
}

type tourResult struct {
	Roundtrip bool       `json:"roundtrip"`
	DurationS float64    `json:"total_duration_s"`
	DistanceM float64    `json:"total_distance_m"`
	Stops     []tourStop `json:"stops"`
}

// buildTour maps trip waypoint_index values back to the user's input order
// and accumulates leg time. With a round trip the final leg returns to the
// first stop and is reported as an extra "return" row.
func buildTour(resp osrmTripResp, coords []osrmCoord, roundtrip bool) (tourResult, error) {
	if len(resp.Trips) == 0 {
		return tourResult{}, fmt.Errorf("OSRM returned no trip")
	}
	if len(resp.Waypoints) != len(coords) {
		return tourResult{}, fmt.Errorf("OSRM returned %d waypoints for %d stops", len(resp.Waypoints), len(coords))
	}
	if len(resp.Trips) > 1 {
		return tourResult{}, fmt.Errorf("OSRM split the stops into %d separate trips (some stops are not connected by road); route those groups separately", len(resp.Trips))
	}
	trip := resp.Trips[0]
	seen := make([]bool, len(coords))
	for i, w := range resp.Waypoints {
		if w.TripsIndex != 0 || w.WaypointIndex < 0 || w.WaypointIndex >= len(coords) || seen[w.WaypointIndex] {
			return tourResult{}, fmt.Errorf("OSRM returned an inconsistent visiting order at stop %d", i+1)
		}
		seen[w.WaypointIndex] = true
	}
	idx := make([]int, len(coords))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		return resp.Waypoints[idx[a]].WaypointIndex < resp.Waypoints[idx[b]].WaypointIndex
	})
	res := tourResult{Roundtrip: roundtrip, DurationS: round1(trip.Duration), DistanceM: round1(trip.Distance), Stops: make([]tourStop, 0, len(coords)+1)}
	var cumS, cumM float64
	for order, in := range idx {
		s := tourStop{Order: order + 1, Input: in + 1, Coordinate: coords[in].Input, Name: waypointName(resp.Waypoints, in)}
		if order > 0 && order-1 < len(trip.Legs) {
			leg := trip.Legs[order-1]
			cumS += leg.Duration
			cumM += leg.Distance
			s.LegS, s.LegM = round1(leg.Duration), round1(leg.Distance)
		}
		s.CumulativeS, s.CumulativeM = round1(cumS), round1(cumM)
		res.Stops = append(res.Stops, s)
	}
	if roundtrip && len(idx) > 0 && len(trip.Legs) == len(idx) {
		leg := trip.Legs[len(trip.Legs)-1]
		cumS += leg.Duration
		cumM += leg.Distance
		first := idx[0]
		res.Stops = append(res.Stops, tourStop{Order: len(idx) + 1, Input: first + 1, Coordinate: coords[first].Input, Name: waypointName(resp.Waypoints, first), LegS: round1(leg.Duration), LegM: round1(leg.Distance), CumulativeS: round1(cumS), CumulativeM: round1(cumM)})
	}
	return res, nil
}

func newNovelTourCmd(flags *rootFlags) *cobra.Command {
	var flagRoundtrip bool
	var flagStart, flagEnd, flagProfile string

	cmd := &cobra.Command{
		Use:   "tour <stop> <stop> [stop...]",
		Short: "Best visiting order for a set of stops with per-leg and cumulative drive time, mapped back to your input order.",
		Long: `Order a set of stops with one OSRM trip call and print the visiting order, each leg's drive time and the running total.
Coordinates are lon,lat. Put -- before the coordinates when the first one is negative.
With --roundtrip=false the trip starts at the first stop and ends at the last one.

Use this command to choose the visiting order for an unordered set of stops. Do NOT use it for turn-by-turn instructions on a fixed order; use 'directions' instead.`,
		Example:     "  osrm-pp-cli tour 13.388860,52.517037 13.397634,52.529407 13.428555,52.523219 13.377704,52.516275",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "stop=13.388860,52.517037;stop=13.397634,52.529407;stop=13.428555,52.523219;stop=13.377704,52.516275"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tour")
			}
			coords, err := parseOSRMCoords(args)
			if err != nil {
				return osrmMissingInput(cmd, flags, "tour", err)
			}
			if len(coords) < 2 {
				return osrmMissingInput(cmd, flags, "tour", fmt.Errorf("need at least two stop coordinates"))
			}
			if flagStart != "any" && flagStart != "first" {
				return usageErr(fmt.Errorf("invalid --start %q: must be any or first", flagStart))
			}
			if flagEnd != "any" && flagEnd != "last" {
				return usageErr(fmt.Errorf("invalid --end %q: must be any or last", flagEnd))
			}
			start, end := flagStart, flagEnd
			if !flagRoundtrip {
				// OSRM only supports open trips anchored at both ends.
				if (cmd.Flags().Changed("start") && flagStart != "first") || (cmd.Flags().Changed("end") && flagEnd != "last") {
					return usageErr(fmt.Errorf("--roundtrip=false always starts at the first stop and ends at the last; drop --start any / --end any"))
				}
				start, end = "first", "last"
			}
			params := map[string]string{"roundtrip": strconv.FormatBool(flagRoundtrip), "source": start, "destination": end, "overview": "false"}
			var resp osrmTripResp
			if err := osrmCall(cmd, flags, "trip", flagProfile, coords, params, &resp); err != nil {
				return err
			}
			res, err := buildTour(resp, coords, flagRoundtrip)
			if err != nil {
				return apiErr(err)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			items := make([]map[string]any, 0, len(res.Stops))
			for _, s := range res.Stops {
				leg := "start"
				if s.Order > 1 {
					leg = humanDuration(s.LegS) + ", " + humanDistance(s.LegM)
				}
				items = append(items, map[string]any{"order": s.Order, "stop": "#" + strconv.Itoa(s.Input) + " " + s.Coordinate, "road": s.Name, "leg": leg, "elapsed": humanDuration(s.CumulativeS)})
			}
			if err := printAutoTable(cmd.OutOrStdout(), items); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "\nTotal: %s, %s\n", humanDuration(res.DurationS), humanDistance(res.DistanceM))
			return nil
		},
	}
	cmd.Flags().BoolVar(&flagRoundtrip, "roundtrip", true, "Return to the first visited stop")
	cmd.Flags().StringVar(&flagStart, "start", "any", "Start at any stop or the first one (any|first)")
	cmd.Flags().StringVar(&flagEnd, "end", "any", "End at any stop or the last one (any|last)")
	cmd.Flags().StringVar(&flagProfile, "routing-profile", "driving", "OSRM routing profile (the public demo serves driving only)")
	return cmd
}
