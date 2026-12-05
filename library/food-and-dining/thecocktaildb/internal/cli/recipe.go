// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/cocktail"
	"github.com/spf13/cobra"
)

type recipeLine struct {
	Ingredient string `json:"ingredient"`
	// Measure is always present; null means the source lists no amount.
	Measure *string `json:"measure"`
	Scaled  bool    `json:"scaled"`
}

type recipeView struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Glass        string       `json:"glass,omitempty"`
	Category     string       `json:"category,omitempty"`
	Alcoholic    string       `json:"alcoholic,omitempty"`
	Servings     float64      `json:"servings"`
	Ingredients  []recipeLine `json:"ingredients"`
	Instructions string       `json:"instructions"`
	Language     string       `json:"language"`
	Note         string       `json:"note,omitempty"`
}

func buildRecipe(d cocktail.Drink, servings float64, lang string) recipeView {
	text, used := d.InstructionsFor(lang)
	v := recipeView{ID: d.ID, Name: d.Name, Glass: d.Glass, Category: d.Category, Alcoholic: d.Alcoholic,
		Servings: servings, Ingredients: make([]recipeLine, 0, len(d.Ingredients)), Instructions: text, Language: used}
	unscaled := 0
	for _, ing := range d.Ingredients {
		m, ok := cocktail.ScaleMeasure(ing.Measure, servings)
		if !ok {
			unscaled++
		}
		line := recipeLine{Ingredient: ing.Name, Scaled: ok}
		if m != "" {
			line.Measure = &m
		}
		v.Ingredients = append(v.Ingredients, line)
	}
	if unscaled > 0 {
		v.Note = fmt.Sprintf("%d measure(s) are free text and were not scaled", unscaled)
	}
	if lang != "" && used != strings.ToLower(lang) {
		v.Note = strings.TrimPrefix(v.Note+"; ", "; ") + fmt.Sprintf("no %s instructions, showing English", lang)
	}
	return v
}

func printRecipeHuman(cmd *cobra.Command, d cocktail.Drink, servings float64, instructions string) {
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "%s (%s)\n", d.Name, d.ID)
	if d.Glass != "" {
		fmt.Fprintf(w, "Glass: %s\n", d.Glass)
	}
	for _, ing := range d.Ingredients {
		m, _ := cocktail.ScaleMeasure(ing.Measure, servings)
		if m == "" {
			fmt.Fprintf(w, "  - %s\n", ing.Name)
		} else {
			fmt.Fprintf(w, "  - %s %s\n", m, ing.Name)
		}
	}
	if instructions != "" {
		fmt.Fprintf(w, "\n%s\n", instructions)
	}
}

func newNovelRecipeCmd(flags *rootFlags) *cobra.Command {
	var servings float64
	var lang string
	cmd := &cobra.Command{
		Use:   "recipe <name-or-id>",
		Short: "Print a cocktail's ingredients, measures, glass, and steps, with parseable measures scaled to any number of servings and instructions in another language.",
		Long: strings.Trim(`
Use this command to read or scale a drink's recipe for making it.
Do NOT use this command for the raw API record or ID lookup fields; use 'drinks get' instead.

Pass a drink name (exact match preferred, else the first search hit) or a
numeric drink ID. --lang accepts en, es, de, fr, it, zh-hans, zh-hant and falls
back to English when TheCocktailDB has no translation.`, "\n"),
		Example:     "  thecocktaildb-pp-cli recipe margarita --servings 4\n  thecocktaildb-pp-cli recipe 11007 --lang de --json",
		Annotations: map[string]string{"pp:data-source": "live", "mcp:read-only": "true", "pp:happy-args": "drink=margarita;--servings=2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "recipe")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a drink name or ID is required, e.g. 'recipe margarita'"))
			}
			if servings <= 0 || math.IsNaN(servings) || math.IsInf(servings, 0) {
				return usageErr(fmt.Errorf("--servings must be greater than 0"))
			}
			if lang != "" {
				if _, ok := cocktail.Languages[strings.ToLower(lang)]; !ok {
					return usageErr(fmt.Errorf("--lang %q is not supported; use en, es, de, fr, it, zh-hans, or zh-hant", lang))
				}
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			d, err := resolveDrinkLive(ctx, c, strings.Join(args, " "))
			if err != nil {
				return err
			}
			view := buildRecipe(d, servings, lang)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "measure")
			}
			printRecipeHuman(cmd, d, servings, view.Instructions)
			if view.Note != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "\nNote: %s\n", view.Note)
			}
			return nil
		},
	}
	cmd.Flags().Float64Var(&servings, "servings", 1, "Number of servings to scale measures to")
	cmd.Flags().StringVar(&lang, "lang", "", "Instruction language: en, es, de, fr, it, zh-hans, zh-hant")
	return cmd
}
