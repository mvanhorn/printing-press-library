// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"

	"github.com/mvanhorn/printing-press-library/library/other/socrata-discovery/internal/cliutil"
)

// scrollStartCursor is the first deep-scroll cursor. The generated client
// drops empty query values, and the API orders scroll results by 4x4 id, so a
// cursor below every real id returns the first page.
const scrollStartCursor = "0000-0000"

// scrollPageSize is the per-request page size for `assets list --all`.
const scrollPageSize = 1000

// scrollCatalogRaw reads every catalog match with the scroll_id cursor instead
// of offset paging, which the API caps at 10000. Each page passes the last
// result's id as scroll_id. It stops on a short page or at maxResults (0 means
// no cap) and reports whether it stopped because of the cap.
func scrollCatalogRaw(ctx context.Context, c catalogGetter, base map[string]string, startAfter string, pageSize, maxResults int) ([]json.RawMessage, bool, error) {
	if pageSize <= 0 {
		pageSize = scrollPageSize
	}
	cursor := startAfter
	if cursor == "" {
		cursor = scrollStartCursor
	}
	var out []json.RawMessage
	seen := map[string]bool{}
	for {
		limit := pageSize
		if maxResults > 0 {
			if remaining := maxResults - len(out); remaining < limit {
				limit = remaining
			}
			if limit <= 0 {
				return out, true, nil
			}
		}
		params := make(map[string]string, len(base)+2)
		for k, v := range base {
			if k == "offset" || k == "order" || k == "scroll_id" || k == "limit" || v == "" {
				continue
			}
			params[k] = v
		}
		params["scroll_id"] = cursor
		params["limit"] = strconv.Itoa(limit)
		raw, err := c.Get(ctx, "/v1", params)
		if err != nil {
			return out, false, err
		}
		if len(bytes.TrimSpace(raw)) == 0 {
			return out, false, nil
		}
		var page struct {
			Results []json.RawMessage `json:"results"`
			Error   string            `json:"error"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return out, false, fmt.Errorf("decoding catalog response: %w", err)
		}
		if page.Error != "" {
			return out, false, fmt.Errorf("catalog API error: %s", cliutil.EscapeTerminalControls(page.Error))
		}
		out = append(out, page.Results...)
		if len(page.Results) < limit {
			return out, false, nil
		}
		var last struct {
			Resource struct {
				ID string `json:"id"`
			} `json:"resource"`
		}
		if err := json.Unmarshal(page.Results[len(page.Results)-1], &last); err != nil || last.Resource.ID == "" {
			return out, false, fmt.Errorf("catalog page ended without a resource id to continue the scroll")
		}
		if seen[last.Resource.ID] {
			return out, false, fmt.Errorf("catalog scroll repeated cursor %s", last.Resource.ID)
		}
		seen[last.Resource.ID] = true
		cursor = last.Resource.ID
		if maxResults > 0 && len(out) >= maxResults {
			return out, true, nil
		}
	}
}

// saveAutoRead keeps the auto data source's write-through behavior for the
// hand-routed asset reads: successful live results reach the local store.
// writeThroughCache honors the no-local-data switch.
func saveAutoRead(ctx context.Context, flags *rootFlags, prov DataProvenance, data json.RawMessage) {
	if flags.dataSource != "auto" || prov.Source != "live" {
		return
	}
	writeThroughCache(ctx, "assets", data)
}

// scrollAssetsWithFallback runs the scroll read for `assets list --all`. In
// auto mode a successful read is saved locally, and a network error falls
// back to synced data through the generic local reader, which marks the
// result as local and applies the full-sync completeness rule.
func scrollAssetsWithFallback(ctx context.Context, c catalogGetter, flags *rootFlags, path string, params map[string]string, startAfter string, pageSize, maxResults int, warn io.Writer) (json.RawMessage, DataProvenance, error) {
	items, capped, err := scrollCatalogRaw(ctx, c, params, startAfter, pageSize, maxResults)
	if err != nil {
		if flags.dataSource != "auto" || !isNetworkError(err) {
			return nil, DataProvenance{}, err
		}
		localParams := make(map[string]string, len(params))
		for k, v := range params {
			if k == "offset" || k == "limit" || k == "scroll_id" || k == "order" || v == "" {
				continue
			}
			localParams[k] = v
		}
		data, prov, localErr := scrollLocalFallback(ctx, flags, warn, path, localParams)
		if localErr != nil {
			return nil, DataProvenance{}, localFallbackError(err, localErr)
		}
		data, capped, boundErr := applyScrollBounds(data, startAfter, maxResults)
		if boundErr != nil {
			return nil, DataProvenance{}, localFallbackError(err, boundErr)
		}
		if capped && warn != nil {
			fmt.Fprintf(warn, "warning: stopped at --max-results %d; more saved matches may remain.\n", maxResults)
		}
		return data, attachFreshness(prov, flags), nil
	}
	if items == nil {
		items = []json.RawMessage{}
	}
	if capped && warn != nil {
		fmt.Fprintf(warn, "warning: stopped at --max-results %d; more matches may remain.\n", maxResults)
	}
	data, err := json.Marshal(items)
	if err != nil {
		return nil, DataProvenance{}, err
	}
	prov := attachFreshness(DataProvenance{Source: "live", ResourceType: "assets"}, flags)
	saveAutoRead(ctx, flags, prov, data)
	return data, prov, nil
}

// scrollLocalFallback is swappable in tests.
var scrollLocalFallback = func(ctx context.Context, flags *rootFlags, warn io.Writer, path string, params map[string]string) (json.RawMessage, DataProvenance, error) {
	return resolveLocal(ctx, flags, warn, "assets", true, path, params, networkFallbackReason)
}

// applyScrollBounds applies the scroll contract to saved rows: keep rows whose
// 4x4 id sorts after startAfter, ordered by id like the live cursor, and stop
// at maxResults (0 means no cap). It reports whether the cap cut rows off.
func applyScrollBounds(data json.RawMessage, startAfter string, maxResults int) (json.RawMessage, bool, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil {
		var env struct {
			Results []json.RawMessage `json:"results"`
		}
		if envErr := json.Unmarshal(data, &env); envErr != nil || env.Results == nil {
			return nil, false, fmt.Errorf("saved assets are not a list: %w", err)
		}
		items = env.Results
	}
	type row struct {
		id  string
		raw json.RawMessage
	}
	rows := make([]row, 0, len(items))
	for _, raw := range items {
		var r struct {
			Resource struct {
				ID string `json:"id"`
			} `json:"resource"`
		}
		if err := json.Unmarshal(raw, &r); err != nil || r.Resource.ID == "" {
			return nil, false, fmt.Errorf("saved asset has no resource id, so the scroll cursor cannot be applied")
		}
		if startAfter != "" && r.Resource.ID <= startAfter {
			continue
		}
		rows = append(rows, row{r.Resource.ID, raw})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].id < rows[j].id })
	capped := false
	if maxResults > 0 && len(rows) > maxResults {
		rows = rows[:maxResults]
		capped = true
	}
	out := make([]json.RawMessage, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.raw)
	}
	b, err := json.Marshal(out)
	return b, capped, err
}
