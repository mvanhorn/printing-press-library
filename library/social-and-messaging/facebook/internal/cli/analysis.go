// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type card = map[string]any
type snapshot struct {
	Jobs, Groups, Posts, Comments        []card
	RequiredConnects, AvailableConnects  *int
	Rules, RulesReference, URL, Coverage string
}

func fieldText(row card, key string) string { v, _ := row[key].(string); return v }

func indexPage(raw []byte) ([]byte, error) {
	var page snapshot
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, err
	}
	if page.Jobs == nil && page.Groups == nil {
		return nil, fmt.Errorf("missing discovery results")
	}
	rows := []card{}
	for _, item := range append(page.Jobs, page.Groups...) {
		url := fieldText(item, "url")
		title := fieldText(item, "title")
		if title == "" {
			title = fieldText(item, "name")
		}
		if url == "" || title == "" {
			return nil, fmt.Errorf("incomplete watchlist entry")
		}
		rows = append(rows, card{"id": url, "title": title, "url": url})
	}
	return json.Marshal(rows)
}

func partition(items []card, classify func(card) string) card {
	buckets := map[string][]card{}
	for _, row := range items {
		key := classify(row)
		buckets[key] = append(buckets[key], row)
	}
	return card{"total": len(items), "buckets": buckets}
}

func signals(items []card, pattern string) card {
	re := regexp.MustCompile(pattern)
	return partition(items, func(row card) string {
		matches := re.FindAllString(strings.Join([]string{fieldText(row, "title"), fieldText(row, "summary"), fieldText(row, "text")}, " "), -1)
		if len(matches) == 0 {
			return "other"
		}
		row["signals"] = matches
		return "matched"
	})
}

func analyzePage(report string, raw []byte) (card, error) {
	var page snapshot
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, err
	}
	result, err := analyze(report, page)
	if err == nil && page.URL != "" {
		result["sourceURL"] = page.URL
	}
	return result, err
}
