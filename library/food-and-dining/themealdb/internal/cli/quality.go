// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/themealdb/internal/store"
)

type qualityCheck struct {
	Check    string   `json:"check"`
	Count    int      `json:"count"`
	Examples []string `json:"examples"`
}

type qualityReport struct {
	ScannedMeals int            `json:"scanned_meals"`
	Checks       []qualityCheck `json:"checks"`
}

// loadKnownAreas returns the normalized area names from the synced areas list.
// Rows are drained before returning.
func loadKnownAreas(cmd *cobra.Command, dbPath string) (map[string]bool, error) {
	db, err := store.OpenReadOnlyContext(cmd.Context(), dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.DB().QueryContext(cmd.Context(), `SELECT data FROM resources WHERE resource_type = 'areas'`)
	if err != nil {
		return nil, err
	}
	var raws []string
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			_ = rows.Close()
			return nil, err
		}
		raws = append(raws, data)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	areas := map[string]bool{}
	for _, raw := range raws {
		var obj map[string]any
		if json.Unmarshal([]byte(raw), &obj) == nil {
			if a := mealString(obj, "strArea"); a != "" {
				areas[normIngredient(a)] = true
			}
			// Some meals store the country in strArea (e.g. "France"); that is
			// still a listed area, not a data-quality problem.
			if c := mealString(obj, "strCountry"); c != "" {
				areas[normIngredient(c)] = true
			}
		}
	}
	return areas, nil
}

func buildQualityReport(meals []mealRecord, knownAreas map[string]bool, limit int) qualityReport {
	checks := []*qualityCheck{
		{Check: "missing_area"},
		{Check: "area_not_in_area_or_country_list"},
		{Check: "ingredient_slot_gaps"},
		{Check: "ingredients_without_measure"},
		{Check: "no_ingredients"},
		{Check: "missing_instructions"},
		{Check: "missing_thumbnail"},
		{Check: "missing_youtube"},
		{Check: "missing_source"},
	}
	add := func(c *qualityCheck, m mealRecord) {
		c.Count++
		if len(c.Examples) < limit {
			c.Examples = append(c.Examples, fmt.Sprintf("%s %s", m.ID, m.Name))
		}
	}
	for _, m := range meals {
		if m.Area == "" {
			add(checks[0], m)
		} else if len(knownAreas) > 0 && !knownAreas[normIngredient(m.Area)] {
			add(checks[1], m)
		}
		if m.slotGaps > 0 {
			add(checks[2], m)
		}
		if m.blankMeasures > 0 {
			add(checks[3], m)
		}
		if len(m.Ingredients) == 0 {
			add(checks[4], m)
		}
		if strings.TrimSpace(m.Instructions) == "" {
			add(checks[5], m)
		}
		if m.Thumb == "" {
			add(checks[6], m)
		}
		if m.Youtube == "" {
			add(checks[7], m)
		}
		if m.Source == "" {
			add(checks[8], m)
		}
	}
	report := qualityReport{ScannedMeals: len(meals), Checks: []qualityCheck{}}
	for _, c := range checks {
		if c.Examples == nil {
			c.Examples = []string{}
		}
		report.Checks = append(report.Checks, *c)
	}
	return report
}

func newNovelQualityCmd(flags *rootFlags) *cobra.Command {
	var limit int
	var dbPath string
	cmd := &cobra.Command{
		Use:   "quality",
		Short: "Spot missing cuisines, empty measures, slot gaps and missing media before building on the data.",
		Long: strings.Trim(`
Runs data-quality checks over the local mirror (run 'themealdb-pp-cli sync'
first): meals with no area (country only), areas missing from the area list,
gaps between filled ingredient slots, ingredients with no measure, and
missing instructions, thumbnails, YouTube or source links.`, "\n"),
		Example: strings.Trim(`
  themealdb-pp-cli quality
  themealdb-pp-cli quality --limit 3 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "quality")
			}
			dbPath = resolveMealDBPath(dbPath)
			if stop, err := missingMirror(cmd, flags, dbPath, qualityReport{Checks: []qualityCheck{}}); stop {
				return err
			}
			meals, err := loadLocalMeals(cmd, flags, dbPath)
			if err != nil {
				return err
			}
			knownAreas, err := loadKnownAreas(cmd, dbPath)
			if err != nil {
				knownAreas = nil
			}
			report := buildQualityReport(meals, knownAreas, limit)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "Scanned %d meals\n\n", report.ScannedMeals)
			for _, c := range report.Checks {
				fmt.Fprintf(w, "%-28s %d\n", c.Check, c.Count)
				for _, ex := range c.Examples {
					fmt.Fprintf(w, "    %s\n", ex)
				}
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 5, "Example meals to show per check")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
