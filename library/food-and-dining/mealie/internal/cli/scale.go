// Copyright 2026 Aaron Ky-Riesenbach and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.

// pp:data-source live
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/kitchen"

	"github.com/spf13/cobra"
)

type scaledRecipe struct {
	Recipe       string               `json:"recipe"`
	Slug         string               `json:"slug"`
	FromServings float64              `json:"from_servings,omitempty"`
	ToServings   float64              `json:"to_servings,omitempty"`
	Factor       float64              `json:"factor"`
	Unscaled     int                  `json:"unscaled_lines"`
	Ingredients  []kitchen.ScaledLine `json:"ingredients"`
}

func newNovelScaleCmd(flags *rootFlags) *cobra.Command {
	var servings, factor float64
	cmd := &cobra.Command{
		Use:         "scale <recipe>",
		Short:       "Scale a recipe's quantities to any number of servings.",
		Example:     "  mealie-pp-cli scale lasagne --servings 6 --agent\n  mealie-pp-cli scale lasagne --factor 0.5",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "recipe=lasagne;--servings=6"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "scale")
			}
			if err := requireArg(cmd, args, "recipe"); err != nil {
				return err
			}
			if (servings > 0) == (factor > 0) {
				return usageErr(fmt.Errorf("give exactly one of --servings or --factor, greater than zero"))
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			recipe, err := m.resolveRecipe(strings.Join(args, " "))
			if err != nil {
				return err
			}
			base := kitchen.ServingsOf(recipe.RecipeSummary)
			ratio := factor
			if servings > 0 {
				if base == 0 {
					return usageErr(fmt.Errorf("%s has no servings recorded; use --factor instead", recipe.Name))
				}
				ratio = servings / base
			}
			result := scaledRecipe{Recipe: recipe.Name, Slug: recipe.Slug, FromServings: base, ToServings: base * ratio, Factor: ratio, Ingredients: kitchen.ScaleIngredients(recipe.Ingredients, ratio)}
			for _, line := range result.Ingredients {
				if !line.Scaled && line.Display != "" {
					result.Unscaled++
				}
			}
			return emit(cmd, flags, result, func() []string {
				lines := []string{fmt.Sprintf("%s x %s", result.Recipe, kitchen.FormatQuantity(result.Factor))}
				for _, line := range result.Ingredients {
					if line.Section != "" {
						lines = append(lines, line.Section)
					}
					mark := "  "
					if !line.Scaled {
						mark = "* "
					}
					if line.Display != "" {
						lines = append(lines, mark+line.Display)
					}
				}
				if result.Unscaled > 0 {
					lines = append(lines, "* not scaled: no quantity, or the ingredient name could not be kept safely")
				}
				return lines
			})
		},
	}
	cmd.Flags().Float64Var(&servings, "servings", 0, "Number of servings wanted")
	cmd.Flags().Float64Var(&factor, "factor", 0, "Multiply quantities by this instead of naming servings")
	return cmd
}
