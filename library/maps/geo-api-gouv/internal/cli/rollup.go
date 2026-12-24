// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type rollupCommuneRef struct {
	Code       string `json:"code"`
	Nom        string `json:"nom"`
	Population int64  `json:"population"`
}

type rollupResult struct {
	ScopeType               string            `json:"scope_type"`
	ScopeCode               string            `json:"scope_code"`
	ScopeName               string            `json:"scope_name,omitempty"`
	Communes                int               `json:"communes"`
	Population              int64             `json:"population"`
	SurfaceHa               float64           `json:"surface_ha"`
	SurfaceKm2              float64           `json:"surface_km2"`
	DensityPerKm2           float64           `json:"density_per_km2"`
	MedianCommunePopulation float64           `json:"median_commune_population"`
	Largest                 *rollupCommuneRef `json:"largest,omitempty"`
	Smallest                *rollupCommuneRef `json:"smallest,omitempty"`
	EpciReportedPopulation  *int64            `json:"epci_reported_population,omitempty"`
	Note                    string            `json:"note,omitempty"`
}

// computeRollup aggregates a set of communes into territory totals.
func computeRollup(communes []geoCommune) rollupResult {
	var res rollupResult
	res.Communes = len(communes)
	if len(communes) == 0 {
		return res
	}
	pops := make([]int64, 0, len(communes))
	var largest, smallest *geoCommune
	for i := range communes {
		c := &communes[i]
		res.Population += c.Population
		res.SurfaceHa += c.Surface
		pops = append(pops, c.Population)
		if largest == nil || c.Population > largest.Population {
			largest = c
		}
		if smallest == nil || c.Population < smallest.Population {
			smallest = c
		}
	}
	sort.Slice(pops, func(i, j int) bool { return pops[i] < pops[j] })
	n := len(pops)
	if n%2 == 1 {
		res.MedianCommunePopulation = float64(pops[n/2])
	} else {
		res.MedianCommunePopulation = float64(pops[n/2-1]+pops[n/2]) / 2
	}
	res.SurfaceHa = math.Round(res.SurfaceHa*100) / 100
	res.SurfaceKm2 = math.Round(res.SurfaceHa) / 100
	res.DensityPerKm2 = densityPerKm2(res.Population, res.SurfaceHa)
	res.Largest = &rollupCommuneRef{Code: largest.Code, Nom: largest.Nom, Population: largest.Population}
	res.Smallest = &rollupCommuneRef{Code: smallest.Code, Nom: smallest.Nom, Population: smallest.Population}
	return res
}

func newNovelRollupCmd(flags *rootFlags) *cobra.Command {
	var dept, region, epci, dbPath string
	cmd := &cobra.Command{
		Use:   "rollup",
		Short: "Totals for a département, région or EPCI: commune count, population, surface, density, median commune size, largest and smallest commune.",
		Long: strings.Trim(`
Aggregate the local commune mirror for one territory. Pass exactly one of
--dept, --region or --epci. For an EPCI the result also carries the population
API Géo reports for the EPCI itself, so you can spot boundary drift.
Run 'sync --resources communes,departements,regions,epcis' first.

Use this command for aggregate totals of a département, région or EPCI.
Do NOT use it to list or order individual communes; use 'rank' instead.`, "\n"),
		Example: strings.Trim(`
  geo-api-gouv-pp-cli rollup --dept 35 --agent
  geo-api-gouv-pp-cli rollup --region 84
  geo-api-gouv-pp-cli rollup --epci 200046977 --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "--dept=35"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rollup")
			}
			if err := normalizeScopeFlags(&dept, &region); err != nil {
				return err
			}
			epci = strings.TrimSpace(epci)
			set := 0
			scopeType, scopeCode, table := "", "", ""
			if dept != "" {
				set++
				scopeType, scopeCode, table = "departement", dept, "departements"
			}
			if region != "" {
				set++
				scopeType, scopeCode, table = "region", region, "regions"
			}
			if epci != "" {
				set++
				scopeType, scopeCode, table = "epci", epci, "epcis"
			}
			if set != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one of --dept, --region or --epci"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, err := openGeoStore(ctx, cmd, dbPath, "communes,departements,regions,epcis")
			if err != nil {
				return err
			}
			if db == nil {
				return printJSONOrEmpty(cmd, flags, rollupResult{ScopeType: scopeType, ScopeCode: scopeCode, Note: "no local mirror; run sync"})
			}
			defer db.Close()
			if !hintIfUnsynced(cmd, db, "communes") {
				hintIfStale(cmd, db, "communes", flags.maxAge)
			}
			warnIfMirrorIncomplete(ctx, cmd, db, "communes")
			communes, err := loadLocalCommunes(ctx, db, dept, region, epci)
			if err != nil {
				return err
			}
			res := computeRollup(communes)
			res.ScopeType, res.ScopeCode = scopeType, scopeCode
			// Parent rows are drained above; follow-up lookups are safe now.
			var raw sql.NullString
			qerr := db.DB().QueryRowContext(ctx, `SELECT data FROM resources WHERE resource_type = ? AND id = ?`, table, scopeCode).Scan(&raw)
			if qerr != nil && !errors.Is(qerr, sql.ErrNoRows) {
				return fmt.Errorf("looking up %s %s: %w", scopeType, scopeCode, qerr)
			}
			if qerr == nil && raw.Valid {
				var meta struct {
					Nom        string `json:"nom"`
					Population *int64 `json:"population"`
				}
				if json.Unmarshal([]byte(raw.String), &meta) == nil {
					res.ScopeName = meta.Nom
					if scopeType == "epci" {
						res.EpciReportedPopulation = meta.Population
					}
				}
			}
			if res.Communes == 0 {
				res.Note = fmt.Sprintf("no synced communes for %s %s; check the code or run sync", scopeType, scopeCode)
				if res.ScopeName == "" {
					if !wantsHumanTable(cmd.OutOrStdout(), flags) {
						_ = printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, "scope_type", "scope_code", "communes", "note")
					}
					return notFoundErr(fmt.Errorf("unknown %s code %q in the local mirror", scopeType, scopeCode))
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), res, flags,
					"scope_type", "scope_code", "scope_name", "communes", "population", "surface_km2", "density_per_km2", "median_commune_population", "largest", "smallest", "epci_reported_population", "note")
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s %s %s\n", scopeType, scopeCode, res.ScopeName)
			fmt.Fprintf(w, "  communes:        %d\n  population:      %d\n  surface:         %.2f km²\n  density:         %.1f /km²\n  median commune:  %.0f\n", res.Communes, res.Population, res.SurfaceKm2, res.DensityPerKm2, res.MedianCommunePopulation)
			if res.Largest != nil {
				fmt.Fprintf(w, "  largest:         %s %s (%d)\n  smallest:        %s %s (%d)\n", res.Largest.Code, res.Largest.Nom, res.Largest.Population, res.Smallest.Code, res.Smallest.Nom, res.Smallest.Population)
			}
			if res.EpciReportedPopulation != nil {
				fmt.Fprintf(w, "  EPCI reported:   %d\n", *res.EpciReportedPopulation)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dept, "dept", "", "Département code to aggregate (e.g. 35, 2A, 974)")
	cmd.Flags().StringVar(&region, "region", "", "Région code to aggregate (e.g. 84)")
	cmd.Flags().StringVar(&epci, "epci", "", "EPCI SIREN code to aggregate (e.g. 200046977)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database path (default: resolved data directory data.db)")
	return cmd
}
