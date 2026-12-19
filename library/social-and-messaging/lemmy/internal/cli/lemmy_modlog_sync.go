// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// flattenModlogPage turns one /modlog page, which holds a separate list per
// action type (removed_posts, banned, ...), into one row per action. Each row
// keeps the original entry and adds "action" (the list name), "action_type"
// (the mod_/admin_ object key), "when_" and a stable "id" of
// "<list>:<action id>", so sync can store every action type and page through
// them with page-number paging until every list is exhausted.
func flattenModlogPage(data json.RawMessage) ([]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var envelope map[string]json.RawMessage
	if err := dec.Decode(&envelope); err != nil {
		return nil, fmt.Errorf("decoding modlog page: %w", err)
	}
	lists := make([]string, 0, len(envelope))
	for k := range envelope {
		lists = append(lists, k)
	}
	sort.Strings(lists)
	rows := []json.RawMessage{}
	for _, list := range lists {
		var entries []map[string]any
		d := json.NewDecoder(bytes.NewReader(envelope[list]))
		d.UseNumber()
		if err := d.Decode(&entries); err != nil {
			continue // not a list of actions (e.g. a scalar field)
		}
		for _, entry := range entries {
			actionType, action := "", map[string]any(nil)
			for k, v := range entry {
				obj, ok := v.(map[string]any)
				if ok && (strings.HasPrefix(k, "mod_") || strings.HasPrefix(k, "admin_")) {
					actionType, action = k, obj
					break
				}
			}
			if action == nil {
				continue
			}
			row := make(map[string]any, len(entry)+4)
			for k, v := range entry {
				row[k] = v
			}
			row["action"] = list
			row["action_type"] = actionType
			row["id"] = fmt.Sprintf("%s:%v", list, action["id"])
			if when, ok := action["when_"]; ok {
				row["when_"] = when
			}
			b, err := json.Marshal(row)
			if err != nil {
				return nil, fmt.Errorf("encoding modlog row: %w", err)
			}
			rows = append(rows, b)
		}
	}
	return rows, nil
}
