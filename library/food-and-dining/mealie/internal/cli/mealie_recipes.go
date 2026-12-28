package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/kitchen"

	"github.com/spf13/cobra"
)

type untaggedRecipe struct {
	Name    string   `json:"name"`
	Slug    string   `json:"slug"`
	Missing []string `json:"missing"`
}

type organizeRequest struct {
	Tags       []string
	Categories []string
	Tools      []string
	Create     bool
}

type organizeResult struct {
	Recipe     string   `json:"recipe"`
	Tags       []string `json:"applied_tags"`
	Categories []string `json:"applied_categories"`
	Tools      []string `json:"applied_tools"`
}

type parsedLine struct {
	Original string  `json:"original"`
	Quantity float64 `json:"quantity,omitempty"`
	Unit     string  `json:"unit,omitempty"`
	Food     string  `json:"food,omitempty"`
	Status   string  `json:"status"`
}

type parseResult struct {
	Recipe  string       `json:"recipe"`
	Applied bool         `json:"applied"`
	Lines   []parsedLine `json:"lines"`
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		recipes, _, err := root.Find([]string{"recipes"})
		if err != nil {
			return
		}
		addNovelCommandIfAbsent(recipes, newRecipesUntaggedCmd(flags))
		addNovelCommandIfAbsent(recipes, newRecipesOrganizeCmd(flags))
		addNovelCommandIfAbsent(recipes, newRecipesNoteCmd(flags))
		addNovelCommandIfAbsent(recipes, newRecipesParseIngredientsCmd(flags))
	})
}

func newRecipesUntaggedCmd(flags *rootFlags) *cobra.Command {
	var missing string
	cmd := &cobra.Command{
		Use:         "untagged",
		Short:       "List recipes missing a tag, category or image",
		Example:     "  mealie-pp-cli recipes untagged --missing category",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "recipes untagged")
			}
			if !slices.Contains([]string{"any", "tag", "category", "image"}, missing) {
				return usageErr(fmt.Errorf("--missing must be any, tag, category or image"))
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			recipes, err := sourcedList[kitchen.RecipeSummary](m, "/api/recipes", "recipes")
			if err != nil {
				return err
			}
			results := make([]untaggedRecipe, 0, len(recipes))
			for _, recipe := range recipes {
				gaps := kitchen.Missing(recipe)
				if len(gaps) == 0 || (missing != "any" && !slices.Contains(gaps, missing)) {
					continue
				}
				results = append(results, untaggedRecipe{Name: recipe.Name, Slug: recipe.Slug, Missing: gaps})
			}
			return emit(cmd, flags, results, func() []string {
				if len(results) == 0 {
					return []string{"Every recipe has what you asked about."}
				}
				lines := make([]string, len(results))
				for index, result := range results {
					lines[index] = fmt.Sprintf("%s  (missing: %s)", result.Slug, strings.Join(result.Missing, ", "))
				}
				return lines
			})
		},
	}
	cmd.Flags().StringVar(&missing, "missing", "any", "What must be missing: any, tag, category or image")
	return cmd
}

func (m *mealie) organizers(kind string, names []string, create bool) ([]kitchen.Organizer, error) {
	if len(names) == 0 {
		return nil, nil
	}
	path := "/api/organizers/" + kind
	known, err := mealieList[kitchen.Organizer](m, path, nil)
	if err != nil {
		return nil, err
	}
	chosen := make([]kitchen.Organizer, 0, len(names))
	for _, name := range names {
		index := slices.IndexFunc(known, func(o kitchen.Organizer) bool {
			return strings.EqualFold(o.Name, name) || strings.EqualFold(o.Slug, name) || o.ID == name
		})
		if index >= 0 {
			chosen = append(chosen, known[index])
			continue
		}
		if !create {
			return nil, notFoundErr(fmt.Errorf("no %s named %q; add --create to create it", strings.TrimSuffix(kind, "s"), name))
		}
		created, err := mealiePost[kitchen.Organizer](m, path, struct {
			Name string `json:"name"`
		}{name})
		if err != nil {
			return nil, err
		}
		chosen = append(chosen, created)
	}
	return chosen, nil
}

func organizerNames(items []kitchen.Organizer) []string {
	names := make([]string, len(items))
	for index, item := range items {
		names[index] = item.Name
	}
	return names
}

func (m *mealie) organize(slug string, request organizeRequest) (organizeResult, error) {
	result := organizeResult{Recipe: slug, Tags: []string{}, Categories: []string{}, Tools: []string{}}
	tags, err := m.organizers("tags", request.Tags, request.Create)
	if err != nil {
		return result, err
	}
	categories, err := m.organizers("categories", request.Categories, request.Create)
	if err != nil {
		return result, err
	}
	tools, err := m.organizers("tools", request.Tools, request.Create)
	if err != nil {
		return result, err
	}
	if len(tags) > 0 {
		body := struct {
			Recipes []string            `json:"recipes"`
			Tags    []kitchen.Organizer `json:"tags"`
		}{[]string{slug}, tags}
		if _, _, err := m.client.Post(m.ctx, "/api/recipes/bulk-actions/tag", body); err != nil {
			return result, m.fail(err)
		}
		result.Tags = organizerNames(tags)
	}
	if len(categories) > 0 {
		body := struct {
			Recipes    []string            `json:"recipes"`
			Categories []kitchen.Organizer `json:"categories"`
		}{[]string{slug}, categories}
		if _, _, err := m.client.Post(m.ctx, "/api/recipes/bulk-actions/categorize", body); err != nil {
			return result, m.fail(err)
		}
		result.Categories = organizerNames(categories)
	}
	if len(tools) > 0 {
		recipe, err := m.recipeDetail(slug)
		if err != nil {
			return result, err
		}
		combined := slices.Clone(recipe.Tools)
		for _, tool := range tools {
			if !slices.ContainsFunc(combined, func(o kitchen.Organizer) bool { return o.ID == tool.ID }) {
				combined = append(combined, tool)
			}
		}
		if err := m.patch("/api/recipes/"+url.PathEscape(slug), struct {
			Tools []kitchen.Organizer `json:"tools"`
		}{combined}); err != nil {
			return result, err
		}
		result.Tools = organizerNames(tools)
	}
	return result, nil
}

func newRecipesOrganizeCmd(flags *rootFlags) *cobra.Command {
	var request organizeRequest
	cmd := &cobra.Command{
		Use:         "organize <recipe>",
		Short:       "Add tags, categories and tools to a recipe by name",
		Example:     "  mealie-pp-cli recipes organize lasagne --tag Weeknight --category Dinner --create",
		Annotations: map[string]string{"pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "recipes organize")
			}
			if err := requireArg(cmd, args, "recipe"); err != nil {
				return err
			}
			if len(request.Tags)+len(request.Categories)+len(request.Tools) == 0 {
				return usageErr(fmt.Errorf("give at least one --tag, --category or --tool"))
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			recipe, err := m.findRecipe(strings.Join(args, " "))
			if err != nil {
				return err
			}
			result, err := m.organize(recipe.Slug, request)
			if err != nil {
				return err
			}
			return emit(cmd, flags, result, func() []string {
				return []string{fmt.Sprintf("%s now has: tags %v, categories %v, tools %v", result.Recipe, result.Tags, result.Categories, result.Tools)}
			})
		},
	}
	cmd.Flags().StringSliceVar(&request.Tags, "tag", nil, "Tag to add (repeatable)")
	cmd.Flags().StringSliceVar(&request.Categories, "category", nil, "Category to add (repeatable)")
	cmd.Flags().StringSliceVar(&request.Tools, "tool", nil, "Kitchen tool to add (repeatable)")
	cmd.Flags().BoolVar(&request.Create, "create", false, "Create tags, categories or tools that do not exist yet")
	return cmd
}

func newRecipesNoteCmd(flags *rootFlags) *cobra.Command {
	var title, text string
	cmd := &cobra.Command{
		Use:         "note <recipe>",
		Short:       "Append a note to a recipe, keeping its existing notes",
		Example:     "  mealie-pp-cli recipes note lasagne --title Tip --text 'Rest ten minutes before slicing'",
		Annotations: map[string]string{"pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "recipes note")
			}
			if err := requireArg(cmd, args, "recipe"); err != nil {
				return err
			}
			if strings.TrimSpace(text) == "" {
				return usageErr(fmt.Errorf("--text is required"))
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
			notes := append(slices.Clone(recipe.Notes), kitchen.Note{Title: title, Text: text})
			if err := m.patch("/api/recipes/"+url.PathEscape(recipe.Slug), struct {
				Notes []kitchen.Note `json:"notes"`
			}{notes}); err != nil {
				return err
			}
			result := struct {
				Recipe string         `json:"recipe"`
				Notes  []kitchen.Note `json:"notes"`
			}{recipe.Slug, notes}
			return emit(cmd, flags, result, func() []string {
				return []string{fmt.Sprintf("Added a note to %s (%d notes now)", recipe.Name, len(notes))}
			})
		},
	}
	cmd.Flags().StringVar(&title, "title", "Note", "Note heading")
	cmd.Flags().StringVar(&text, "text", "", "Note text (required)")
	return cmd
}

type ingredientFields map[string]json.RawMessage

func (f ingredientFields) set(key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encoding ingredient %s: %w", key, err)
	}
	f[key] = raw
	return nil
}

func (m *mealie) parseRecipeIngredients(slug, parser string, apply, createMissing bool) (parseResult, error) {
	result := parseResult{Recipe: slug, Lines: []parsedLine{}}
	path := "/api/recipes/" + url.PathEscape(slug)
	document, err := mealieGet[struct {
		Ingredients []json.RawMessage `json:"recipeIngredient"`
	}](m, path, nil)
	if err != nil {
		return result, err
	}
	fields := make([]ingredientFields, len(document.Ingredients))
	items := make([]kitchen.Ingredient, len(document.Ingredients))
	targets := make([]int, 0, len(fields))
	texts := make([]string, 0, len(fields))
	for index, raw := range document.Ingredients {
		if fields[index], err = decodeInto[ingredientFields](raw, path); err != nil {
			return result, err
		}
		item, err := decodeInto[kitchen.Ingredient](raw, path)
		if err != nil {
			return result, err
		}
		unparsed := kitchen.UnparsedLines([]kitchen.Ingredient{item})
		if len(unparsed) == 0 {
			continue
		}
		items[index] = item
		targets = append(targets, index)
		texts = append(texts, parserText(item, unparsed[0]))
	}
	if len(texts) == 0 {
		return result, nil
	}
	parsed, err := m.parseIngredients(parser, texts)
	if err != nil {
		return result, err
	}
	changed := false
	foods := map[string]kitchen.Food{}
	units := map[string]kitchen.Unit{}
	for position, entry := range parsed {
		ingredient := keepRecorded(entry.Ingredient, items[targets[position]])
		line := parsedLine{Original: texts[position], Quantity: ingredient.Quantity, Status: "matched"}
		if ingredient.Unit != nil {
			line.Unit = ingredient.Unit.Name
		}
		if ingredient.Food == nil {
			line.Status = "no food recognised"
			result.Lines = append(result.Lines, line)
			continue
		}
		line.Food = ingredient.Food.Name
		food, unit := *ingredient.Food, ingredient.Unit
		missingFood := food.ID == ""
		missingUnit := unit != nil && unit.ID == ""
		if (missingFood || missingUnit) && !createMissing {
			line.Status = "food or unit not in Mealie; use --create-missing"
			result.Lines = append(result.Lines, line)
			continue
		}
		if apply {
			if missingFood {
				key := strings.ToLower(food.Name)
				created, seen := foods[key]
				if !seen {
					if created, err = mealiePost[kitchen.Food](m, "/api/foods", struct {
						Name string `json:"name"`
					}{food.Name}); err != nil {
						return result, err
					}
					foods[key] = created
				}
				food = created
			}
			if missingUnit {
				key := strings.ToLower(unit.Name)
				created, seen := units[key]
				if !seen {
					if created, err = mealiePost[kitchen.Unit](m, "/api/units", struct {
						Name string `json:"name"`
					}{unit.Name}); err != nil {
						return result, err
					}
					units[key] = created
				}
				unit = &created
			}
			target := fields[targets[position]]
			if items[targets[position]].OriginalText == "" {
				if err := target.set("originalText", texts[position]); err != nil {
					return result, err
				}
			}
			if err := target.set("quantity", ingredient.Quantity); err != nil {
				return result, err
			}
			if err := target.set("unit", unit); err != nil {
				return result, err
			}
			if err := target.set("food", food); err != nil {
				return result, err
			}
			if err := target.set("note", ingredient.Note); err != nil {
				return result, err
			}
			delete(target, "display")
			changed = true
		}
		result.Lines = append(result.Lines, line)
	}
	if apply && changed {
		if err := m.patch(path, struct {
			Ingredients []ingredientFields `json:"recipeIngredient"`
		}{fields}); err != nil {
			return result, err
		}
		result.Applied = true
	}
	return result, nil
}

func parserText(item kitchen.Ingredient, unlinked string) string {
	if (item.Quantity > 0 || item.Unit != nil) && strings.TrimSpace(item.Display) != "" {
		return strings.TrimSpace(item.Display)
	}
	return unlinked
}

func keepRecorded(parsed, recorded kitchen.Ingredient) kitchen.Ingredient {
	if recorded.Quantity > 0 {
		parsed.Quantity = recorded.Quantity
	}
	if recorded.Unit != nil {
		parsed.Unit = recorded.Unit
	}
	return parsed
}

func parseSummary(result parseResult) []string {
	if len(result.Lines) == 0 {
		return []string{result.Recipe + ": every ingredient is already linked to a food."}
	}
	lines := make([]string, 0, len(result.Lines)+1)
	for _, line := range result.Lines {
		parts := []string{}
		if line.Quantity > 0 {
			parts = append(parts, kitchen.FormatQuantity(line.Quantity))
		}
		parts = append(parts, line.Unit, line.Food)
		lines = append(lines, fmt.Sprintf("%q -> %s [%s]", line.Original, strings.Join(strings.Fields(strings.Join(parts, " ")), " "), line.Status))
	}
	if !result.Applied {
		lines = append(lines, "Preview only. Add --apply to save matched lines.")
	}
	return lines
}

func newRecipesParseIngredientsCmd(flags *rootFlags) *cobra.Command {
	var apply, createMissing bool
	var parser string
	cmd := &cobra.Command{
		Use:         "parse-ingredients <recipe>",
		Short:       "Parse a recipe's free-text ingredients into foods and units",
		Example:     "  mealie-pp-cli recipes parse-ingredients lasagne\n  mealie-pp-cli recipes parse-ingredients lasagne --apply",
		Annotations: map[string]string{"mcp:read-only-unless-flags": "apply,create-missing,parser", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "recipes parse-ingredients")
			}
			if err := requireArg(cmd, args, "recipe"); err != nil {
				return err
			}
			if !slices.Contains([]string{"nlp", "brute", "openai"}, parser) {
				return usageErr(fmt.Errorf("--parser must be nlp, brute or openai"))
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			recipe, err := m.findRecipe(strings.Join(args, " "))
			if err != nil {
				return err
			}
			result, err := m.parseRecipeIngredients(recipe.Slug, parser, apply, createMissing)
			if err != nil {
				return err
			}
			return emit(cmd, flags, result, func() []string { return parseSummary(result) })
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "Save the matched lines to the recipe")
	cmd.Flags().BoolVar(&createMissing, "create-missing", false, "With --apply, create foods and units that do not exist")
	cmd.Flags().StringVar(&parser, "parser", "nlp", "Mealie parser: nlp, brute or openai")
	return cmd
}
