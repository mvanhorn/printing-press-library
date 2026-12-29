package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/client"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/kitchen"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/store"

	"github.com/spf13/cobra"
)

type mealie struct {
	ctx    context.Context
	cmd    *cobra.Command
	flags  *rootFlags
	client *client.Client
}

type mealiePage[T any] struct {
	Items []T `json:"items"`
}

type parsedIngredient struct {
	Ingredient kitchen.Ingredient `json:"ingredient"`
}

func newMealie(cmd *cobra.Command, flags *rootFlags) (*mealie, context.CancelFunc, error) {
	apiClient, err := flags.newClient()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithCancel(cmd.Context())
	return &mealie{ctx: ctx, cmd: cmd, flags: flags, client: apiClient}, cancel, nil
}

func (m *mealie) fail(err error) error {
	return classifyAPIError(m.cmd.ErrOrStderr(), err, m.flags)
}

func decodeInto[T any](raw json.RawMessage, path string) (T, error) {
	var out T
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, apiErr(fmt.Errorf("unexpected response from %s: %w", path, err))
	}
	return out, nil
}

func mealieGet[T any](m *mealie, path string, params url.Values) (T, error) {
	raw, err := m.client.GetWithHeadersNoCacheValues(m.ctx, path, params, nil)
	if err != nil {
		var zero T
		return zero, m.fail(err)
	}
	return decodeInto[T](raw, path)
}

func mealiePost[T any](m *mealie, path string, body any) (T, error) {
	raw, _, err := m.client.Post(m.ctx, path, body)
	if err != nil {
		var zero T
		return zero, m.fail(err)
	}
	return decodeInto[T](raw, path)
}

func (m *mealie) put(path string, body any) error {
	if _, _, err := m.client.Put(m.ctx, path, body); err != nil {
		return m.fail(err)
	}
	return nil
}

func (m *mealie) patch(path string, body any) error {
	if _, _, err := m.client.Patch(m.ctx, path, body); err != nil {
		return m.fail(err)
	}
	return nil
}

func (m *mealie) remove(path string) error {
	if _, _, err := m.client.Delete(m.ctx, path); err != nil {
		return m.fail(err)
	}
	return nil
}

func mealieList[T any](m *mealie, path string, params url.Values) ([]T, error) {
	query := url.Values{}
	maps.Copy(query, params)
	query.Set("page", "1")
	query.Set("perPage", "-1")
	page, err := mealieGet[mealiePage[T]](m, path, query)
	if err != nil {
		return nil, err
	}
	if page.Items == nil {
		return []T{}, nil
	}
	return page.Items, nil
}

func storedList[T any](m *mealie, resource string) ([]T, error) {
	db, err := store.OpenWithContext(m.ctx, defaultDBPath("mealie-pp-cli"))
	if err != nil {
		return nil, fmt.Errorf("opening local store: %w", err)
	}
	defer db.Close()
	if !hintIfUnsynced(m.cmd, db, resource) {
		hintIfStale(m.cmd, db, resource, m.flags.maxAge)
	}
	rows, err := db.List(resource, 0)
	if err != nil {
		return nil, fmt.Errorf("reading local %s: %w", resource, err)
	}
	items := make([]T, 0, len(rows))
	for _, row := range rows {
		item, err := decodeInto[T](row, "local "+resource)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func sourcedList[T any](m *mealie, path, resource string) ([]T, error) {
	if m.flags.dataSource == "local" {
		return storedList[T](m, resource)
	}
	items, err := mealieList[T](m, path, nil)
	var status *client.APIError
	if err == nil || m.flags.dataSource == "live" || errors.As(err, &status) {
		return items, err
	}
	fmt.Fprintf(m.cmd.ErrOrStderr(), "warning: live request failed (%v); using local data\n", err)
	return storedList[T](m, resource)
}

func pickOne[T any](query, kind string, items []T, candidate func(T) kitchen.Candidate) (T, error) {
	var zero T
	candidates := make([]kitchen.Candidate, len(items))
	for index, item := range items {
		candidates[index] = candidate(item)
	}
	found := kitchen.Find(query, candidates)
	switch len(found) {
	case 0:
		return zero, notFoundErr(fmt.Errorf("no %s matches %q", kind, query))
	case 1:
		return items[found[0]], nil
	}
	names := make([]string, 0, 8)
	for _, index := range found {
		if len(names) == 8 {
			names = append(names, "...")
			break
		}
		label := candidates[index].Name
		if candidates[index].Slug != "" {
			label += " (" + candidates[index].Slug + ")"
		}
		names = append(names, label)
	}
	return zero, usageErr(fmt.Errorf("%q matches several %ss: %s", query, kind, strings.Join(names, ", ")))
}

func (m *mealie) findRecipe(query string) (kitchen.RecipeSummary, error) {
	found, err := mealieList[kitchen.RecipeSummary](m, "/api/recipes", url.Values{"search": {query}})
	if err != nil {
		return kitchen.RecipeSummary{}, err
	}
	recipe, err := pickOne(query, "recipe", found, kitchen.RecipeCandidate)
	var typed *cliError
	if errors.As(err, &typed) && typed.code == 3 {
		all, listErr := mealieList[kitchen.RecipeSummary](m, "/api/recipes", nil)
		if listErr != nil {
			return kitchen.RecipeSummary{}, listErr
		}
		return pickOne(query, "recipe", all, kitchen.RecipeCandidate)
	}
	return recipe, err
}

func (m *mealie) recipeDetail(slug string) (kitchen.Recipe, error) {
	return mealieGet[kitchen.Recipe](m, "/api/recipes/"+url.PathEscape(slug), nil)
}

func (m *mealie) resolveRecipe(query string) (kitchen.Recipe, error) {
	summary, err := m.findRecipe(query)
	if err != nil {
		return kitchen.Recipe{}, err
	}
	return m.recipeDetail(summary.Slug)
}

func (m *mealie) resolveList(name string) (kitchen.ShoppingList, error) {
	lists, err := mealieList[kitchen.ShoppingList](m, "/api/households/shopping/lists", nil)
	if err != nil {
		return kitchen.ShoppingList{}, err
	}
	if name == "" {
		switch len(lists) {
		case 1:
			return lists[0], nil
		case 0:
			return kitchen.ShoppingList{}, notFoundErr(fmt.Errorf("there are no shopping lists; create one with 'mealie-pp-cli shopping-lists create'"))
		}
		names := make([]string, len(lists))
		for index, list := range lists {
			names[index] = list.Name
		}
		return kitchen.ShoppingList{}, usageErr(fmt.Errorf("--list is required; choose one of: %s", strings.Join(names, ", ")))
	}
	return pickOne(name, "shopping list", lists, func(list kitchen.ShoppingList) kitchen.Candidate {
		return kitchen.Candidate{ID: list.ID, Name: list.Name}
	})
}

func (m *mealie) parseIngredients(parser string, lines []string) ([]parsedIngredient, error) {
	body := struct {
		Parser      string   `json:"parser"`
		Ingredients []string `json:"ingredients"`
	}{parser, lines}
	parsed, err := mealiePost[[]parsedIngredient](m, "/api/parser/ingredients", body)
	if err != nil {
		return nil, err
	}
	if len(parsed) != len(lines) && !cliutil.IsVerifyEnv() {
		return nil, apiErr(fmt.Errorf("the parser returned %d results for %d lines", len(parsed), len(lines)))
	}
	return parsed, nil
}

func parseDay(value string) (time.Time, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	switch strings.ToLower(value) {
	case "", "today":
		return today, nil
	case "tomorrow":
		return today.AddDate(0, 0, 1), nil
	case "yesterday":
		return today.AddDate(0, 0, -1), nil
	}
	day, err := time.ParseInLocation(kitchen.DateLayout, value, time.Local)
	if err != nil {
		return time.Time{}, usageErr(fmt.Errorf("invalid date %q: use YYYY-MM-DD, today or tomorrow", value))
	}
	return day, nil
}

func requireArg(cmd *cobra.Command, args []string, name string) error {
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		return nil
	}
	_ = cmd.Usage()
	return usageErr(fmt.Errorf("<%s> is required", name))
}

func emit[T any](cmd *cobra.Command, flags *rootFlags, value T, human func() []string) error {
	out := cmd.OutOrStdout()
	if !wantsHumanTable(out, flags) {
		return printJSONFiltered(out, value, flags)
	}
	for _, line := range human() {
		fmt.Fprintln(out, terminalText(out, line))
	}
	return nil
}
