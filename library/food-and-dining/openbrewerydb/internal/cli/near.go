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

type nearView struct {
	Origin        [2]float64   `json:"origin"`
	RadiusKm      float64      `json:"radius_km"`
	Count         int          `json:"count"`
	WithinRadius  int          `json:"within_radius"`
	Truncated     bool         `json:"truncated,omitempty"`
	Results       []breweryHit `json:"results"`
	ScannedRows   int          `json:"scanned_breweries"`
	MaxScanPages  int          `json:"max_scan_pages"`
	Source        string       `json:"source"`
	IncludeClosed bool         `json:"include_closed"`
	Partial       bool         `json:"partial_mirror,omitempty"`
	Note          string       `json:"note,omitempty"`
}

func newNovelNearCmd(flags *rootFlags) *cobra.Command {
	var lat, lng float64
	var radius, btype string
	var includeClosed bool
	var limit, maxScanPages int

	cmd := &cobra.Command{
		Use:   "near",
		Short: "Breweries within a real radius of a point, nearest first",
		Long: strings.Trim(`
Use this command to find breweries within a fixed distance of a point, with
distances shown and closed/planning breweries hidden by default
(--include-closed to show them). Distances are straight-line (haversine).

Do NOT use it for plain nearest-first ordering without a cutoff; use
'breweries list --by-dist' instead. For a multi-stop ordered route, use 'crawl'.`, "\n"),
		Example: strings.Trim(`
  openbrewerydb-pp-cli near --lat 45.5231 --lng=-122.6765 --radius 3mi
  openbrewerydb-pp-cli near --lat 47.6062 --lng=-122.3321 --radius 2km --type brewpub --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "--lat=45.5231;--lng=-122.6765;--radius=3mi",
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
			radiusKm, err := parseDistanceKm(radius)
			if err != nil {
				return usageErr(fmt.Errorf("--radius: %w", err))
			}
			if limit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			if maxScanPages < 1 {
				return usageErr(fmt.Errorf("--max-scan-pages must be at least 1"))
			}
			if cliutil.IsDogfoodEnv() && maxScanPages > 2 {
				maxScanPages = 2
			}
			// Preview only after every input check, so --dry-run rejects what a real run would.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "near")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			q := radiusQuery{Lat: lat, Lng: lng, RadiusKm: radiusKm, Type: btype, IncludeClosed: includeClosed, MaxScanPages: maxScanPages}
			res, err := runRadius(ctx, flags, q)
			noMirror := false
			if errors.Is(err, errNoMirror) {
				noMirrorHint(cmd.ErrOrStderr())
				res = radiusResult{Source: "local"}
				err, noMirror = nil, true
			}
			if err != nil {
				return err
			}
			hits := res.Hits
			withinRadius := len(hits)
			truncated := len(hits) > limit
			if truncated {
				hits = hits[:limit]
			}
			if hits == nil {
				hits = []breweryHit{}
			}
			view := nearView{
				Origin: [2]float64{lat, lng}, RadiusKm: round2(radiusKm), Count: len(hits), WithinRadius: withinRadius, Truncated: truncated, Results: hits,
				ScannedRows: res.Scanned, MaxScanPages: maxScanPages, Source: res.Source, IncludeClosed: includeClosed,
			}
			view.Partial = noMirror || res.Partial
			if noMirror {
				view.Note = noMirrorNote
			} else if res.Partial {
				view.Note = partialMirrorNote
			} else if res.ScanCapHit {
				view.Note = fmt.Sprintf("scan stopped at --max-scan-pages %d before reaching the radius edge; raise it to widen the search", maxScanPages)
			} else if len(hits) == 0 {
				view.Note = fmt.Sprintf("no matching breweries within %.2f km", radiusKm)
			} else if truncated {
				view.Note = fmt.Sprintf("showing the nearest %d of %d breweries within %.2f km; raise --limit to see more", len(hits), withinRadius, radiusKm)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			if len(hits) == 0 {
				fmt.Fprintln(w, view.Note)
				return nil
			}
			for i, h := range hits {
				fmt.Fprintf(w, "%2d. %-40s %-10s %6.2f km  %s, %s\n", i+1, truncate(h.Name, 40), h.BreweryType, h.distKm(), h.City, h.State)
			}
			if view.Note != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), view.Note)
			}
			return nil
		},
	}
	cmd.Flags().Float64Var(&lat, "lat", 0, "Latitude of the origin point, e.g. 45.5231")
	cmd.Flags().Float64Var(&lng, "lng", 0, "Longitude of the origin point, e.g. -122.6765 (write --lng=-122.6765 for negative values)")
	cmd.Flags().StringVar(&radius, "radius", "5km", "Search radius: km, mi or m suffix (e.g. 5km, 3mi, 800m); a bare number is km")
	cmd.Flags().StringVar(&btype, "type", "", "Only this brewery type: "+strings.Join(validBreweryTypes, ", "))
	cmd.Flags().BoolVar(&includeClosed, "include-closed", false, "Include closed and planning breweries (hidden by default)")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum breweries to return")
	cmd.Flags().IntVar(&maxScanPages, "max-scan-pages", 5, "Maximum 200-row API pages to scan outward from the point (live mode)")
	return cmd
}
