// Copyright 2026 Aaron Ky-Riesenbach and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/kitchen"

	"github.com/spf13/cobra"
)

var dupeKinds = []string{"foods", "units", "tags", "categories", "tools", "recipes"}

type duplicateReport struct {
	Type  string `json:"type"`
	Merge string `json:"suggested_merge,omitempty"`
	kitchen.DuplicateGroup
}

func nameKeys(names ...string) []string {
	keys := make([]string, 0, len(names))
	for _, name := range names {
		if key := kitchen.NormalizeName(name); key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

func dupeRecords(m *mealie, kind string) ([]kitchen.Record, error) {
	records := []kitchen.Record{}
	switch kind {
	case "foods":
		foods, err := sourcedList[kitchen.Food](m, "/api/foods", "foods")
		if err != nil {
			return nil, err
		}
		for _, food := range foods {
			names := []string{food.Name, food.PluralName}
			for _, alias := range food.Aliases {
				names = append(names, alias.Name)
			}
			records = append(records, kitchen.Record{ID: food.ID, Name: food.Name, Keys: nameKeys(names...), Uses: food.RecipeCount})
		}
	case "units":
		units, err := sourcedList[kitchen.Unit](m, "/api/units", "units")
		if err != nil {
			return nil, err
		}
		for _, unit := range units {
			names := []string{unit.Name, unit.PluralName, unit.Abbreviation}
			for _, alias := range unit.Aliases {
				names = append(names, alias.Name)
			}
			records = append(records, kitchen.Record{ID: unit.ID, Name: unit.Name, Keys: nameKeys(names...)})
		}
	case "recipes":
		recipes, err := sourcedList[kitchen.RecipeSummary](m, "/api/recipes", "recipes")
		if err != nil {
			return nil, err
		}
		for _, recipe := range recipes {
			keys := append(nameKeys(recipe.Name), kitchen.NormalizeURL(recipe.OrgURL))
			records = append(records, kitchen.Record{ID: recipe.ID, Name: recipe.Name, Keys: keys})
		}
	default:
		resource := kind
		organizers, err := sourcedList[kitchen.Organizer](m, "/api/organizers/"+kind, resource)
		if err != nil {
			return nil, err
		}
		for _, organizer := range organizers {
			records = append(records, kitchen.Record{ID: organizer.ID, Name: organizer.Name, Keys: nameKeys(organizer.Name), Uses: organizer.RecipeCount})
		}
	}
	return records, nil
}

func mergeCommand(kind string, members []kitchen.DuplicateMember) string {
	if kind == "recipes" || len(members) < 2 {
		return ""
	}
	from, to := "--from-id", "--to-id"
	switch kind {
	case "foods":
		from, to = "--from-food", "--to-food"
	case "units":
		from, to = "--from-unit", "--to-unit"
	}
	return fmt.Sprintf("mealie-pp-cli %s merge %s %s %s %s", kind, from, members[1].ID, to, members[0].ID)
}

func newNovelDupesCmd(flags *rootFlags) *cobra.Command {
	var kinds []string
	cmd := &cobra.Command{
		Use:         "dupes",
		Short:       "Find foods, units, organizers and recipes that look like duplicates.",
		Long:        "Use to find likely duplicate records. It only suggests merges. Do NOT use it to find ingredients that lack a food or unit; use 'unparsed'.",
		Example:     "  mealie-pp-cli dupes --agent\n  mealie-pp-cli dupes --type foods,units",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "dupes")
			}
			for _, kind := range kinds {
				if !slices.Contains(dupeKinds, kind) {
					return usageErr(fmt.Errorf("--type must be one of: %s", strings.Join(dupeKinds, ", ")))
				}
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			reports := []duplicateReport{}
			for _, kind := range kinds {
				records, err := dupeRecords(m, kind)
				if err != nil {
					return err
				}
				for _, group := range kitchen.Duplicates(records) {
					reports = append(reports, duplicateReport{Type: kind, Merge: mergeCommand(kind, group.Members), DuplicateGroup: group})
				}
			}
			return emit(cmd, flags, reports, func() []string {
				if len(reports) == 0 {
					return []string{"No likely duplicates found."}
				}
				lines := []string{}
				for _, report := range reports {
					names := make([]string, len(report.Members))
					for index, member := range report.Members {
						names[index] = member.Name
					}
					lines = append(lines, report.Type+": "+strings.Join(names, " | "))
					if report.Merge != "" {
						lines = append(lines, "  "+report.Merge)
					}
				}
				return lines
			})
		},
	}
	cmd.Flags().StringSliceVar(&kinds, "type", dupeKinds, "What to check: "+strings.Join(dupeKinds, ", "))
	return cmd
}
