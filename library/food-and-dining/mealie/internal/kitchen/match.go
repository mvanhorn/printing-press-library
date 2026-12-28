package kitchen

import "strings"

type Candidate struct {
	ID         string
	Slug       string
	Name       string
	Alternates []string
}

func Find(query string, candidates []Candidate) []int {
	wanted := strings.ToLower(strings.TrimSpace(query))
	if wanted == "" {
		return nil
	}
	exact := func(value string) bool { return strings.ToLower(strings.TrimSpace(value)) == wanted }
	partial := func(value string) bool { return strings.Contains(strings.ToLower(value), wanted) }
	tiers := []func(Candidate) bool{
		func(c Candidate) bool { return exact(c.ID) || exact(c.Slug) },
		func(c Candidate) bool { return exact(c.Name) },
		func(c Candidate) bool { return anyMatch(c.Alternates, exact) },
		func(c Candidate) bool { return partial(c.Name) || anyMatch(c.Alternates, partial) },
	}
	for _, matches := range tiers {
		found := make([]int, 0, 1)
		for index, candidate := range candidates {
			if matches(candidate) {
				found = append(found, index)
			}
		}
		if len(found) > 0 {
			return found
		}
	}
	return nil
}

func anyMatch(values []string, matches func(string) bool) bool {
	for _, value := range values {
		if value != "" && matches(value) {
			return true
		}
	}
	return false
}

func FoodCandidate(food Food) Candidate {
	alternates := []string{food.PluralName}
	for _, alias := range food.Aliases {
		alternates = append(alternates, alias.Name)
	}
	return Candidate{ID: food.ID, Name: food.Name, Alternates: alternates}
}

func OrganizerCandidate(organizer Organizer) Candidate {
	return Candidate{ID: organizer.ID, Slug: organizer.Slug, Name: organizer.Name}
}

func RecipeCandidate(recipe RecipeSummary) Candidate {
	return Candidate{ID: recipe.ID, Slug: recipe.Slug, Name: recipe.Name}
}

func ShoppingItemCandidate(item ShoppingItem) Candidate {
	name := strings.TrimSpace(item.Note)
	if item.Food != nil {
		name = item.Food.Name
	}
	if name == "" {
		name = item.Display
	}
	alternates := []string{item.Display, item.Note}
	if item.Food != nil {
		alternates = append(alternates, item.Food.PluralName)
	}
	return Candidate{ID: item.ID, Name: name, Alternates: alternates}
}
