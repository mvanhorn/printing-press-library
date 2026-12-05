// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type closestSite struct {
	Name       string  `json:"name"`
	Postcode   string  `json:"postcode"`
	DistanceKm float64 `json:"distance_km"`
	DistanceMi float64 `json:"distance_mi"`
	km         float64
}

type closestView struct {
	Target     string        `json:"target"`
	WithinKm   float64       `json:"within_km,omitempty"`
	Sites      []closestSite `json:"sites"`
	Unresolved []string      `json:"unresolved"`
}

type siteInput struct {
	name     string
	postcode string
}

func newNovelClosestCmd(flags *rootFlags) *cobra.Command {
	var flagFrom string
	var flagSites string
	var flagColumn string
	var flagNameCol string
	var flagWithin string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "closest <postcode>",
		Short: "Rank your own list of depots, stores or offices by distance from a postcode, optionally within a radius.",
		Long: strings.Trim(`
Rank your own locations (depots, stores, offices) by straight-line distance from
a target postcode. Locations come from a CSV (--from, with a postcode column and
an optional name column) or inline via --sites "Name=POSTCODE,...". Everything
is geocoded with bulk lookups; locations postcodes.io cannot resolve are listed
under unresolved.

Use this command to rank your own list of locations by distance from a postcode.
Do NOT use it to find nearby postcodes in the national dataset; use
'postcodes nearest' instead.`, "\n"),
		Example: strings.Trim(`
  postcodes-io-pp-cli closest SW1A2AA --sites "Leeds=LS1 1UR,Edinburgh=EH1 2NG,Bristol=BS1 4DJ" --agent
  postcodes-io-pp-cli closest "M1 1AE" --from depots.csv --within 30mi --limit 3`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "postcode=SW1A2AA;--sites=Leeds=LS11UR,Edinburgh=EH12NG",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "closest")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("closest takes exactly one target postcode"))
			}
			if (flagFrom == "") == (flagSites == "") {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one of --from <file> or --sites"))
			}
			withinKm, err := parseDistance(flagWithin)
			if err != nil {
				return usageErr(err)
			}
			if flagLimit < 0 {
				return usageErr(fmt.Errorf("--limit must be >= 0"))
			}
			var sites []siteInput
			if flagSites != "" {
				for _, item := range splitList(flagSites) {
					name, pc, ok := strings.Cut(item, "=")
					if !ok {
						name, pc = item, item
					}
					sites = append(sites, siteInput{name: strings.TrimSpace(name), postcode: strings.TrimSpace(pc)})
				}
			} else {
				table, err := readCSVTable(flagFrom)
				if err != nil {
					return err
				}
				if len(table) == 0 {
					return usageErr(fmt.Errorf("%s is empty", flagFrom))
				}
				pcIdx, nameIdx, start := columnIndex(table[0], flagColumn), columnIndex(table[0], flagNameCol), 1
				if pcIdx < 0 {
					if len(table[0]) > 1 {
						return usageErr(fmt.Errorf("column %q not found in %s header %v; pass --column", flagColumn, flagFrom, table[0]))
					}
					pcIdx, nameIdx, start = 0, -1, firstDataRow(table, flagColumn)
				}
				for _, row := range table[start:] {
					if pcIdx >= len(row) || strings.TrimSpace(row[pcIdx]) == "" {
						continue
					}
					s := siteInput{postcode: strings.TrimSpace(row[pcIdx])}
					s.name = s.postcode
					if nameIdx >= 0 && nameIdx < len(row) && strings.TrimSpace(row[nameIdx]) != "" {
						s.name = strings.TrimSpace(row[nameIdx])
					}
					sites = append(sites, s)
				}
			}
			if len(sites) == 0 {
				return usageErr(fmt.Errorf("no locations found to rank"))
			}

			queries := []string{args[0]}
			for _, s := range sites {
				queries = append(queries, s.postcode)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			found, err := bulkLookup(cmd.Context(), c, queries)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			target := found[args[0]]
			tLat, ok1 := floatField(target, "latitude")
			tLon, ok2 := floatField(target, "longitude")
			if target == nil {
				return notFoundErr(fmt.Errorf("target postcode %q not found; run 'postcodes-io-pp-cli check %s'", args[0], args[0]))
			}
			if !ok1 || !ok2 {
				return notFoundErr(fmt.Errorf("target postcode %q has no coordinates (postcodes.io returns null lat/lon for some non-geographic postcodes)", args[0]))
			}
			view := closestView{Target: fieldString(target, "postcode"), WithinKm: withinKm, Sites: []closestSite{}, Unresolved: []string{}}
			for _, s := range sites {
				rec := found[s.postcode]
				lat, okLat := floatField(rec, "latitude")
				lon, okLon := floatField(rec, "longitude")
				if rec == nil || !okLat || !okLon {
					view.Unresolved = append(view.Unresolved, s.name)
					continue
				}
				km := haversineKm(tLat, tLon, lat, lon)
				if withinKm > 0 && km > withinKm {
					continue
				}
				view.Sites = append(view.Sites, closestSite{
					Name:       s.name,
					Postcode:   fieldString(rec, "postcode"),
					DistanceKm: round2(km),
					DistanceMi: round2(km / kmPerMile),
					km:         km,
				})
			}
			sort.SliceStable(view.Sites, func(i, j int) bool { return view.Sites[i].km < view.Sites[j].km })
			if flagLimit > 0 && len(view.Sites) > flagLimit {
				view.Sites = view.Sites[:flagLimit]
			}
			if len(view.Unresolved) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d locations could not be geocoded: %s\n", len(view.Unresolved), len(sites), strings.Join(view.Unresolved, ", "))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := make([]map[string]any, 0, len(view.Sites))
				for _, s := range view.Sites {
					rows = append(rows, map[string]any{"name": s.Name, "postcode": s.Postcode, "km": s.DistanceKm, "miles": s.DistanceMi})
				}
				if len(rows) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "no locations within range")
					return nil
				}
				return printAutoTable(cmd.OutOrStdout(), rows)
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&flagFrom, "from", "", "CSV (or one-per-line) file of your locations (- for stdin)")
	cmd.Flags().StringVar(&flagSites, "sites", "", "Inline locations as comma-separated Name=POSTCODE (or bare postcodes)")
	cmd.Flags().StringVar(&flagColumn, "column", "postcode", "CSV header of the postcode column in --from")
	cmd.Flags().StringVar(&flagNameCol, "name-col", "name", "CSV header of the location name column in --from")
	cmd.Flags().StringVar(&flagWithin, "within", "", "Only keep locations within this distance, e.g. 30mi, 50km, 800m")
	cmd.Flags().IntVar(&flagLimit, "limit", 5, "Max locations to return (0 for all)")
	return cmd
}
