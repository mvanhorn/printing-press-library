package snapshots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type FetchFunc func(context.Context, map[string]any) (json.RawMessage, error)

// Capture walks only pagination controls actually declared in the request
// schema and operation-specific page bases. Bounded or unverifiable traversal
// and noninitial starting positions stay partial even when a page is small.
func Capture(ctx context.Context, operation string, input map[string]any, schema map[string]any, maxPages int, fetch FetchFunc) (Snapshot, error) {
	snap := Snapshot{Operation: operation, Rows: make([]map[string]any, 0), Meta: map[string]any{}, FetchedAt: time.Now().UTC()}
	if maxPages < 1 || maxPages > 100 {
		return snap, errors.New("max-pages must be between 1 and 100")
	}
	if fetch == nil {
		return snap, errors.New("snapshot fetch function is required")
	}
	scope, projection, err := SelectionScope(input)
	if err != nil {
		return snap, err
	}
	snap.Scope = scope
	snap.Projection = projection
	request := map[string]any{}
	for k, v := range input {
		request[k] = v
	}
	properties, _ := schema["properties"].(map[string]any)
	if len(snap.Projection) == 0 {
		if fieldSchema, ok := properties["fields"].(map[string]any); ok {
			if defaults, ok := fieldSchema["default"].([]any); ok {
				for _, value := range defaults {
					if name, ok := value.(string); ok {
						snap.Projection = append(snap.Projection, name)
					}
				}
				sort.Strings(snap.Projection)
			}
		}
	}
	offsetKey := ""
	for _, k := range []string{"skip", "offset"} {
		if _, ok := properties[k]; ok {
			offsetKey = k
			break
		}
	}
	// Only page bases documented by this API are safe to traverse. External
	// media forwards provider-specific page/cursor controls, so retain it as a
	// bounded observation until its continuation contract is known.
	pageKey := ""
	if _, ok := properties["page"]; ok && (operation == "automationsSearch" || operation == "ideasSearch" || operation == "mediaSearch" && request["path"] == "library") {
		pageKey = "page"
	}
	cursorKey := ""
	if _, ok := properties["cursor"]; ok {
		cursorKey = "cursor"
	}
	control := offsetKey
	if control == "" {
		control = pageKey
	}
	start, _ := integer(request[control])
	if start < 0 {
		return snap, errors.New("starting offset must not be negative")
	}
	if raw, ok := request[control]; ok {
		if _, valid := integer(raw); !valid {
			return snap, errors.New("starting offset must be an integer")
		}
	}
	initial := start == 0
	if _, paged := properties["page"]; paged && pageKey == "" {
		initial = false
	}
	if cursorKey != "" {
		cursor, ok := request[cursorKey].(string)
		if _, present := request[cursorKey]; present && !ok {
			return snap, errors.New("starting cursor must be a string")
		}
		initial = cursor == ""
	}
	if operation == "mediaSearch" && request["path"] != "library" {
		initial = false
	}
	seenCursors := map[string]bool{}
	if cursor, ok := request[cursorKey].(string); ok && cursor != "" {
		seenCursors[cursor] = true
	}
	seen := map[string]bool{}
	seenPages := map[string]int{}
	pages := 0
	totalKnown := -1
	offset := start
	lastPageComplete := false
	for pages < maxPages {
		if err := ctx.Err(); err != nil {
			return snap, err
		}
		raw, err := fetch(ctx, request)
		if err != nil {
			return snap, fmt.Errorf("capture page %d: %w", pages+1, err)
		}
		page, err := NormalizeOperation(operation, raw)
		if err != nil {
			return snap, fmt.Errorf("normalize page %d: %w", pages+1, err)
		}
		pages++
		for k, v := range page.Meta {
			snap.Meta[k] = v
		}
		if len(snap.Projection) == 0 {
			if columns, ok := page.Meta["columns"].([]string); ok {
				snap.Projection = append([]string{}, columns...)
				sort.Strings(snap.Projection)
			}
		}
		if page.Total != nil {
			if totalKnown >= 0 && totalKnown != *page.Total {
				snap.Meta["total_changed_during_capture"] = true
			}
			totalKnown = *page.Total
		}
		if (control != "" || cursorKey != "") && len(page.Rows) > 0 {
			// Compare normalized rows rather than echoed response metadata.
			// Reordering unchanged rows does not make a distinct page.
			fingerprint, err := snapshotPageFingerprint(page.Rows)
			if err != nil {
				return snap, fmt.Errorf("compare page %d: %w", pages, err)
			}
			if prior, ok := seenPages[fingerprint]; ok {
				lastPageComplete = false
				snap.Meta["repeated_page"] = true
				snap.Meta["repeated_page_number"] = pages
				snap.Meta["repeated_from_page"] = prior
				snap.Meta["pagination_control"] = control
				if cursorKey != "" {
					snap.Meta["pagination_control"] = cursorKey
				}
				snap.Meta["completeness_reason"] = fmt.Sprintf("upstream repeated the same records and content from page %d after advancing %s; capture stopped and remains partial", prior, snap.Meta["pagination_control"])
				break
			}
			seenPages[fingerprint] = pages
		}
		for _, row := range page.Rows {
			id := StableID(row)
			if id != "" && seen[id] {
				continue
			}
			if id != "" {
				seen[id] = true
			}
			snap.Rows = append(snap.Rows, row)
		}
		lastPageComplete = page.Complete
		more := page.HasMore != nil && *page.HasMore
		if page.HasMore != nil && !more {
			lastPageComplete = true
			break
		}
		if !more && totalKnown >= 0 && initial && len(snap.Rows) >= totalKnown {
			lastPageComplete = true
			break
		}
		if cursorKey != "" {
			next, _ := page.Meta["next_cursor"].(string)
			if next == "" {
				// Without an explicit end marker or total, an absent token alone
				// does not prove that the upstream result is exhaustive.
				lastPageComplete = false
				break
			}
			lastPageComplete = false
			if seenCursors[next] {
				snap.Meta["repeated_cursor"] = true
				snap.Meta["completeness_reason"] = "upstream repeated a continuation cursor; capture remains partial"
				break
			}
			if pages >= maxPages {
				break
			}
			seenCursors[next] = true
			request[cursorKey] = next
			continue
		}
		if control == "" {
			_, limited := properties["limit"]
			_, paged := properties["page"]
			_, externalCursor := properties["from"]
			if !limited && !paged && !externalCursor && !more {
				lastPageComplete = true
			}
			break
		}
		if len(page.Rows) == 0 {
			lastPageComplete = !more && offsetKey != ""
			break
		}
		// A page number requires an explicit continuation signal. Offset
		// collections can be walked until an observed empty page.
		if pageKey != "" && !more {
			lastPageComplete = false
			break
		}
		lastPageComplete = false
		if pages >= maxPages {
			break
		}
		if pageKey != "" {
			offset++
		} else {
			offset += len(page.Rows)
		}
		request[control] = offset
		if limit, ok := integer(page.Meta["limit"]); ok {
			if _, exists := request["limit"]; !exists {
				request["limit"] = limit
			}
		}

	}
	snap.Complete = initial && lastPageComplete
	if totalKnown >= 0 && len(snap.Rows) < totalKnown {
		snap.Complete = false
		snap.Meta["total_not_fully_observed"] = true
	}
	if changed, _ := snap.Meta["total_changed_during_capture"].(bool); changed {
		snap.Complete = false
	}
	snap.Meta["pages_fetched"] = pages
	snap.Meta["rows_observed"] = len(snap.Rows)
	snap.Meta["starting_offset"] = start
	if pageKey != "" {
		snap.Meta["starting_page"] = start
	}
	if cursorKey != "" {
		snap.Meta["starting_cursor"] = input[cursorKey]
	}
	snap.Meta["max_pages"] = maxPages
	snap.Meta["captured_at"] = snap.FetchedAt.Format(time.RFC3339Nano)
	if totalKnown >= 0 {
		snap.Meta["matched_count"] = totalKnown
	}
	if !snap.Complete {
		if _, exists := snap.Meta["completeness_reason"]; !exists {
			snap.Meta["completeness_reason"] = "bounded or unverifiable collection; only observed records are available"
		}
	}
	return snap, nil
}

func snapshotPageFingerprint(rows []map[string]any) (string, error) {
	values := make([]string, 0, len(rows))
	for _, row := range rows {
		raw, err := json.Marshal(row)
		if err != nil {
			return "", err
		}
		values = append(values, string(raw))
	}
	sort.Strings(values)
	return strings.Join(values, "\n"), nil
}
