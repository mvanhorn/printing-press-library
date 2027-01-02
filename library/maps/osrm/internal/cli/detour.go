// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/spf13/cobra"
)

type detourRow struct {
	Rank       int     `json:"rank"`
	Stop       int     `json:"stop"`
	Coordinate string  `json:"coordinate"`
	Name       string  `json:"name"`
	AddedS     float64 `json:"added_duration_s"`
	AddedM     float64 `json:"added_distance_m"`
	TotalS     float64 `json:"total_duration_s"`
	Added      string  `json:"added"`
	AddedDist  string  `json:"added_distance"`
}

type detourResult struct {
	DirectDurationS float64     `json:"direct_duration_s"`
	DirectDistanceM *float64    `json:"direct_distance_m"` // nil when OSRM returned no distance for the direct pair
	Stops           []detourRow `json:"stops"`
}

// computeDetour uses a full matrix over [from, stops..., to]. For stop i the
// added cost is from->stop + stop->to - from->to.
func computeDetour(t osrmTable, stops []osrmCoord) (detourResult, error) {
	last := len(stops) + 1
	base, ok := matrixCell(t.Durations, 0, last)
	if !ok {
		return detourResult{}, fmt.Errorf("no route between the start and end points")
	}
	baseDist, okBase := matrixCell(t.Distances, 0, last)
	res := detourResult{DirectDurationS: round1(base), Stops: make([]detourRow, 0, len(stops))}
	if okBase {
		d := round1(baseDist)
		res.DirectDistanceM = &d
	}
	for k, s := range stops {
		i := k + 1
		a, ok1 := matrixCell(t.Durations, 0, i)
		b, ok2 := matrixCell(t.Durations, i, last)
		if !ok1 || !ok2 {
			continue
		}
		added := a + b - base
		row := detourRow{Stop: k + 1, Coordinate: s.Input, Name: waypointName(t.Destinations, i), AddedS: round1(added), AddedM: -1, TotalS: round1(a + b), Added: signedDuration(added), AddedDist: "-"}
		da, okA := matrixCell(t.Distances, 0, i)
		db, okB := matrixCell(t.Distances, i, last)
		if okA && okB && okBase {
			addedM := da + db - baseDist
			row.AddedM, row.AddedDist = round1(addedM), signedDistance(addedM)
		}
		res.Stops = append(res.Stops, row)
	}
	sort.SliceStable(res.Stops, func(x, y int) bool { return res.Stops[x].AddedS < res.Stops[y].AddedS })
	for i := range res.Stops {
		res.Stops[i].Rank = i + 1
	}
	return res, nil
}

func newNovelDetourCmd(flags *rootFlags) *cobra.Command {
	var flagProfile string

	cmd := &cobra.Command{
		Use:   "detour <from> <to> <stop> [stop...]",
		Short: "Rank candidate stops by how much time and distance each adds to an A-to-B drive.",
		Long: `Rank candidate stops by the drive time each one adds to a trip from <from> to <to>, using one OSRM table call.
Coordinates are lon,lat. Put -- before the coordinates when the first one is negative.

Use this command to find which candidate stop adds the least time to an A-to-B drive. Do NOT use it to rank candidates by distance from one point; use 'closest' instead.`,
		Example:     "  osrm-pp-cli detour 13.388860,52.517037 13.428555,52.523219 13.397634,52.529407 13.377704,52.516275",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "from=13.388860,52.517037;to=13.428555,52.523219;stop=13.397634,52.529407;stop=13.377704,52.516275"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "detour")
			}
			coords, err := parseOSRMCoords(args)
			if err != nil {
				return osrmMissingInput(cmd, flags, "detour", err)
			}
			if len(coords) < 3 {
				return osrmMissingInput(cmd, flags, "detour", fmt.Errorf("need <from> <to> and at least one <stop> coordinate"))
			}
			from, to, stops := coords[0], coords[1], coords[2:]
			ordered := append(append([]osrmCoord{from}, stops...), to)
			var t osrmTable
			if err := osrmCall(cmd, flags, "table", flagProfile, ordered, map[string]string{"annotations": "duration,distance"}, &t); err != nil {
				return err
			}
			res, err := computeDetour(t, stops)
			if err != nil {
				return apiErr(err)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Direct: %s, %s\n\n", humanDuration(res.DirectDurationS), directDistanceText(res.DirectDistanceM))
			if len(res.Stops) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No candidate stop is reachable on this trip.")
				return nil
			}
			items := make([]map[string]any, 0, len(res.Stops))
			for _, r := range res.Stops {
				items = append(items, map[string]any{"rank": r.Rank, "stop": "#" + strconv.Itoa(r.Stop) + " " + r.Coordinate, "road": r.Name, "adds": r.Added, "adds_distance": r.AddedDist, "trip_total": humanDuration(r.TotalS)})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	cmd.Flags().StringVar(&flagProfile, "routing-profile", "driving", "OSRM routing profile (the public demo serves driving only)")
	return cmd
}

// directDistanceText renders the direct A-to-B distance, or "-" when OSRM
// returned no distance for that pair.
func directDistanceText(m *float64) string {
	if m == nil {
		return "-"
	}
	return humanDistance(*m)
}
