// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/cocktail"
	"github.com/spf13/cobra"
)

type shoppingItem struct {
	Ingredient string   `json:"ingredient"`
	Amount     float64  `json:"amount,omitempty"`
	Unit       string   `json:"unit,omitempty"`
	Quantity   string   `json:"quantity,omitempty"`
	Unparsed   []string `json:"unparsed,omitempty"`
	ForDrinks  []string `json:"for_drinks"`
}

type shoppingView struct {
	Drinks        []string       `json:"drinks"`
	Servings      float64        `json:"servings"`
	Items         []shoppingItem `json:"items"`
	AlreadyInBar  []string       `json:"already_in_bar"`
	FetchFailures []string       `json:"fetch_failures,omitempty"`
}

// buildShoppingList merges ingredients across drinks, scaling each measure by
// servings and summing amounts that share a unit. Measures that cannot be
// parsed, or whose unit differs from the first one seen, are kept as text.
func buildShoppingList(drinks []cocktail.Drink, servings float64, have map[string]bool) ([]shoppingItem, []string) {
	type acc struct {
		item  shoppingItem
		order int
	}
	byIng := map[string]*acc{}
	skipped := map[string]string{}
	for _, d := range drinks {
		for _, ing := range d.Ingredients {
			key := cocktail.Norm(ing.Name)
			if have[key] {
				skipped[key] = ing.Name
				continue
			}
			a, ok := byIng[key]
			if !ok {
				a = &acc{item: shoppingItem{Ingredient: ing.Name, ForDrinks: make([]string, 0)}, order: len(byIng)}
				byIng[key] = a
			}
			a.item.ForDrinks = append(a.item.ForDrinks, d.Name)
			q := cocktail.ParseMeasure(ing.Measure)
			switch {
			case !q.Parsed:
				if q.Text != "" {
					a.item.Unparsed = append(a.item.Unparsed, q.Text+" ("+d.Name+")")
				}
			case q.Max > 0:
				// Ranges are not summed; list the scaled range as-is.
				scaled, _ := cocktail.ScaleMeasure(ing.Measure, servings)
				a.item.Unparsed = append(a.item.Unparsed, scaled+" ("+d.Name+")")
			case a.item.Amount == 0 && a.item.Unit == "":
				a.item.Amount, a.item.Unit = q.Amount*servings, q.Unit
			case q.Unit == a.item.Unit:
				a.item.Amount += q.Amount * servings
			default:
				scaled, _ := cocktail.ScaleMeasure(ing.Measure, servings)
				a.item.Unparsed = append(a.item.Unparsed, scaled+" ("+d.Name+")")
			}
		}
	}
	items := make([]*acc, 0, len(byIng))
	for _, a := range byIng {
		if a.item.Amount > 0 {
			a.item.Quantity = strings.TrimSpace(cocktail.FormatAmount(a.item.Amount) + " " + a.item.Unit)
		}
		items = append(items, a)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].order < items[j].order })
	out := make([]shoppingItem, 0, len(items))
	for _, a := range items {
		out = append(out, a.item)
	}
	inBar := make([]string, 0, len(skipped))
	for _, n := range skipped {
		inBar = append(inBar, n)
	}
	sort.Strings(inBar)
	return out, inBar
}

func newNovelShoppingListCmd(flags *rootFlags) *cobra.Command {
	var servings float64
	var subtractBar bool
	var dbPath string
	cmd := &cobra.Command{
		Use:   "shopping-list <drink> [drink...]",
		Short: "Combine several cocktails into one scaled buy list, minus what's already in your bar.",
		Long: strings.Trim(`
Fetch each named drink (name or numeric ID), scale its measures by --servings,
sum quantities that share a unit, and list free-text measures separately.
With --subtract-bar, ingredients in your local bar are left off the list.`, "\n"),
		Example:     "  thecocktaildb-pp-cli shopping-list margarita mojito --servings 6 --subtract-bar",
		Annotations: map[string]string{"pp:data-source": "live", "mcp:read-only": "true", "pp:happy-args": "drink=margarita;--servings=4"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "shopping-list")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("name at least one drink, e.g. 'shopping-list margarita mojito'"))
			}
			if servings <= 0 || math.IsNaN(servings) || math.IsInf(servings, 0) {
				return usageErr(fmt.Errorf("--servings must be greater than 0"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Read the bar before the live fetches so slow lookups that use up
			// --timeout cannot fail this local read afterwards.
			have := map[string]bool{}
			if subtractBar {
				db, err := openBar(ctx, dbPath)
				if err != nil {
					return err
				}
				bar, err := barNames(ctx, db)
				_ = db.Close() // read-only handle; barNames error takes precedence
				if err != nil {
					return err
				}
				have = cocktail.NormSet(bar)
			}
			drinks := make([]cocktail.Drink, 0, len(args))
			names := make([]string, 0, len(args))
			failures := make([]string, 0)
			for _, a := range args {
				d, err := resolveDrinkLive(ctx, c, a)
				if err != nil {
					var ce *cliError
					if !errors.As(err, &ce) || ce.code != 3 {
						return err
					}
					failures = append(failures, fmt.Sprintf("%s: %v", a, err))
					continue
				}
				drinks = append(drinks, d)
				names = append(names, d.Name)
			}
			if len(drinks) == 0 {
				return notFoundErr(fmt.Errorf("none of the drinks could be found: %s", strings.Join(failures, "; ")))
			}
			if len(failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d drinks could not be fetched; list built from the remaining %d\n", len(failures), len(args), len(drinks))
			}
			items, inBar := buildShoppingList(drinks, servings, have)
			view := shoppingView{Drinks: names, Servings: servings, Items: items, AlreadyInBar: inBar, FetchFailures: failures}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "quantity", "unit", "unparsed")
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Shopping list for %s (x%s)\n", strings.Join(names, ", "), cocktail.FormatAmount(servings))
			for _, it := range items {
				line := "  - " + it.Ingredient
				if it.Quantity != "" {
					line += ": " + it.Quantity
				}
				if len(it.Unparsed) > 0 {
					line += " + " + strings.Join(it.Unparsed, ", ")
				}
				fmt.Fprintln(cmd.OutOrStdout(), line)
			}
			if len(inBar) > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "Already in your bar: %s\n", strings.Join(inBar, ", "))
			}
			return nil
		},
	}
	cmd.Flags().Float64Var(&servings, "servings", 1, "Number of servings of each drink")
	cmd.Flags().BoolVar(&subtractBar, "subtract-bar", false, "Leave off ingredients already in your local bar")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path for --subtract-bar (default: the CLI's local store)")
	return cmd
}
