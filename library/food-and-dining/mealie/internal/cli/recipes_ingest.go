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

type ingestResult struct {
	Status    string          `json:"status"`
	Name      string          `json:"name,omitempty"`
	Slug      string          `json:"slug"`
	Parsed    []parsedLine    `json:"ingredients_parsed"`
	Organized *organizeResult `json:"organized,omitempty"`
	Warnings  []string        `json:"warnings"`
}

func newNovelRecipesIngestCmd(flags *rootFlags) *cobra.Command {
	var tags, categories []string
	var noParse, createMissing bool
	cmd := &cobra.Command{
		Use:         "ingest <url>",
		Short:       "Import a recipe from a URL once, with ingredients parsed and tags applied.",
		Long:        "Skips the import when a recipe with the same source URL already exists. Tags and categories that do not exist are created.",
		Example:     "  mealie-pp-cli recipes ingest https://example.com/lasagne --tag Dinner --agent",
		Annotations: map[string]string{"pp:data-source": "live", "pp:happy-args": "url=https://www.allrecipes.com/recipe/10813/best-chocolate-chip-cookies/;--tag=pp-test-tag", "pp:live-happy-path": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "recipes ingest")
			}
			if err := requireArg(cmd, args, "url"); err != nil {
				return err
			}
			source := strings.TrimSpace(args[0])
			wanted := kitchen.NormalizeURL(source)
			if wanted == "" {
				return usageErr(fmt.Errorf("%q is not a full URL", source))
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			recipes, err := mealieList[kitchen.RecipeSummary](m, "/api/recipes", nil)
			if err != nil {
				return err
			}
			result := ingestResult{Status: "imported", Parsed: []parsedLine{}, Warnings: []string{}}
			for _, recipe := range recipes {
				if kitchen.NormalizeURL(recipe.OrgURL) == wanted {
					result.Status, result.Name, result.Slug = "already in the library", recipe.Name, recipe.Slug
					break
				}
			}
			if result.Slug == "" {
				if result.Slug, err = mealiePost[string](m, "/api/recipes/create/url", struct {
					URL string `json:"url"`
				}{source}); err != nil {
					return err
				}
				if saved, err := m.recipeDetail(result.Slug); err != nil {
					result.Warnings = append(result.Warnings, "imported, but reading it back failed: "+err.Error())
				} else {
					result.Name = saved.Name
				}
				if !noParse {
					parsed, err := m.parseRecipeIngredients(result.Slug, "nlp", true, createMissing)
					if err != nil {
						result.Warnings = append(result.Warnings, "ingredient parsing failed: "+err.Error())
					}
					result.Parsed = parsed.Lines
				}
			}
			if len(tags)+len(categories) > 0 {
				organized, err := m.organize(result.Slug, organizeRequest{Tags: tags, Categories: categories, Create: true})
				if err != nil {
					result.Warnings = append(result.Warnings, "tagging failed: "+err.Error())
				}
				result.Organized = &organized
			}
			return emit(cmd, flags, result, func() []string {
				lines := []string{fmt.Sprintf("%s: %s", result.Slug, result.Status)}
				for _, line := range result.Parsed {
					if line.Status != "matched" {
						lines = append(lines, fmt.Sprintf("  left as text: %q (%s)", line.Original, line.Status))
					}
				}
				return append(lines, result.Warnings...)
			})
		},
	}
	cmd.Flags().StringSliceVar(&tags, "tag", nil, "Tag to apply (repeatable)")
	cmd.Flags().StringSliceVar(&categories, "category", nil, "Category to apply (repeatable)")
	cmd.Flags().BoolVar(&noParse, "no-parse", false, "Keep ingredients as imported text")
	cmd.Flags().BoolVar(&createMissing, "create-missing", false, "Create foods and units the parser finds that do not exist")
	return cmd
}
