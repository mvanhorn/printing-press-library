// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type rankRow struct {
	density         float64
	Rank            int     `json:"rank"`
	Code            string  `json:"code"`
	Nom             string  `json:"nom"`
	CodeDepartement string  `json:"codeDepartement"`
	CodeEpci        string  `json:"codeEpci,omitempty"`
	Population      int64   `json:"population"`
	SurfaceHa       float64 `json:"surface_ha"`
	DensityPerKm2   float64 `json:"density_per_km2"`
}

// rankCommunes orders communes by the chosen metric and returns the top N.
func rankCommunes(communes []geoCommune, by string, ascending bool, limit int) []rankRow {
	rows := make([]rankRow, 0, len(communes))
	for _, c := range communes {
		if by == "density" && c.Surface <= 0 {
			continue
		}
		rows = append(rows, rankRow{
			Code: c.Code, Nom: c.Nom, CodeDepartement: c.CodeDepartement, CodeEpci: c.CodeEpci,
			Population: c.Population, SurfaceHa: c.Surface, DensityPerKm2: densityPerKm2(c.Population, c.Surface),
			density: rawDensityPerKm2(c.Population, c.Surface),
		})
	}
	metric := func(r rankRow) float64 {
		switch by {
		case "density":
			return r.density
		case "surface":
			return r.SurfaceHa
		default:
			return float64(r.Population)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if metric(rows[i]) == metric(rows[j]) {
			return rows[i].Code < rows[j].Code
		}
		if ascending {
			return metric(rows[i]) < metric(rows[j])
		}
		return metric(rows[i]) > metric(rows[j])
	})
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return rows
}

func newNovelRankCmd(flags *rootFlags) *cobra.Command {
	var dept, region, epci, by, dbPath string
	var limit int
	var ascending bool
	cmd := &cobra.Command{
		Use:   "rank",
		Short: "List the communes of a département, région or EPCI ordered by population, density or surface.",
		Long: strings.Trim(`
Rank communes from the local mirror. API Géo has no sort parameter and no
density field; rank computes density (inhabitants per km²) from population and
surface and orders the territory's communes. With no scope it ranks all of France.
Run 'sync --resources communes' first.

Use this command to list individual communes ordered by population, density or surface within a territory.
Do NOT use it for totals and aggregates of a territory; use 'rollup' instead.`, "\n"),
		Example: strings.Trim(`
  geo-api-gouv-pp-cli rank --dept 69 --by density --limit 10 --agent
  geo-api-gouv-pp-cli rank --region 53 --by population
  geo-api-gouv-pp-cli rank --epci 243500139 --by surface --asc`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "--dept=35;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rank")
			}
			switch by {
			case "population", "density", "surface":
			default:
				return usageErr(fmt.Errorf("invalid --by %q: use population, density or surface", by))
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be zero (all) or positive"))
			}
			if err := normalizeScopeFlags(&dept, &region); err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, err := openGeoStore(ctx, cmd, dbPath, "communes")
			if err != nil {
				return err
			}
			if db == nil {
				return printJSONOrEmpty(cmd, flags, make([]rankRow, 0))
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
			rows := rankCommunes(communes, by, ascending, limit)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "rank", "code", "nom", "population", "surface_ha", "density_per_km2")
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No communes found for that scope in the local mirror.")
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "RANK\tCODE\tNOM\tDEPT\tPOPULATION\tSURFACE_HA\tDENSITY/KM2\n")
			for _, r := range rows {
				fmt.Fprintf(cmd.OutOrStdout(), "%d\t%s\t%s\t%s\t%d\t%.0f\t%.1f\n", r.Rank, r.Code, r.Nom, r.CodeDepartement, r.Population, r.SurfaceHa, r.DensityPerKm2)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dept, "dept", "", "Département code to scope the ranking (e.g. 69, 2A, 971)")
	cmd.Flags().StringVar(&region, "region", "", "Région code to scope the ranking (e.g. 53 for Bretagne)")
	cmd.Flags().StringVar(&epci, "epci", "", "EPCI SIREN code to scope the ranking (e.g. 243500139)")
	cmd.Flags().StringVar(&by, "by", "population", "Metric to rank by: population, density or surface")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum communes to return (0 for all)")
	cmd.Flags().BoolVar(&ascending, "asc", false, "Rank smallest first instead of largest first")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database path (default: resolved data directory data.db)")
	return cmd
}

// printJSONOrEmpty writes an empty machine result (or nothing for humans)
// when the local mirror does not exist yet.
func printJSONOrEmpty(cmd *cobra.Command, flags *rootFlags, empty any) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), empty, flags)
	}
	return nil
}
