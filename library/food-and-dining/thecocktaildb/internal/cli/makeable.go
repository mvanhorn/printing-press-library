// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/cocktail"
	"github.com/spf13/cobra"
)

type makeableView struct {
	Bar     []string         `json:"bar"`
	Assumed []string         `json:"assumed"`
	Scanned int              `json:"scanned_drinks"`
	Matches []cocktail.Match `json:"matches"`
	Note    string           `json:"note,omitempty"`
}

// filterDrinks applies the shared category / glass / alcoholic / IBA filters.
func filterDrinks(drinks []cocktail.Drink, category, glass string, nonAlcoholic, iba bool) []cocktail.Drink {
	out := make([]cocktail.Drink, 0, len(drinks))
	for _, d := range drinks {
		if category != "" && cocktail.Norm(d.Category) != cocktail.Norm(category) {
			continue
		}
		if glass != "" && cocktail.Norm(d.Glass) != cocktail.Norm(glass) {
			continue
		}
		if nonAlcoholic && !d.IsNonAlcoholic() {
			continue
		}
		if iba && d.IBA == "" {
			continue
		}
		out = append(out, d)
	}
	return out
}

func newNovelMakeableCmd(flags *rootFlags) *cobra.Command {
	var dbPath, category, glass string
	var assume []string
	var missing, limit int
	var nonAlcoholic, iba bool
	cmd := &cobra.Command{
		Use:   "makeable",
		Short: "List every cocktail in the local catalog you can make with your bar, or that is only N ingredients short.",
		Long: strings.Trim(`
List cocktails from the local catalog that your bar can make. With --missing N,
also list drinks that are at most N ingredients short and name what is missing.
Ice, water, sugar, and salt are assumed on hand; replace that list with --assume.
The free API cannot answer this: its ingredient filter returns one drink and the
multi-ingredient filter is Premium-only. The catalog holds the ~440 drinks the
free key exposes (25 per first letter), not the full database.`, "\n"),
		Example:     "  thecocktaildb-pp-cli makeable --missing 1 --agent",
		Annotations: map[string]string{"pp:data-source": "local", "mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "makeable")
			}
			if missing < 0 {
				return usageErr(fmt.Errorf("--missing must be 0 or more"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, drinks, err := loadCatalog(ctx, cmd, flags, dbPath)
			if err != nil {
				return err
			}
			defer db.Close()
			bar, err := barNames(ctx, db)
			if err != nil {
				return err
			}
			assumed := cocktail.Staples
			if cmd.Flags().Changed("assume") {
				assumed = assume
			}
			have := cocktail.NormSet(append(append([]string{}, bar...), assumed...))
			pool := filterDrinks(drinks, category, glass, nonAlcoholic, iba)
			matches := cocktail.Makeable(pool, have, missing)
			if limit > 0 && len(matches) > limit {
				matches = matches[:limit]
			}
			view := makeableView{Bar: bar, Assumed: assumed, Scanned: len(pool), Matches: matches}
			if len(bar) == 0 {
				view.Note = "your bar is empty; add ingredients with 'thecocktaildb-pp-cli bar add <ingredient>'"
			} else if len(matches) == 0 {
				view.Note = emptyResultNote(len(drinks), fmt.Sprintf("no drink in %d scanned is within %d missing ingredient(s); raise --missing or run 'unlock' to see what to buy", len(pool), missing))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if view.Note != "" {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
			}
			for _, m := range matches {
				if len(m.Missing) == 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "%s (%s)\n", m.Drink.Name, m.Drink.ID)
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "%s (%s) - missing: %s\n", m.Drink.Name, m.Drink.ID, strings.Join(m.Missing, ", "))
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path (default: the CLI's local store)")
	cmd.Flags().IntVar(&missing, "missing", 0, "Also include drinks at most this many ingredients short")
	cmd.Flags().StringSliceVar(&assume, "assume", nil, "Ingredients always treated as on hand (default: ice,water,sugar,salt)")
	cmd.Flags().StringVar(&category, "category", "", "Only drinks in this category (e.g. Cocktail, Ordinary_Drink)")
	cmd.Flags().StringVar(&glass, "glass", "", "Only drinks served in this glass (e.g. Cocktail_glass)")
	cmd.Flags().BoolVar(&nonAlcoholic, "non-alcoholic", false, "Only non-alcoholic drinks")
	cmd.Flags().BoolVar(&iba, "iba", false, "Only IBA official cocktails")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum drinks to return (0 = all)")
	return cmd
}
