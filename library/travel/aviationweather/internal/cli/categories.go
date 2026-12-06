// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type categoryRow struct {
	IcaoID       string   `json:"icaoId"`
	Name         string   `json:"name"`
	Category     string   `json:"flight_category"`
	CeilingFt    *float64 `json:"ceiling_ft"`
	VisibilitySM *float64 `json:"visibility_sm"`
	Wind         string   `json:"wind,omitempty"`
	ReportTime   string   `json:"report_time,omitempty"`
	MetarRaw     string   `json:"metar_raw"`
}

type categoriesResult struct {
	Selector        string         `json:"selector"`
	AtOrBelow       string         `json:"at_or_below,omitempty"`
	StationsScanned int            `json:"stations_scanned"`
	Counts          map[string]int `json:"counts"`
	Stations        []categoryRow  `json:"stations"`
	Note            string         `json:"note,omitempty"`
	Notice          string         `json:"notice"`
}

// buildCategories keeps the latest METAR per station, applies the --min
// filter (stations at that category or worse) and sorts worst first.
func buildCategories(metars []awcMetar, minCat string, limit int) categoriesResult {
	latest := map[string]awcMetar{}
	for _, m := range metars {
		if prev, ok := latest[m.IcaoID]; !ok || m.ObsTime > prev.ObsTime {
			latest[m.IcaoID] = m
		}
	}
	res := categoriesResult{Counts: map[string]int{"LIFR": 0, "IFR": 0, "MVFR": 0, "VFR": 0, "unknown": 0}, Stations: []categoryRow{}, Notice: awcNotice}
	minRank := 4
	if minCat != "" {
		minRank = categoryRank(minCat)
		res.AtOrBelow = strings.ToUpper(minCat)
	}
	var rows []categoryRow
	for _, m := range latest {
		cat := metarCategory(m)
		if validCategory(cat) {
			res.Counts[cat]++
		} else {
			res.Counts["unknown"]++
		}
		if minCat != "" && categoryRank(cat) > minRank {
			continue
		}
		rows = append(rows, categoryRow{
			IcaoID: m.IcaoID, Name: m.Name, Category: cat,
			CeilingFt: optCeiling(m.Clouds, m.VertVis), VisibilitySM: optFloat(m.Visib),
			Wind: windText(m.Wdir, m.Wspd, m.Wgst), ReportTime: m.ReportTime, MetarRaw: m.RawOb,
		})
	}
	res.StationsScanned = len(latest)
	sort.SliceStable(rows, func(i, j int) bool {
		ri, rj := categoryRank(rows[i].Category), categoryRank(rows[j].Category)
		if ri != rj {
			return ri < rj
		}
		ci, cj := 1e9, 1e9
		if rows[i].CeilingFt != nil {
			ci = *rows[i].CeilingFt
		}
		if rows[j].CeilingFt != nil {
			cj = *rows[j].CeilingFt
		}
		if ci != cj {
			return ci < cj
		}
		return rows[i].IcaoID < rows[j].IcaoID
	})
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	res.Stations = append(res.Stations, rows...)
	return res
}

func newNovelCategoriesCmd(flags *rootFlags) *cobra.Command {
	var bbox, minCat string
	var limit int
	cmd := &cobra.Command{
		Use:   "categories [@STATE | ICAO,ICAO...]",
		Short: "Scan a state or bounding box and list IFR and LIFR stations first, with category counts.",
		Long: "Scan a state or bounding box and list IFR and LIFR stations first, with category counts.\n\n" +
			"Use this command to scan a whole state or bounding box for IFR/LIFR pockets. Do NOT use this command to find usable airports near one specific airport; use 'alternates' instead. " + awcNotice,
		Example: strings.Trim(`
  aviationweather-pp-cli categories @WA
  aviationweather-pp-cli categories @OR --at-or-below IFR --agent
  aviationweather-pp-cli categories --bbox 45,-124,49,-117`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "selector=@WA"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			ids := normalizeIDs(args)
			if len(ids) == 0 && bbox == "" {
				_ = cmd.Usage()
				return awcInputErr(cmd, flags, fmt.Errorf("give a state selector like @WA, station IDs, or --bbox lat0,lon0,lat1,lon1"))
			}
			if minCat != "" && !validCategory(minCat) {
				return awcInputErr(cmd, flags, fmt.Errorf("--at-or-below must be one of LIFR, IFR, MVFR, VFR"))
			}
			// Validate inputs first so a dry run never previews an invalid call.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "categories")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			params := map[string]string{}
			selector := bbox
			if len(ids) > 0 {
				params["ids"] = strings.Join(ids, ",")
				selector = params["ids"]
			} else {
				params["bbox"] = bbox
			}
			var metars []awcMetar
			if err := awcGetJSON(ctx, c, "/metar", params, &metars); err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			res := buildCategories(metars, minCat, limit)
			res.Selector = selector
			if res.StationsScanned == 0 {
				res.Note = "no current METARs for this selector; check the state code or bounding box"
			} else if len(res.Stations) == 0 && minCat != "" {
				res.Note = fmt.Sprintf("no station is at %s or worse right now", strings.ToUpper(minCat))
			}
			return flags.printJSON(cmd, res)
		},
	}
	cmd.Flags().StringVar(&bbox, "bbox", "", "Bounding box lat0,lon0,lat1,lon1 instead of a state or station list")
	cmd.Flags().StringVar(&minCat, "at-or-below", "", "Only list stations at this category or worse (LIFR, IFR, MVFR, VFR); e.g. IFR lists IFR and LIFR")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum stations to list after sorting (0 = all)")
	return cmd
}
