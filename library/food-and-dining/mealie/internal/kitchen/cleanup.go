package kitchen

import (
	"net/url"
	"sort"
	"strings"
	"unicode"
)

type Record struct {
	ID   string
	Name string
	Keys []string
	Uses int
}

type DuplicateMember struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Uses int    `json:"uses"`
}

type DuplicateGroup struct {
	Key     string            `json:"matched_on"`
	Members []DuplicateMember `json:"members"`
}

func singular(word string) string {
	switch {
	case len(word) > 4 && strings.HasSuffix(word, "ies"):
		return strings.TrimSuffix(word, "ies") + "y"
	case len(word) > 4 && (strings.HasSuffix(word, "oes") || strings.HasSuffix(word, "ches") || strings.HasSuffix(word, "shes")):
		return strings.TrimSuffix(word, "es")
	case len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") && !strings.HasSuffix(word, "us"):
		return strings.TrimSuffix(word, "s")
	}
	return word
}

func NormalizeName(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	})
	for index, word := range words {
		words[index] = singular(word)
	}
	return strings.Join(words, " ")
}

func NormalizeURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return ""
	}
	query := parsed.Query()
	for key := range query {
		if strings.HasPrefix(key, "utm_") || key == "fbclid" || key == "gclid" {
			query.Del(key)
		}
	}
	normalized := strings.TrimPrefix(strings.ToLower(parsed.Host), "www.") + strings.TrimRight(parsed.EscapedPath(), "/")
	if encoded := query.Encode(); encoded != "" {
		normalized += "?" + encoded
	}
	return normalized
}

func Duplicates(records []Record) []DuplicateGroup {
	parent := make([]int, len(records))
	for index := range parent {
		parent[index] = index
	}
	var root func(int) int
	root = func(index int) int {
		if parent[index] != index {
			parent[index] = root(parent[index])
		}
		return parent[index]
	}
	firstByKey := map[string]int{}
	sharedKey := map[int]string{}
	for index, record := range records {
		for _, key := range record.Keys {
			if key == "" {
				continue
			}
			first, seen := firstByKey[key]
			if !seen {
				firstByKey[key] = index
				continue
			}
			if first == index {
				continue
			}
			left, right := root(first), root(index)
			if left != right {
				parent[right] = left
			}
			if _, named := sharedKey[left]; !named {
				sharedKey[left] = key
			}
		}
	}
	members := map[int][]DuplicateMember{}
	keys := map[int]string{}
	for index, record := range records {
		group := root(index)
		members[group] = append(members[group], DuplicateMember{ID: record.ID, Name: record.Name, Uses: record.Uses})
		if key, ok := sharedKey[index]; ok {
			keys[group] = key
		}
	}
	groups := make([]DuplicateGroup, 0)
	for index, found := range members {
		if len(found) < 2 {
			continue
		}
		sort.SliceStable(found, func(i, j int) bool { return found[i].Uses > found[j].Uses })
		groups = append(groups, DuplicateGroup{Key: keys[index], Members: found})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Key < groups[j].Key })
	return groups
}

func UnparsedLines(items []Ingredient) []string {
	lines := make([]string, 0)
	for _, item := range items {
		if item.Food != nil || item.ReferencedRecipe != nil {
			continue
		}
		text := strings.TrimSpace(item.Note)
		if text == "" {
			text = strings.TrimSpace(item.OriginalText)
		}
		if text != "" {
			lines = append(lines, text)
		}
	}
	return lines
}

func Rediscover(recipes []RecipeSummary, recent map[string]bool, minRating float64, limit int) []RecipeSummary {
	kept := make([]RecipeSummary, 0, len(recipes))
	for _, recipe := range recipes {
		if recent[recipe.ID] || recipe.Rating < minRating {
			continue
		}
		kept = append(kept, recipe)
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if kept[i].Rating != kept[j].Rating {
			return kept[i].Rating > kept[j].Rating
		}
		if kept[i].DateAdded != kept[j].DateAdded {
			return kept[i].DateAdded < kept[j].DateAdded
		}
		return kept[i].Name < kept[j].Name
	})
	if limit > 0 && len(kept) > limit {
		kept = kept[:limit]
	}
	return kept
}

func Missing(recipe RecipeSummary) []string {
	missing := make([]string, 0, 3)
	if len(recipe.Tags) == 0 {
		missing = append(missing, "tag")
	}
	if len(recipe.Categories) == 0 {
		missing = append(missing, "category")
	}
	if recipe.Image == "" {
		missing = append(missing, "image")
	}
	return missing
}
