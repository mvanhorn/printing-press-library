// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/cliutil"

	"github.com/spf13/cobra"
)

type crawlStop struct {
	Stop       int        `json:"stop"`
	Brewery    breweryHit `json:"brewery"`
	LegKm      float64    `json:"leg_km"`
	LegMi      float64    `json:"leg_mi"`
	CumulKm    float64    `json:"cumulative_km"`
	FromOrigin float64    `json:"from_origin_km"`
}

type crawlView struct {
	Origin     [2]float64  `json:"origin"`
	RadiusKm   float64     `json:"radius_km"`
	Requested  int         `json:"requested_stops"`
	Stops      []crawlStop `json:"stops"`
	TotalKm    float64     `json:"total_km"`
	TotalMi    float64     `json:"total_mi"`
	Candidates int         `json:"candidates"`
	Source     string      `json:"source"`
	Partial    bool        `json:"partial_mirror,omitempty"`
	Note       string      `json:"note,omitempty"`
}

// planCrawl orders up to n candidates by greedy nearest-neighbor starting at
// the origin. Distances are straight-line.
func planCrawl(lat, lng float64, cands []breweryHit, n int) []crawlStop {
	remaining := append([]breweryHit(nil), cands...)
	stops := make([]crawlStop, 0, n)
	curLat, curLng := lat, lng
	cum := 0.0
	for len(stops) < n && len(remaining) > 0 {
		best, bestD := -1, 0.0
		for i, c := range remaining {
			d := haversineKm(curLat, curLng, *c.Latitude, *c.Longitude)
			if best == -1 || d < bestD || (d == bestD && c.Name < remaining[best].Name) {
				best, bestD = i, d
			}
		}
		next := remaining[best]
		remaining = append(remaining[:best], remaining[best+1:]...)
		cum += bestD
		stops = append(stops, crawlStop{
			Stop: len(stops) + 1, Brewery: next,
			LegKm: round2(bestD), LegMi: round2(bestD / 1.609344), CumulKm: round2(cum),
			FromOrigin: next.distKm(),
		})
		curLat, curLng = *next.Latitude, *next.Longitude
	}
	return stops
}

func newNovelCrawlCmd(flags *rootFlags) *cobra.Command {
	var lat, lng float64
	var radius, btype string
	var stopsN, maxScanPages int

	cmd := &cobra.Command{
		Use:   "crawl",
		Short: "An ordered visit route of N open breweries from a starting point, with per-leg and total distance.",
		Long: strings.Trim(`
Use this command to plan an ordered visit route of N breweries starting from a
point. Stops are chosen by greedy nearest-neighbor among open breweries inside
--radius. Distances are straight-line, not driving or walking.

Do NOT use it to list everything within a radius; use 'near' instead.`, "\n"),
		Example: strings.Trim(`
  openbrewerydb-pp-cli crawl --lat 39.7539 --lng=-104.9997 --stops 4 --radius 2km
  openbrewerydb-pp-cli crawl --lat 45.5231 --lng=-122.6765 --stops 3 --type brewpub --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "--lat=39.7539;--lng=-104.9997;--stops=4;--radius=2km",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if !cmd.Flags().Changed("lat") || !cmd.Flags().Changed("lng") {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--lat and --lng are required"))
			}
			if err := validateLatLng(lat, lng); err != nil {
				return err
			}
			if err := validateBreweryType(btype); err != nil {
				return err
			}
			if btype == "closed" || btype == "planning" {
				return usageErr(fmt.Errorf("--type %s is not visitable; crawl only routes open breweries", btype))
			}
			if stopsN < 1 || stopsN > 20 {
				return usageErr(fmt.Errorf("--stops must be between 1 and 20"))
			}
			radiusKm, err := parseDistanceKm(radius)
			if err != nil {
				return usageErr(fmt.Errorf("--radius: %w", err))
			}
			if maxScanPages < 1 {
				return usageErr(fmt.Errorf("--max-scan-pages must be at least 1"))
			}
			if cliutil.IsDogfoodEnv() && maxScanPages > 2 {
				maxScanPages = 2
			}
			// Preview only after every input check, so --dry-run rejects what a real run would.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "crawl")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			res, err := runRadius(ctx, flags, radiusQuery{Lat: lat, Lng: lng, RadiusKm: radiusKm, Type: btype, MaxScanPages: maxScanPages})
			noMirror := false
			if errors.Is(err, errNoMirror) {
				noMirrorHint(cmd.ErrOrStderr())
				res = radiusResult{Source: "local"}
				err, noMirror = nil, true
			}
			if err != nil {
				return err
			}
			stops := planCrawl(lat, lng, res.Hits, stopsN)
			view := crawlView{Origin: [2]float64{lat, lng}, RadiusKm: round2(radiusKm), Requested: stopsN, Stops: stops, Candidates: len(res.Hits), Source: res.Source}
			if len(stops) > 0 {
				view.TotalKm = stops[len(stops)-1].CumulKm
				view.TotalMi = round2(view.TotalKm / 1.609344)
			}
			view.Partial = noMirror || res.Partial
			if noMirror {
				view.Note = noMirrorNote
			} else if res.Partial {
				view.Note = partialMirrorNote
			} else if res.ScanCapHit && len(stops) < stopsN {
				view.Note = fmt.Sprintf("scan stopped at --max-scan-pages %d before reaching the radius edge; raise it for more stops", maxScanPages)
			} else if len(stops) < stopsN {
				view.Note = fmt.Sprintf("only %d open breweries within %.2f km; widen --radius for more stops", len(stops), radiusKm)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			for _, s := range stops {
				fmt.Fprintf(w, "%d. %-40s %-9s +%5.2f km (total %5.2f km)  %s\n", s.Stop, truncate(s.Brewery.Name, 40), s.Brewery.BreweryType, s.LegKm, s.CumulKm, s.Brewery.Street)
			}
			if view.Note != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), view.Note)
			}
			return nil
		},
	}
	cmd.Flags().Float64Var(&lat, "lat", 0, "Latitude of the starting point, e.g. 39.7539")
	cmd.Flags().Float64Var(&lng, "lng", 0, "Longitude of the starting point, e.g. -104.9997 (write --lng=-104.9997 for negative values)")
	cmd.Flags().IntVar(&stopsN, "stops", 4, "Number of breweries to visit (1-20)")
	cmd.Flags().StringVar(&radius, "radius", "3km", "Only consider breweries within this distance of the start (km, mi or m suffix)")
	cmd.Flags().StringVar(&btype, "type", "", "Only this brewery type, e.g. brewpub or micro")
	cmd.Flags().IntVar(&maxScanPages, "max-scan-pages", 5, "Maximum 200-row API pages to scan outward from the start (live mode)")
	return cmd
}
