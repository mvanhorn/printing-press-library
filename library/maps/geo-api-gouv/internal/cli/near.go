// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type nearRow struct {
	Code            string  `json:"code"`
	Nom             string  `json:"nom"`
	CodeDepartement string  `json:"codeDepartement"`
	Population      int64   `json:"population"`
	DistanceKm      float64 `json:"distance_km"`
}

// nearestCommunes returns communes ordered by distance from (lat, lon),
// within radiusKm when > 0, keeping at most limit rows.
func nearestCommunes(communes []geoCommune, lat, lon, radiusKm float64, minPop int64, limit int) []nearRow {
	type cand struct {
		row nearRow
		d   float64
	}
	cands := make([]cand, 0)
	for _, c := range communes {
		if c.Centre == nil || len(c.Centre.Coordinates) < 2 || c.Population < minPop {
			continue
		}
		d := haversineKm(lat, lon, c.Centre.Coordinates[1], c.Centre.Coordinates[0])
		if radiusKm > 0 && d > radiusKm {
			continue
		}
		cands = append(cands, cand{row: nearRow{Code: c.Code, Nom: c.Nom, CodeDepartement: c.CodeDepartement, Population: c.Population}, d: d})
	}
	// Sort and cut on the full-precision distance; rounding happens only for
	// display, so two centres a few metres apart never swap order.
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].d == cands[j].d {
			return cands[i].row.Code < cands[j].row.Code
		}
		return cands[i].d < cands[j].d
	})
	if limit > 0 && len(cands) > limit {
		cands = cands[:limit]
	}
	rows := make([]nearRow, 0, len(cands))
	for _, c := range cands {
		c.row.DistanceKm = math.Round(c.d*100) / 100
		rows = append(rows, c.row)
	}
	return rows
}

func newNovelNearCmd(flags *rootFlags) *cobra.Command {
	var radius float64
	var minPop int64
	var limit int
	var dbPath string
	var latFlag, lonFlag string
	cmd := &cobra.Command{
		Use:   "near [lat,lon]",
		Short: "Find communes within a radius of a point, or the nearest ones, filtered by population.",
		Long: strings.Trim(`
Find communes near a point using the synced commune centres. API Géo only does
point-in-polygon lookups (and returns nothing for points offshore or on a
border); near computes great-circle distances locally. With --radius it keeps
communes inside that many km, otherwise it returns the --limit nearest.
Give the point as --lat/--lon or as one "lat,lon" argument (use the flags or the
comma form for negative longitudes, which a shell parser would read as flags).
Run 'sync --resources communes' first.`, "\n"),
		Example: strings.Trim(`
  geo-api-gouv-pp-cli near --lat 48.11 --lon -1.68 --radius 20 --min-pop 5000 --agent
  geo-api-gouv-pp-cli near 43.2965,5.3698 --limit 5`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "--lat=48.11;--lon=-1.68;--radius=10"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "near")
			}
			latS, lonS := latFlag, lonFlag
			switch {
			case len(args) == 1 && strings.Contains(args[0], ","):
				parts := strings.SplitN(args[0], ",", 2)
				latS, lonS = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
			case len(args) == 2:
				latS, lonS = args[0], args[1]
			case len(args) > 0:
				return usageErr(fmt.Errorf("pass the point as 'lat,lon' or with --lat and --lon"))
			}
			if latS == "" || lonS == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("latitude and longitude are required, e.g. 'near --lat 48.11 --lon -1.68'"))
			}
			lat, errLat := strconv.ParseFloat(latS, 64)
			lon, errLon := strconv.ParseFloat(lonS, 64)
			if errLat != nil || errLon != nil || !isFinite(lat) || !isFinite(lon) || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
				return usageErr(fmt.Errorf("invalid coordinates %q %q: expected decimal degrees lat (-90..90) and lon (-180..180)", latS, lonS))
			}
			if !isFinite(radius) || radius < 0 || limit < 0 {
				return usageErr(fmt.Errorf("--radius must be a finite non-negative number and --limit must not be negative"))
			}
			// With --radius the radius is the filter; only an explicit --limit caps it.
			if radius > 0 && !cmd.Flags().Changed("limit") {
				limit = 0
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, err := openGeoStore(ctx, cmd, dbPath, "communes")
			if err != nil {
				return err
			}
			if db == nil {
				return printJSONOrEmpty(cmd, flags, make([]nearRow, 0))
			}
			defer db.Close()
			if !hintIfUnsynced(cmd, db, "communes") {
				hintIfStale(cmd, db, "communes", flags.maxAge)
			}
			warnIfMirrorIncomplete(ctx, cmd, db, "communes")
			communes, err := loadLocalCommunes(ctx, db, "", "", "")
			if err != nil {
				return err
			}
			rows := nearestCommunes(communes, lat, lon, radius, minPop, limit)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "code", "nom", "population", "distance_km")
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No synced communes match; widen --radius or lower --min-pop.")
				return nil
			}
			for _, r := range rows {
				fmt.Fprintf(cmd.OutOrStdout(), "%.2f km\t%s\t%s\t%s\tpop %d\n", r.DistanceKm, r.Code, r.Nom, r.CodeDepartement, r.Population)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&latFlag, "lat", "", "Latitude in decimal degrees (e.g. 48.11)")
	cmd.Flags().StringVar(&lonFlag, "lon", "", "Longitude in decimal degrees (e.g. -1.68)")
	cmd.Flags().Float64Var(&radius, "radius", 0, "Search radius in kilometres (0 returns the nearest --limit communes)")
	cmd.Flags().Int64Var(&minPop, "min-pop", 0, "Only include communes with at least this population")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum communes to return (default 10; with --radius, all inside it unless set)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database path (default: resolved data directory data.db)")
	return cmd
}

// isFinite rejects NaN and ±Inf, which slip past range comparisons.
func isFinite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
