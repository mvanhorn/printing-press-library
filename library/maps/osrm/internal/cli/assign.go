// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

type assignRow struct {
	Job        int     `json:"job"`
	JobCoord   string  `json:"job_coordinate"`
	Depot      int     `json:"depot"`
	DepotCoord string  `json:"depot_coordinate"`
	DurationS  float64 `json:"duration_s"`
	DistanceM  float64 `json:"distance_m"`
	Duration   string  `json:"duration"`
	Distance   string  `json:"distance"`
	Reachable  bool    `json:"reachable"`
}

type assignDepot struct {
	Depot      int     `json:"depot"`
	Coordinate string  `json:"coordinate"`
	Jobs       int     `json:"jobs"`
	TotalS     float64 `json:"total_duration_s"`
}

type assignResult struct {
	Assignments []assignRow   `json:"assignments"`
	Depots      []assignDepot `json:"depots"`
}

// computeAssign picks, for each job column, the depot row with the lowest
// duration (or distance). Jobs no depot can reach are reported unreachable.
func computeAssign(t osrmTable, depots, jobs []osrmCoord, by string) assignResult {
	res := assignResult{Assignments: make([]assignRow, 0, len(jobs)), Depots: make([]assignDepot, 0, len(depots))}
	for i, d := range depots {
		res.Depots = append(res.Depots, assignDepot{Depot: i + 1, Coordinate: d.Input})
	}
	matrix := t.Durations
	if by == "distance" {
		matrix = t.Distances
	}
	for j, job := range jobs {
		best := -1
		bestV := 0.0
		for i := range depots {
			v, ok := matrixCell(matrix, i, j)
			if ok && (best < 0 || v < bestV) {
				best, bestV = i, v
			}
		}
		row := assignRow{Job: j + 1, JobCoord: job.Input, DurationS: -1, DistanceM: -1, Duration: "-", Distance: "-"}
		if best >= 0 {
			dur, okD := matrixCell(t.Durations, best, j)
			dist, okM := matrixCell(t.Distances, best, j)
			row.Depot = best + 1
			row.DepotCoord = depots[best].Input
			row.Reachable = true
			if okD {
				row.DurationS, row.Duration = round1(dur), humanDuration(dur)
				res.Depots[best].TotalS = round1(res.Depots[best].TotalS + dur)
			}
			if okM {
				row.DistanceM, row.Distance = round1(dist), humanDistance(dist)
			}
			res.Depots[best].Jobs++
		}
		res.Assignments = append(res.Assignments, row)
	}
	return res
}

func newNovelAssignCmd(flags *rootFlags) *cobra.Command {
	var flagFrom, flagTo, flagBy, flagProfile string

	cmd := &cobra.Command{
		Use:   "assign",
		Short: "Give each job its nearest depot or driver by drive time, with per-depot job counts.",
		Long: `Assign every job to its nearest depot (or driver) using one OSRM table call with depots as sources and jobs as destinations.
Lists are semicolon-separated lon,lat pairs.

Use this command to give each job its nearest depot or driver from several origins. Do NOT use it to rank candidates from a single origin; use 'closest' instead.`,
		Example:     "  osrm-pp-cli assign --from '13.388860,52.517037;13.428555,52.523219' --to '13.397634,52.529407;13.377704,52.516275;13.412950,52.521918' --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "assign")
			}
			if flagFrom == "" || flagTo == "" {
				return osrmMissingInput(cmd, flags, "assign", fmt.Errorf("--from and --to are required"))
			}
			if flagBy != "duration" && flagBy != "distance" {
				return usageErr(fmt.Errorf("invalid --by %q: must be duration or distance", flagBy))
			}
			depots, err := parseOSRMCoords([]string{flagFrom})
			if err != nil {
				return osrmMissingInput(cmd, flags, "assign", err)
			}
			jobs, err := parseOSRMCoords([]string{flagTo})
			if err != nil {
				return osrmMissingInput(cmd, flags, "assign", err)
			}
			if len(depots) == 0 || len(jobs) == 0 {
				return usageErr(fmt.Errorf("--from and --to each need at least one lon,lat coordinate"))
			}
			all := append(append([]osrmCoord{}, depots...), jobs...)
			params := map[string]string{
				"sources":      osrmIndexList(0, len(depots)),
				"destinations": osrmIndexList(len(depots), len(all)),
				"annotations":  "duration,distance",
			}
			var t osrmTable
			if err := osrmCall(cmd, flags, "table", flagProfile, all, params, &t); err != nil {
				return err
			}
			if err := requireMatrix(t, flagBy, len(depots)); err != nil {
				return err
			}
			res := computeAssign(t, depots, jobs, flagBy)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			items := make([]map[string]any, 0, len(res.Assignments))
			for _, r := range res.Assignments {
				depot := "unreachable"
				if r.Reachable {
					depot = "#" + strconv.Itoa(r.Depot) + " " + r.DepotCoord
				}
				items = append(items, map[string]any{"job": "#" + strconv.Itoa(r.Job) + " " + r.JobCoord, "depot": depot, "duration": r.Duration, "distance": r.Distance})
			}
			if err := printAutoTable(cmd.OutOrStdout(), items); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout())
			for _, d := range res.Depots {
				fmt.Fprintf(cmd.OutOrStdout(), "depot #%d %s: %d job(s), %s total drive\n", d.Depot, d.Coordinate, d.Jobs, humanDuration(d.TotalS))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagFrom, "from", "", "Depots or drivers: semicolon-separated lon,lat pairs")
	cmd.Flags().StringVar(&flagTo, "to", "", "Jobs: semicolon-separated lon,lat pairs")
	cmd.Flags().StringVar(&flagBy, "by", "duration", "Pick the nearest depot by duration or distance")
	cmd.Flags().StringVar(&flagProfile, "routing-profile", "driving", "OSRM routing profile (the public demo serves driving only)")
	return cmd
}
