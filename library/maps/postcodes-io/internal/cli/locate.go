// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type locatePlace struct {
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	LocalType     string  `json:"local_type"`
	CountyUnitary string  `json:"county_unitary"`
	Region        string  `json:"region"`
	Country       string  `json:"country"`
	Outcode       string  `json:"outcode"`
	Latitude      float64 `json:"latitude"`
	Longitude     float64 `json:"longitude"`
}

type locateAlt struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	LocalType     string `json:"local_type"`
	CountyUnitary string `json:"county_unitary"`
}

type locateView struct {
	Query        string           `json:"query"`
	Place        locatePlace      `json:"place"`
	Alternatives []locateAlt      `json:"alternatives"`
	Outcodes     []map[string]any `json:"outcodes"`
	Postcodes    []map[string]any `json:"postcodes"`
}

func newNovelLocateCmd(flags *rootFlags) *cobra.Command {
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "locate <place>",
		Short: "Go from a town or village name to its nearest outcodes and postcodes.",
		Long: strings.Trim(`
Resolve a place name (OS Open Names: cities, towns, villages, suburbs) to its
best match (cities before towns, suburbs, villages and hamlets; other
matching places are listed under alternatives; exact name matches rank
first), then return the outcodes and postcodes nearest to that place's
centre. Postcodes are searched within 2km first and fall back to postcodes.io's
wide search (up to 20km) for sparse rural areas.

Use this command to go from a town or village name to its postcodes and
outcodes. Do NOT use it to list matching place names only; use 'places search'
instead.`, "\n"),
		Example: strings.Trim(`
  postcodes-io-pp-cli locate "Ryde" --limit 5
  postcodes-io-pp-cli locate "Hebden Bridge" --agent --select place.name,outcodes.outcode,postcodes.postcode`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "place=Ryde",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "locate")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("place name is required"))
			}
			if flagLimit < 1 || flagLimit > 100 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 100"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			raw, _, err := getResult(ctx, c, "/places", map[string]string{"q": query, "limit": "20"})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var places []map[string]any
			if len(raw) > 0 {
				_ = json.Unmarshal(raw, &places)
			}
			if len(places) == 0 {
				return notFoundErr(fmt.Errorf("no place matching %q; try 'postcodes-io-pp-cli places search --query %q'", query, query))
			}
			sort.SliceStable(places, func(i, j int) bool {
				ei, ej := placeNameMatches(places[i], query), placeNameMatches(places[j], query)
				if ei != ej {
					return ei
				}
				return placeTypeRank(fieldString(places[i], "local_type")) < placeTypeRank(fieldString(places[j], "local_type"))
			})
			p := places[0]
			lat, okLat := floatField(p, "latitude")
			lon, okLon := floatField(p, "longitude")
			if !okLat || !okLon {
				return notFoundErr(fmt.Errorf("place %q has no coordinates", fieldString(p, "name_1")))
			}
			view := locateView{
				Query: query,
				Place: locatePlace{
					Code: fieldString(p, "code"), Name: fieldString(p, "name_1"),
					LocalType: fieldString(p, "local_type"), CountyUnitary: fieldString(p, "county_unitary"),
					Region: fieldString(p, "region"), Country: fieldString(p, "country"),
					Outcode: fieldString(p, "outcode"), Latitude: lat, Longitude: lon,
				},
				Alternatives: []locateAlt{},
				Outcodes:     []map[string]any{},
				Postcodes:    []map[string]any{},
			}
			if n2 := fieldString(p, "name_2"); n2 != "" && !strings.EqualFold(n2, view.Place.Name) {
				view.Place.Name += " / " + n2
			}
			maxAlts := min(5, flagLimit)
			for _, alt := range places[1:] {
				if len(view.Alternatives) == maxAlts {
					break
				}
				view.Alternatives = append(view.Alternatives, locateAlt{
					Code: fieldString(alt, "code"), Name: fieldString(alt, "name_1"),
					LocalType: fieldString(alt, "local_type"), CountyUnitary: fieldString(alt, "county_unitary"),
				})
			}
			coords := map[string]string{
				"lon":   strconv.FormatFloat(lon, 'f', -1, 64),
				"lat":   strconv.FormatFloat(lat, 'f', -1, 64),
				"limit": strconv.Itoa(flagLimit),
			}
			oc, _, err := getResult(ctx, c, "/outcodes", coords)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var outcodes []map[string]any
			if len(oc) > 0 {
				_ = json.Unmarshal(oc, &outcodes)
			}
			for _, o := range outcodes {
				view.Outcodes = append(view.Outcodes, map[string]any{
					"outcode":        o["outcode"],
					"admin_district": o["admin_district"],
					"latitude":       o["latitude"],
					"longitude":      o["longitude"],
				})
			}
			pcParams := map[string]string{"lon": coords["lon"], "lat": coords["lat"], "limit": coords["limit"], "radius": "2000"}
			pcRaw, _, err := getResult(ctx, c, "/postcodes", pcParams)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var postcodes []map[string]any
			if len(pcRaw) > 0 {
				_ = json.Unmarshal(pcRaw, &postcodes)
			}
			if len(postcodes) == 0 {
				wide := map[string]string{"lon": coords["lon"], "lat": coords["lat"], "widesearch": "true"}
				pcRaw, _, err = getResult(ctx, c, "/postcodes", wide)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if len(pcRaw) > 0 {
					_ = json.Unmarshal(pcRaw, &postcodes)
				}
				if len(postcodes) > flagLimit {
					postcodes = postcodes[:flagLimit]
				}
			}
			for _, pc := range postcodes {
				var distM any = pc["distance"]
				if d, ok := floatField(pc, "distance"); ok {
					distM = math.Round(d*10) / 10
				}
				view.Postcodes = append(view.Postcodes, map[string]any{
					"postcode":       pc["postcode"],
					"distance_m":     distM,
					"admin_district": pc["admin_district"],
					"admin_ward":     pc["admin_ward"],
				})
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s (%s, %s) %.5f,%.5f\n", view.Place.Name, view.Place.LocalType, view.Place.CountyUnitary, lat, lon)
				var ocs, pcs []string
				for _, o := range view.Outcodes {
					ocs = append(ocs, fmt.Sprint(o["outcode"]))
				}
				for _, pc := range view.Postcodes {
					pcs = append(pcs, fmt.Sprint(pc["postcode"]))
				}
				fmt.Fprintf(w, "outcodes:  %s\npostcodes: %s\n", strings.Join(ocs, ", "), strings.Join(pcs, ", "))
				if len(view.Alternatives) > 0 {
					var alts []string
					for _, a := range view.Alternatives {
						alts = append(alts, fmt.Sprintf("%s (%s, %s)", a.Name, a.LocalType, a.CountyUnitary))
					}
					fmt.Fprintf(w, "other matches: %s\n", strings.Join(alts, "; "))
				}
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().IntVar(&flagLimit, "limit", 5, "Max outcodes and postcodes to return (1-100); also caps alternatives (at most 5)")
	return cmd
}

// placeTypeRank orders OS Open Names local types so the most prominent
// settlement wins an ambiguous name ("Newport" -> the city, not a hamlet).
func placeTypeRank(localType string) int {
	switch localType {
	case "City":
		return 0
	case "Town":
		return 1
	case "Suburban Area":
		return 2
	case "Village":
		return 3
	case "Hamlet":
		return 4
	}
	return 5
}

// placeNameMatches reports whether the place's English or Welsh/Gaelic
// name equals the query (postcodes.io /places?q= is a prefix search).
func placeNameMatches(p map[string]any, query string) bool {
	return strings.EqualFold(fieldString(p, "name_1"), query) || strings.EqualFold(fieldString(p, "name_2"), query)
}
