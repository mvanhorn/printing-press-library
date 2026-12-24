// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"strconv"
)

// odsOffsetWindow is the Explore API v2.1 paging ceiling: offset+limit must
// not exceed 10000. A variable so tests can shrink it.
var odsOffsetWindow = 10000

// odsAdvanceOffsetWindow decides the next sync page. Below the offset window
// it returns nextCursor unchanged. When the next request would cross the
// window, the catalog resource (sorted by modified ascending) restarts at
// offset 0 with a "modified >= <last modified seen>" lower bound; re-fetched
// boundary rows upsert idempotently. Other resources, or a window whose rows
// all share one modified value, stop so the caller reports truncation.
func odsAdvanceOffsetWindow(resource, nextCursor string, limit int, items []json.RawMessage, keysetFrom string) (string, string, bool) {
	next, err := strconv.Atoi(nextCursor)
	if err != nil || next+limit <= odsOffsetWindow {
		return nextCursor, keysetFrom, false
	}
	if resource != "catalog" {
		return "", keysetFrom, true
	}
	last := ""
	for i := len(items) - 1; i >= 0 && last == ""; i-- {
		var row struct {
			Metas struct {
				Default struct {
					Modified string `json:"modified"`
				} `json:"default"`
			} `json:"metas"`
			Modified string `json:"modified"`
		}
		if json.Unmarshal(items[i], &row) == nil {
			last = row.Metas.Default.Modified
			if last == "" {
				last = row.Modified
			}
		}
	}
	if last == "" || last == keysetFrom {
		return "", keysetFrom, true
	}
	return "0", last, false
}

// odsNeedsNullPass reports whether the dated keyset walk has run but the
// "modified is null" pass has not. Every completion path in sync checks it,
// whatever the last page size was, so undated datasets are never skipped.
func odsNeedsNullPass(keysetFrom string, nullPassStarted bool) bool {
	return keysetFrom != "" && !nullPassStarted
}

// odsResumeCursor returns the cursor sync may persist for resume. Inside a
// keyset or undated walk the offset is relative to a filter that is not
// persisted, so it returns "" and a resumed run starts over.
func odsResumeCursor(cursor, keysetFrom string, nullPassStarted bool) string {
	if keysetFrom != "" || nullPassStarted {
		return ""
	}
	return cursor
}
