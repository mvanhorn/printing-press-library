// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/maps/osrm/internal/cliutil"
)

type closestRow struct {
	Rank       int     `json:"rank"`
	Index      int     `json:"index"`
	Coordinate string  `json:"coordinate"`
	Name       string  `json:"name"`
	DurationS  float64 `json:"duration_s"`
	DistanceM  float64 `json:"distance_m"`
	Duration   string  `json:"duration"`
	Distance   string  `json:"distance"`
}

// rankClosest turns a one-row table response into sorted, filtered rows.
// Candidates with no route (null cell) are dropped.
func rankClosest(t osrmTable, cands []osrmCoord, by string, within float64, limit int) []closestRow {
	rows := make([]closestRow, 0, len(cands))
	for j, c := range cands {
		dur, okD := matrixCell(t.Durations, 0, j)
		dist, okM := matrixCell(t.Distances, 0, j)
		if !okD && !okM {
			continue
		}
		if within > 0 && (!okD || dur > within) {
			continue
		}
		if !okD {
			dur = -1
		}
		if !okM {
			dist = -1
		}
		rows = append(rows, closestRow{Index: j + 1, Coordinate: c.Input, Name: waypointName(t.Destinations, j), DurationS: round1(dur), DistanceM: round1(dist), Duration: humanDuration(dur), Distance: humanDistance(dist)})
	}
	key := func(r closestRow) float64 {
		v := r.DurationS
		if by == "distance" {
			v = r.DistanceM
		}
		if v < 0 {
			return 1e18
		}
		return v
	}
	sort.SliceStable(rows, func(a, b int) bool { return key(rows[a]) < key(rows[b]) })
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return rows
}

func newNovelClosestCmd(flags *rootFlags) *cobra.Command {
	var flagWithin string
	var flagBy string
	var flagLimit int
	var flagProfile string

	cmd := &cobra.Command{
		Use:   "closest <origin> <candidate> [candidate...]",
		Short: "Rank candidate places by real drive time or distance from one origin, with an optional time threshold.",
		Long: `Rank candidate places by drive time (or distance) from one origin using a single OSRM table call.
Coordinates are lon,lat. Put -- before the coordinates when the first one is negative.

Use this command to rank many candidate destinations from ONE origin. Do NOT use it to split many jobs across several depots; use 'assign' instead. Do NOT use it to find which stop adds the least time to an A-to-B drive; use 'detour' instead.`,
		Example:     "  osrm-pp-cli closest 13.388860,52.517037 13.397634,52.529407 13.428555,52.523219 13.377704,52.516275 --within 15m --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "origin=13.388860,52.517037;candidate=13.397634,52.529407;candidate=13.428555,52.523219;candidate=13.377704,52.516275;--within=15m"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "closest")
			}
			coords, err := parseOSRMCoords(args)
			if err != nil {
				return osrmMissingInput(cmd, flags, "closest", err)
			}
			if len(coords) < 2 {
				return osrmMissingInput(cmd, flags, "closest", fmt.Errorf("need an origin and at least one candidate coordinate"))
			}
			if flagBy != "duration" && flagBy != "distance" {
				return usageErr(fmt.Errorf("invalid --by %q: must be duration or distance", flagBy))
			}
			if flagLimit < 0 {
				return usageErr(fmt.Errorf("invalid --limit %d: must be 0 (all) or more", flagLimit))
			}
			var within float64
			if flagWithin != "" {
				d, err := cliutil.ParseDurationLoose(flagWithin)
				if err != nil || d <= 0 {
					return usageErr(fmt.Errorf("invalid --within %q: use a duration like 15m or 1h", flagWithin))
				}
				within = d.Seconds()
			}
			var t osrmTable
			params := map[string]string{
				"sources":      "0",
				"destinations": osrmIndexList(1, len(coords)),
				"annotations":  "duration,distance",
			}
			if err := osrmCall(cmd, flags, "table", flagProfile, coords, params, &t); err != nil {
				return err
			}
			if err := requireMatrix(t, flagBy, 1); err != nil {
				return err
			}
			rows := rankClosest(t, coords[1:], flagBy, within, flagLimit)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No reachable candidates matched.")
				return nil
			}
			items := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				items = append(items, map[string]any{"rank": r.Rank, "candidate": "#" + strconv.Itoa(r.Index) + " " + r.Coordinate, "road": r.Name, "duration": r.Duration, "distance": r.Distance})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	cmd.Flags().StringVar(&flagWithin, "within", "", "Keep only candidates reachable within this drive time (e.g. 15m, 1h)")
	cmd.Flags().StringVar(&flagBy, "by", "duration", "Rank by duration or distance")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "Return at most this many candidates (0 = all)")
	cmd.Flags().StringVar(&flagProfile, "routing-profile", "driving", "OSRM routing profile (the public demo serves driving only)")
	return cmd
}
