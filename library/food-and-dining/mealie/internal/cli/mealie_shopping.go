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

type shoppingResult struct {
	List  string   `json:"list"`
	Items []string `json:"items"`
}

type shoppingItemRaw map[string]json.RawMessage

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		group := &cobra.Command{
			Use:         "shopping",
			Short:       "Add, check off and clear shopping list items by name",
			Annotations: map[string]string{"pp:parent-group": "true"},
		}
		group.AddCommand(newShoppingAddCmd(flags), newShoppingCheckCmd(flags), newShoppingClearCheckedCmd(flags))
		addNovelCommandIfAbsent(root, group)
	})
}

func newShoppingAddCmd(flags *rootFlags) *cobra.Command {
	var list string
	var quantity float64
	var noParse bool
	cmd := &cobra.Command{
		Use:         "add <item>",
		Short:       "Add an item to a shopping list from free text",
		Long:        "Adds one item. Text such as '2 cups milk' is parsed by Mealie so it links to a known food and unit; unknown items are added as free text.",
		Example:     "  mealie-pp-cli shopping add '2 cups milk' --list Groceries",
		Annotations: map[string]string{"pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "shopping add")
			}
			if err := requireArg(cmd, args, "item"); err != nil {
				return err
			}
			text := strings.Join(args, " ")
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			target, err := m.resolveList(list)
			if err != nil {
				return err
			}
			item := struct {
				ShoppingListID string  `json:"shoppingListId"`
				Quantity       float64 `json:"quantity"`
				FoodID         string  `json:"foodId,omitempty"`
				UnitID         string  `json:"unitId,omitempty"`
				Note           string  `json:"note"`
			}{ShoppingListID: target.ID, Note: text}
			if !noParse {
				parsed, err := m.parseIngredients("nlp", []string{text})
				if err != nil {
					return err
				}
				if len(parsed) == 1 && parsed[0].Ingredient.Food != nil && parsed[0].Ingredient.Food.ID != "" {
					ingredient := parsed[0].Ingredient
					item.FoodID, item.Quantity, item.Note = ingredient.Food.ID, ingredient.Quantity, ingredient.Note
					if ingredient.Unit != nil {
						item.UnitID = ingredient.Unit.ID
						if item.UnitID == "" {
							item.Note = strings.TrimSpace(ingredient.Unit.Name + " " + item.Note)
						}
					}
				}
			}
			if cmd.Flags().Changed("quantity") {
				item.Quantity = quantity
			}
			changed, err := mealiePost[struct {
				Created []kitchen.ShoppingItem `json:"createdItems"`
				Updated []kitchen.ShoppingItem `json:"updatedItems"`
			}](m, "/api/households/shopping/items", item)
			if err != nil {
				return err
			}
			result := shoppingResult{List: target.Name, Items: []string{}}
			for _, saved := range append(changed.Created, changed.Updated...) {
				result.Items = append(result.Items, saved.Display)
			}
			return emit(cmd, flags, result, func() []string {
				return []string{fmt.Sprintf("Added to %s: %s", result.List, strings.Join(result.Items, ", "))}
			})
		},
	}
	cmd.Flags().StringVar(&list, "list", "", "Shopping list name or ID (optional when only one list exists)")
	cmd.Flags().Float64Var(&quantity, "quantity", 0, "Quantity, overriding any quantity parsed from the text")
	cmd.Flags().BoolVar(&noParse, "no-parse", false, "Add the text as written without matching foods and units")
	return cmd
}

func (m *mealie) listItems(listID string) ([]shoppingItemRaw, []kitchen.ShoppingItem, error) {
	path := "/api/households/shopping/lists/" + url.PathEscape(listID)
	raw, err := mealieGet[struct {
		Items []json.RawMessage `json:"listItems"`
	}](m, path, nil)
	if err != nil {
		return nil, nil, err
	}
	fields := make([]shoppingItemRaw, 0, len(raw.Items))
	items := make([]kitchen.ShoppingItem, 0, len(raw.Items))
	for _, entry := range raw.Items {
		object, err := decodeInto[shoppingItemRaw](entry, path)
		if err != nil {
			return nil, nil, err
		}
		item, err := decodeInto[kitchen.ShoppingItem](entry, path)
		if err != nil {
			return nil, nil, err
		}
		fields = append(fields, object)
		items = append(items, item)
	}
	return fields, items, nil
}

func matchShoppingItems(names []string, items []kitchen.ShoppingItem) ([]int, error) {
	candidates := make([]kitchen.Candidate, len(items))
	for index, item := range items {
		candidates[index] = kitchen.ShoppingItemCandidate(item)
	}
	selected := make([]int, 0, len(names))
	for _, name := range names {
		found := kitchen.Find(name, candidates)
		if len(found) == 0 {
			return nil, notFoundErr(fmt.Errorf("no item on the list matches %q", name))
		}
		for _, index := range found[1:] {
			if !strings.EqualFold(candidates[index].Name, candidates[found[0]].Name) {
				return nil, usageErr(fmt.Errorf("%q matches different items, including %q and %q", name, candidates[found[0]].Name, candidates[index].Name))
			}
		}
		for _, index := range found {
			if !slices.Contains(selected, index) {
				selected = append(selected, index)
			}
		}
	}
	return selected, nil
}

func newShoppingCheckCmd(flags *rootFlags) *cobra.Command {
	var list string
	var undo bool
	cmd := &cobra.Command{
		Use:         "check <item>...",
		Short:       "Check off shopping list items by name",
		Example:     "  mealie-pp-cli shopping check milk eggs --list Groceries",
		Annotations: map[string]string{"pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "shopping check")
			}
			if err := requireArg(cmd, args, "item"); err != nil {
				return err
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			target, err := m.resolveList(list)
			if err != nil {
				return err
			}
			fields, items, err := m.listItems(target.ID)
			if err != nil {
				return err
			}
			selected, err := matchShoppingItems(args, items)
			if err != nil {
				return err
			}
			checked, verb := json.RawMessage("true"), "Checked off"
			if undo {
				checked, verb = json.RawMessage("false"), "Unchecked"
			}
			updates := make([]shoppingItemRaw, 0, len(selected))
			result := shoppingResult{List: target.Name, Items: []string{}}
			for _, index := range selected {
				fields[index]["checked"] = checked
				updates = append(updates, fields[index])
				result.Items = append(result.Items, items[index].Display)
			}
			if err := m.put("/api/households/shopping/items", updates); err != nil {
				return err
			}
			return emit(cmd, flags, result, func() []string {
				return []string{fmt.Sprintf("%s on %s: %s", verb, result.List, strings.Join(result.Items, ", "))}
			})
		},
	}
	cmd.Flags().StringVar(&list, "list", "", "Shopping list name or ID (optional when only one list exists)")
	cmd.Flags().BoolVar(&undo, "undo", false, "Uncheck the items instead")
	return cmd
}

func newShoppingClearCheckedCmd(flags *rootFlags) *cobra.Command {
	var list string
	cmd := &cobra.Command{
		Use:         "clear-checked",
		Short:       "Delete every checked item from a shopping list",
		Example:     "  mealie-pp-cli shopping clear-checked --list Groceries --dry-run",
		Annotations: map[string]string{"pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "shopping clear-checked")
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			target, err := m.resolveList(list)
			if err != nil {
				return err
			}
			_, items, err := m.listItems(target.ID)
			if err != nil {
				return err
			}
			result := shoppingResult{List: target.Name, Items: []string{}}
			checked := []kitchen.ShoppingItem{}
			for _, item := range items {
				if item.Checked {
					checked = append(checked, item)
				}
			}
			for batch := range slices.Chunk(checked, 100) {
				ids := url.Values{}
				for _, item := range batch {
					ids.Add("ids", item.ID)
				}
				if err := m.remove("/api/households/shopping/items?" + ids.Encode()); err != nil {
					return err
				}
				for _, item := range batch {
					result.Items = append(result.Items, item.Display)
				}
			}
			return emit(cmd, flags, result, func() []string {
				return []string{fmt.Sprintf("Removed %d checked items from %s", len(result.Items), result.List)}
			})
		},
	}
	cmd.Flags().StringVar(&list, "list", "", "Shopping list name or ID (optional when only one list exists)")
	return cmd
}
