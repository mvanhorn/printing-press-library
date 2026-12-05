// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/cocktail"
	"github.com/spf13/cobra"
)

type unlockView struct {
	Bar     []string          `json:"bar"`
	Scanned int               `json:"scanned_drinks"`
	Ranking []cocktail.Unlock `json:"ranking"`
	Note    string            `json:"note,omitempty"`
}

func newNovelUnlockCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	var top int
	cmd := &cobra.Command{
		Use:   "unlock",
		Short: "Rank the ingredients you don't have by how many new cocktails each one would unlock.",
		Long: strings.Trim(`
For every ingredient missing from your bar, count how many catalog drinks it
alone would make fully makeable (with ice, water, sugar, and salt assumed), and
list those drinks. Use it to decide which bottle to buy next.`, "\n"),
		Example:     "  thecocktaildb-pp-cli unlock --top 5 --agent",
		Annotations: map[string]string{"pp:data-source": "local", "mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "unlock")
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
			have := cocktail.NormSet(append(append([]string{}, bar...), cocktail.Staples...))
			ranking := cocktail.RankUnlocks(drinks, have)
			if top > 0 && len(ranking) > top {
				ranking = ranking[:top]
			}
			view := unlockView{Bar: bar, Scanned: len(drinks), Ranking: ranking}
			switch {
			case len(ranking) == 0:
				view.Note = emptyResultNote(len(drinks), "no single ingredient would complete another drink")
			case len(bar) == 0:
				view.Note = "your bar is empty, so this ranks single-ingredient drinks; add what you have with 'thecocktaildb-pp-cli bar add <ingredient>'"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if view.Note != "" {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
			}
			if len(ranking) == 0 {
				return nil
			}
			for _, u := range ranking {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: +%d (%s)\n", u.Ingredient, u.Unlocks, strings.Join(u.Drinks, ", "))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path (default: the CLI's local store)")
	cmd.Flags().IntVar(&top, "top", 10, "Number of ingredients to show (0 = all)")
	return cmd
}
