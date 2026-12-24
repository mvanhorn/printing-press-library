// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type hotspotCity struct {
	City  string `json:"city"`
	State string `json:"state_province"`
	Count int    `json:"count"`
}

type hotspot struct {
	Rank      int            `json:"rank"`
	Count     int            `json:"count"`
	CenterLat float64        `json:"centroid_lat"`
	CenterLng float64        `json:"centroid_lng"`
	TopCities []hotspotCity  `json:"top_cities"`
	ByType    map[string]int `json:"by_type"`
}

type hotspotsView struct {
	CellKm   float64   `json:"cell_km"`
	Counted  int       `json:"breweries_counted"`
	Hotspots []hotspot `json:"hotspots"`
	Partial  bool      `json:"partial_mirror"`
	Note     string    `json:"note,omitempty"`
}

type cellKey struct{ row, col int }

type cellAcc struct {
	n      int
	sumLat float64
	sumLng float64
	cities map[string]*hotspotCity
	types  map[string]int
}

// gridCell bins a point into an approximately equal-area cell of size km.
// Rows are latitude bands; columns are scaled by the band's cosine.
func gridCell(lat, lng, cellKm float64) cellKey {
	const kmPerDeg = 111.32
	row := int(math.Floor(lat * kmPerDeg / cellKm))
	bandLat := (float64(row) + 0.5) * cellKm / kmPerDeg
	cos := math.Cos(bandLat * math.Pi / 180)
	if cos < 0.01 {
		cos = 0.01
	}
	col := int(math.Floor(lng * kmPerDeg * cos / cellKm))
	return cellKey{row, col}
}

func newNovelHotspotsCmd(flags *rootFlags) *cobra.Command {
	var cell, country, state, btype string
	var includeClosed bool
	var limit int

	cmd := &cobra.Command{
		Use:   "hotspots",
		Short: "Geographic clusters of breweries on an equal-size grid, with count, centroid and top cities per cell.",
		Long: strings.Trim(`
Use this command to find geographic clusters of breweries regardless of state or
city boundaries. Synced breweries with coordinates are binned into square cells
of --cell size and the densest cells are ranked. A large metro can span two
neighboring cells; use a bigger --cell to merge them. Requires a prior
'sync --resources breweries'.

Do NOT use it for counts by state, country or type; use 'breweries meta' instead.`, "\n"),
		Example: strings.Trim(`
  openbrewerydb-pp-cli hotspots --cell 25km --country "United States" --limit 5
  openbrewerydb-pp-cli hotspots --cell 10km --state colorado --type micro --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cellKm, err := parseDistanceKm(cell)
			if err != nil {
				return usageErr(fmt.Errorf("--cell: %w", err))
			}
			if cellKm < 0.5 || cellKm > 1000 {
				return usageErr(fmt.Errorf("--cell must be between 0.5km and 1000km"))
			}
			if err := validateBreweryType(btype); err != nil {
				return err
			}
			if limit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			// Preview only after every input check, so --dry-run rejects what a real run would.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "hotspots")
			}
			view := hotspotsView{CellKm: round2(cellKm), Hotspots: []hotspot{}}
			rows, db, ok, err := loadLocalBreweries(cmd.Context())
			if err != nil {
				return err
			}
			if !ok {
				noMirrorHint(cmd.ErrOrStderr())
				view.Note = "no local mirror; run: openbrewerydb-pp-cli sync --resources breweries"
				view.Partial = true
				return emitHotspots(cmd, flags, view)
			}
			defer db.Close()
			if !hintIfUnsynced(cmd, db, breweryResource) {
				hintIfStale(cmd, db, breweryResource, flags.maxAge)
			}
			view.Partial = !mirrorComplete(cmd.Context(), db)
			cells := map[cellKey]*cellAcc{}
			for _, b := range rows {
				if !b.hasCoords() {
					continue
				}
				if country != "" && normPlace(b.Country) != normPlace(country) {
					continue
				}
				if state != "" && normPlace(b.StateProvince) != normPlace(state) {
					continue
				}
				if btype != "" && b.BreweryType != btype {
					continue
				}
				if !includeClosed && !b.isOpen() && btype == "" {
					continue
				}
				k := gridCell(*b.Latitude, *b.Longitude, cellKm)
				a := cells[k]
				if a == nil {
					a = &cellAcc{cities: map[string]*hotspotCity{}, types: map[string]int{}}
					cells[k] = a
				}
				a.n++
				view.Counted++
				a.sumLat += *b.Latitude
				a.sumLng += *b.Longitude
				ck := b.City + "|" + b.StateProvince
				if a.cities[ck] == nil {
					a.cities[ck] = &hotspotCity{City: b.City, State: b.StateProvince}
				}
				a.cities[ck].Count++
				a.types[b.BreweryType]++
			}
			accs := make([]*cellAcc, 0, len(cells))
			for _, a := range cells {
				accs = append(accs, a)
			}
			sort.Slice(accs, func(i, j int) bool {
				if accs[i].n != accs[j].n {
					return accs[i].n > accs[j].n
				}
				li, lj := accs[i].sumLat/float64(accs[i].n), accs[j].sumLat/float64(accs[j].n)
				if li != lj {
					return li > lj
				}
				return accs[i].sumLng/float64(accs[i].n) < accs[j].sumLng/float64(accs[j].n)
			})
			for i, a := range accs {
				if i >= limit {
					break
				}
				cs := make([]hotspotCity, 0, len(a.cities))
				for _, c := range a.cities {
					cs = append(cs, *c)
				}
				sort.Slice(cs, func(x, y int) bool {
					if cs[x].Count != cs[y].Count {
						return cs[x].Count > cs[y].Count
					}
					return cs[x].City < cs[y].City
				})
				if len(cs) > 3 {
					cs = cs[:3]
				}
				view.Hotspots = append(view.Hotspots, hotspot{
					Rank: i + 1, Count: a.n,
					CenterLat: math.Round(a.sumLat/float64(a.n)*1e4) / 1e4,
					CenterLng: math.Round(a.sumLng/float64(a.n)*1e4) / 1e4,
					TopCities: cs, ByType: a.types,
				})
			}
			if len(view.Hotspots) == 0 {
				view.Note = "no synced breweries with coordinates match these filters"
			} else if view.Partial {
				view.Note = partialMirrorNote
			}
			return emitHotspots(cmd, flags, view)
		},
	}
	cmd.Flags().StringVar(&cell, "cell", "25km", "Grid cell size (km, mi or m suffix), e.g. 10km")
	cmd.Flags().StringVar(&country, "country", "", "Only breweries in this country, e.g. \"United States\"")
	cmd.Flags().StringVar(&state, "state", "", "Only breweries in this state or province, e.g. colorado")
	cmd.Flags().StringVar(&btype, "type", "", "Only this brewery type, e.g. micro")
	cmd.Flags().BoolVar(&includeClosed, "include-closed", false, "Count closed and planning breweries too")
	cmd.Flags().IntVar(&limit, "limit", 10, "Number of hotspots to return")
	return cmd
}

func emitHotspots(cmd *cobra.Command, flags *rootFlags, view hotspotsView) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), view, flags)
	}
	w := cmd.OutOrStdout()
	if view.Note != "" {
		fmt.Fprintln(w, view.Note)
	}
	for _, h := range view.Hotspots {
		var names []string
		for _, c := range h.TopCities {
			names = append(names, fmt.Sprintf("%s (%d)", c.City, c.Count))
		}
		fmt.Fprintf(w, "%2d. %4d breweries near %.4f,%.4f  %s\n", h.Rank, h.Count, h.CenterLat, h.CenterLng, strings.Join(names, ", "))
	}
	return nil
}
