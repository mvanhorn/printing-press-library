// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type alternateRow struct {
	IcaoID          string   `json:"icaoId"`
	Name            string   `json:"name"`
	DistanceNM      float64  `json:"distance_nm"`
	Category        string   `json:"flight_category"`
	LongestRunwayFt float64  `json:"longest_runway_ft"`
	CeilingFt       *float64 `json:"ceiling_ft"`
	VisibilitySM    *float64 `json:"visibility_sm"`
	Wind            string   `json:"wind,omitempty"`
	MetarRaw        string   `json:"metar_raw"`
}

type alternatesResult struct {
	Target            string         `json:"target"`
	RadiusNM          float64        `json:"radius_nm"`
	Min               string         `json:"min_category"`
	RunwayMinFt       float64        `json:"runway_min_ft"`
	StationsScanned   int            `json:"stations_scanned"`
	WithoutRunwayData int            `json:"without_runway_data"`
	Alternates        []alternateRow `json:"alternates"`
	Note              string         `json:"note,omitempty"`
	Notice            string         `json:"notice"`
}

// buildAlternates joins the latest METAR per station with that station's
// airport runway data and keeps those within the radius, long enough, and at
// or better than minCat.
func buildAlternates(target awcAirport, airports []awcAirport, metars []awcMetar, radiusNM float64, minCat string, runwayMin float64, limit int) alternatesResult {
	res := alternatesResult{Target: target.IcaoID, RadiusNM: radiusNM, Min: strings.ToUpper(minCat), RunwayMinFt: runwayMin, Alternates: []alternateRow{}, Notice: awcNotice}
	latest := map[string]awcMetar{}
	for _, m := range metars {
		if prev, ok := latest[m.IcaoID]; !ok || m.ObsTime > prev.ObsTime {
			latest[m.IcaoID] = m
		}
	}
	apByID := map[string]awcAirport{}
	for _, a := range airports {
		apByID[a.IcaoID] = a
	}
	minRank := categoryRank(minCat)
	for id, m := range latest {
		if id == "" || id == target.IcaoID || !m.Lat.Valid || !m.Lon.Valid {
			continue
		}
		d := haversineNM(target.Lat.Value, target.Lon.Value, m.Lat.Value, m.Lon.Value)
		if d > radiusNM {
			continue
		}
		res.StationsScanned++
		a, ok := apByID[id]
		if !ok || len(a.Runways) == 0 {
			res.WithoutRunwayData++
			continue
		}
		longest := longestRunwayFt(a)
		if longest < runwayMin {
			continue
		}
		cat := metarCategory(m)
		if !validCategory(cat) || categoryRank(cat) < minRank {
			continue
		}
		name := strings.TrimSpace(a.Name)
		if name == "" {
			name = m.Name
		}
		res.Alternates = append(res.Alternates, alternateRow{
			IcaoID: id, Name: name, DistanceNM: math.Round(d*10) / 10, Category: cat,
			LongestRunwayFt: longest, CeilingFt: optCeiling(m.Clouds, m.VertVis), VisibilitySM: optFloat(m.Visib),
			Wind: windText(m.Wdir, m.Wspd, m.Wgst), MetarRaw: m.RawOb,
		})
	}
	sort.SliceStable(res.Alternates, func(i, j int) bool {
		if res.Alternates[i].DistanceNM != res.Alternates[j].DistanceNM {
			return res.Alternates[i].DistanceNM < res.Alternates[j].DistanceNM
		}
		return res.Alternates[i].IcaoID < res.Alternates[j].IcaoID
	})
	if limit > 0 && len(res.Alternates) > limit {
		res.Alternates = res.Alternates[:limit]
	}
	if len(res.Alternates) == 0 {
		res.Note = fmt.Sprintf("no reporting airport within %.0f NM with a %.0f ft runway currently reports %s or better; widen --radius or lower --min", radiusNM, runwayMin, res.Min)
	}
	return res
}

func newNovelAlternatesCmd(flags *rootFlags) *cobra.Command {
	var radius, runwayMin float64
	var minCat string
	var limit int
	cmd := &cobra.Command{
		Use:   "alternates [ICAO]",
		Short: "Find nearby airports with long enough runways that currently meet a flight-category minimum, nearest first.",
		Long: "Find nearby airports with long enough runways that currently meet a flight-category minimum, nearest first.\n\n" +
			"Use this command to find usable airports near one specific airport. Do NOT use this command to survey a whole state's conditions; use 'categories' instead. " + awcNotice,
		Example: strings.Trim(`
  aviationweather-pp-cli alternates KPDX
  aviationweather-pp-cli alternates KSEA --radius 75 --min VFR --runway-min 5000 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "icao=KPDX"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			ids := normalizeIDs(args)
			if len(ids) != 1 {
				_ = cmd.Usage()
				return awcInputErr(cmd, flags, fmt.Errorf("exactly one airport ICAO identifier is required (e.g. KPDX)"))
			}
			if !validCategory(minCat) {
				return awcInputErr(cmd, flags, fmt.Errorf("--min must be one of LIFR, IFR, MVFR, VFR"))
			}
			if radius <= 0 || radius > 250 {
				return awcInputErr(cmd, flags, fmt.Errorf("--radius must be between 1 and 250 NM"))
			}
			// Validate inputs first so a dry run never previews an invalid call.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "alternates")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			var targets []awcAirport
			if err := awcGetJSON(ctx, c, "/airport", map[string]string{"ids": ids[0]}, &targets); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(targets) == 0 || !targets[0].Lat.Valid || !targets[0].Lon.Valid {
				return notFoundErr(fmt.Errorf("airport %s not found", ids[0]))
			}
			t := targets[0]
			box := bboxAround(t.Lat.Value, t.Lon.Value, radius)
			var metars []awcMetar
			if err := awcGetJSON(ctx, c, "/metar", map[string]string{"bbox": box}, &metars); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			// The airport endpoint does not answer bbox queries, so look up
			// runway data for the reporting stations by ID in one call.
			seen := map[string]bool{t.IcaoID: true}
			var stationIDs []string
			for _, m := range metars {
				if m.IcaoID != "" && !seen[m.IcaoID] {
					seen[m.IcaoID] = true
					stationIDs = append(stationIDs, m.IcaoID)
				}
			}
			sort.Strings(stationIDs)
			var airports []awcAirport
			if len(stationIDs) > 0 {
				if err := awcGetJSON(ctx, c, "/airport", map[string]string{"ids": strings.Join(stationIDs, ",")}, &airports); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
			}
			return flags.printJSON(cmd, buildAlternates(t, airports, metars, radius, minCat, runwayMin, limit))
		},
	}
	cmd.Flags().Float64Var(&radius, "radius", 50, "Search radius in nautical miles (1-250)")
	cmd.Flags().StringVar(&minCat, "min", "MVFR", "Worst current flight category to accept; MVFR accepts MVFR and VFR (LIFR, IFR, MVFR, VFR)")
	cmd.Flags().Float64Var(&runwayMin, "runway-min", 3000, "Minimum longest-runway length in feet")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum alternates to list (0 = all)")
	return cmd
}
