// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
)

// humanProjectRows reshapes a `projects list` page ({projects,
// next_page_token}) or a `projects get` project into the rows the
// generated human table prints and counts: one row per project with ID,
// TITLE and CREATED (a column empty for every row is omitted). Machine
// output keeps the raw reply; this is used only for the table, csv and
// plain paths. Anything else passes through.
func humanProjectRows(data json.RawMessage) json.RawMessage {
	var page struct {
		Projects *[]flowrpc.Project `json:"projects"`
	}
	var projects []flowrpc.Project
	if json.Unmarshal(data, &page) == nil && page.Projects != nil {
		projects = *page.Projects
	} else {
		var p flowrpc.Project
		if json.Unmarshal(data, &p) != nil || p.ID == "" {
			return data
		}
		projects = []flowrpc.Project{p}
	}
	// A column empty on every row is left out: ngNC2 (projects get) has
	// no create time, so its table would otherwise show a blank CREATED.
	var hasTitle, hasCreated bool
	for _, p := range projects {
		hasTitle = hasTitle || p.Title != ""
		hasCreated = hasCreated || p.CreatedAt != ""
	}
	rows := make([]map[string]string, 0, len(projects))
	for _, p := range projects {
		row := map[string]string{"id": p.ID}
		if hasTitle {
			row["title"] = p.Title
		}
		if hasCreated {
			row["created"] = p.CreatedAt
		}
		rows = append(rows, row)
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return data
	}
	return b
}
