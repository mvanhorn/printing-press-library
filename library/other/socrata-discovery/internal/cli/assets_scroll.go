// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
