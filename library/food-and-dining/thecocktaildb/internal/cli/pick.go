// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/cocktail"
	"github.com/spf13/cobra"
)

type pickView struct {
	Candidates int             `json:"candidates"`
	Drink      *cocktail.Drink `json:"drink"`
	Note       string          `json:"note,omitempty"`
}

func newNovelPickCmd(flags *rootFlags) *cobra.Command {
	var dbPath, category, glass string
	var makeable, nonAlcoholic, iba bool
	cmd := &cobra.Command{
		Use:   "pick",
		Short: "Pick a random cocktail from the local catalog that matches your bar, a category, a glass, or non-alcoholic only.",
		Long: strings.Trim(`
Use this command for a random drink matching filters or your bar.
Do NOT use this command for an unconstrained live random drink; use 'drinks random' instead.`, "\n"),
		Example:     "  thecocktaildb-pp-cli pick --non-alcoholic --agent",
		Annotations: map[string]string{"pp:data-source": "local", "mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pick")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, drinks, err := loadCatalog(ctx, cmd, flags, dbPath)
			if err != nil {
				return err
			}
			defer db.Close()
			pool := filterDrinks(drinks, category, glass, nonAlcoholic, iba)
			if makeable {
				bar, err := barNames(ctx, db)
				if err != nil {
					return err
				}
				have := cocktail.NormSet(append(append([]string{}, bar...), cocktail.Staples...))
				ok := make([]cocktail.Drink, 0, len(pool))
				for _, m := range cocktail.Makeable(pool, have, 0) {
					ok = append(ok, m.Drink)
				}
				pool = ok
			}
			view := pickView{Candidates: len(pool)}
			if len(pool) == 0 {
				view.Note = emptyResultNote(len(drinks), "no catalog drink matches these constraints; loosen the filters or add to your bar")
			} else {
				d := pool[rand.IntN(len(pool))] // #nosec G404 -- picking a drink suggestion, not security-sensitive
				view.Drink = &d
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if view.Drink == nil {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			printRecipeHuman(cmd, *view.Drink, 1, view.Drink.Instructions)
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path (default: the CLI's local store)")
	cmd.Flags().BoolVar(&makeable, "makeable", false, "Only drinks your bar can make now")
	cmd.Flags().BoolVar(&nonAlcoholic, "non-alcoholic", false, "Only non-alcoholic drinks")
	cmd.Flags().StringVar(&category, "category", "", "Only drinks in this category (e.g. Shot, Cocktail)")
	cmd.Flags().StringVar(&glass, "glass", "", "Only drinks served in this glass (e.g. Highball_glass)")
	cmd.Flags().BoolVar(&iba, "iba", false, "Only IBA official cocktails")
	return cmd
}
