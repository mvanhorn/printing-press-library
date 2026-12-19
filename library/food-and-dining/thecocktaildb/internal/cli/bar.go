// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/store"
	"github.com/spf13/cobra"
)

type barChangeView struct {
	Action  string          `json:"action"`
	Changed int             `json:"changed"`
	Bar     []store.BarItem `json:"bar"`
}

func newNovelBarCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{
		Use:   "bar",
		Short: "Keep a local list of the bottles and mixers you have on hand.",
		Long: strings.Trim(`
Keep a local list of the bottles and mixers you have on hand. The list lives
only in this CLI's local store and feeds makeable, unlock, pick --makeable, and
shopping-list --subtract-bar. Nothing is sent to TheCocktailDB. Run bare
'bar' to show what is in it (same as 'bar list').`, "\n"),
		Example:     "  thecocktaildb-pp-cli bar add gin 'dry vermouth' lime\n  thecocktaildb-pp-cli bar list",
		Annotations: map[string]string{"pp:data-source": "local", "mcp:read-only": "true"},
	}
	cmd.PersistentFlags().StringVar(&dbPath, "db", "", "Database path (default: the CLI's local store)")

	change := func(action string) func(cmd *cobra.Command, args []string) error {
		return func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 && !dryRunOK(flags) {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "bar "+action)
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("name at least one ingredient, e.g. 'bar %s gin'", action))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, err := openBar(ctx, dbPath)
			if err != nil {
				return err
			}
			defer db.Close()
			var changed int
			if action == "add" {
				changed, err = db.AddBarItems(ctx, args)
			} else {
				changed, err = db.RemoveBarItems(ctx, args)
			}
			if err != nil {
				return err
			}
			items, err := db.ListBarItems(ctx)
			if err != nil {
				return err
			}
			view := barChangeView{Action: action, Changed: changed, Bar: items}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			verb := "Added"
			if action == "remove" {
				verb = "Removed"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %d. Bar now has %d ingredients.\n", verb, changed, len(items))
			return nil
		}
	}
	add := &cobra.Command{
		Use:         "add <ingredient> [ingredient...]",
		Short:       "Add ingredients to your bar (names match TheCocktailDB ingredient names, case-insensitive)",
		Example:     "  thecocktaildb-pp-cli bar add gin 'dry vermouth' lime",
		Annotations: map[string]string{"pp:data-source": "local", "mcp:local-write": "true", "pp:happy-args": "ingredient=gin"},
		RunE:        change("add"),
	}
	remove := &cobra.Command{
		Use:         "remove <ingredient> [ingredient...]",
		Short:       "Remove ingredients from your bar",
		Example:     "  thecocktaildb-pp-cli bar remove lime",
		Annotations: map[string]string{"pp:data-source": "local", "mcp:local-write": "true", "pp:happy-args": "ingredient=gin"},
		RunE:        change("remove"),
	}
	list := &cobra.Command{
		Use:         "list",
		Short:       "List the ingredients in your bar",
		Example:     "  thecocktaildb-pp-cli bar list --json",
		Annotations: map[string]string{"pp:data-source": "local", "mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "bar list")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			db, err := openBar(ctx, dbPath)
			if err != nil {
				return err
			}
			defer db.Close()
			items, err := db.ListBarItems(ctx)
			if err != nil {
				return err
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), items, flags)
			}
			if len(items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "Your bar is empty. Add ingredients with: thecocktaildb-pp-cli bar add gin lime")
				return nil
			}
			for _, it := range items {
				fmt.Fprintln(cmd.OutOrStdout(), it.Name)
			}
			return nil
		},
	}
	cmd.AddCommand(add, remove, list)
	cmd.RunE = func(c *cobra.Command, args []string) error {
		if len(args) > 0 {
			return usageErr(fmt.Errorf("unknown bar subcommand %q; use add, remove, or list", args[0]))
		}
		return list.RunE(c, args)
	}
	return cmd
}
