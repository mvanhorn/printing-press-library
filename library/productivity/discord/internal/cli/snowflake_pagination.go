package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/productivity/discord/internal/platform"
)

// paginationTypeSnowflake marks Discord list endpoints that return a bare JSON
// array and page with `before`/`after` snowflake ids taken from the items
// themselves. The response carries no cursor or has-more field, so the
// generic paginator can only ever return page 1 for them.
//
// For this pagination type the generic paginatedGet arguments mean:
//   - cursorParam: the default walk direction, "after" (ascending) or
//     "before" (descending, e.g. channel messages, whose first page is the
//     newest). A caller-supplied --before or --after overrides it.
//   - nextCursorPath: the item field holding the snowflake to page by, such
//     as "id" or "user.id". Separate alternatives with "|" when the endpoint
//     may return either shape, as in "user.id|user_id".
const paginationTypeSnowflake = "snowflake"

func paginatedGetSnowflake(ctx context.Context, c interface {
	GetWithHeaders(ctx context.Context, path string, params map[string]string, headers map[string]string) (json.RawMessage, error)
}, path string, params map[string]string, headers map[string]string, fetchAll bool, defaultDirection, limitParam string, defaultPageSize int, idPath string) (json.RawMessage, error) {
	// Snowflake cursors are exempt from the "0" strip: after=0 is a valid
	// explicit start-of-history cursor.
	clean := map[string]string{}
	for k, v := range params {
		if v == "" {
			continue
		}
		if snowflakeCursorParams[k] || (v != "0" && v != "false") {
			clean[k] = v
		}
	}
	if !fetchAll {
		return c.GetWithHeaders(ctx, path, clean, headers)
	}

	pageSize := defaultPageSize
	if limit, err := strconv.Atoi(clean[limitParam]); err == nil && limit > 0 {
		pageSize = limit
	}
	if pageSize <= 0 {
		pageSize = 100
	}
	if limitParam != "" {
		clean[limitParam] = strconv.Itoa(pageSize)
	}

	if clean["around"] != "" {
		return nil, usageErr(fmt.Errorf("--around returns a single page centred on one message and cannot be combined with --all; use --before or --after instead"))
	}
	direction := defaultDirection
	switch {
	case clean["before"] != "":
		direction = "before"
	case clean["after"] != "":
		direction = "after"
	}
	// Seed forward walks explicitly. Without a cursor some lists (scheduled
	// event users) start from the newest ids, and walking forward from there
	// would skip everything older.
	if direction == "after" && clean["after"] == "" {
		clean["after"] = "0"
	}

	allItems := make([]json.RawMessage, 0)
	page := 0
	for {
		page++
		if humanFriendly {
			fmt.Fprintf(os.Stderr, "fetching page %d...\n", page)
		} else {
			fmt.Fprintf(os.Stderr, `{"event":"page_fetch","page":%d}`+"\n", page)
		}

		data, err := c.GetWithHeaders(ctx, path, clean, headers)
		if err != nil {
			return nil, err
		}
		if isDryRunResponseForClient(c, data) {
			return data, nil
		}

		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return nil, fmt.Errorf("snowflake pagination expects a JSON array response from %s: %w", path, err)
		}
		if len(items) == 0 {
			break
		}
		next, ok := snowflakeEdge(items, idPath, direction == "after")
		if ok && !snowflakeAdvances(clean[direction], next, direction == "after") {
			// The API ignored the cursor and served the same window again.
			// Drop the page instead of appending duplicates.
			emitSnowflakeCursorStalledWarning(ctx, direction)
			break
		}
		allItems = append(allItems, items...)
		if len(items) < pageSize {
			break
		}
		if !ok {
			emitMissingPaginationCursorWarning(ctx, idPath)
			break
		}
		if page >= paginatedGetMaxPages {
			emitPaginatedGetMaxPagesWarning(ctx)
			break
		}
		clean[direction] = next
	}

	if humanFriendly {
		fmt.Fprintf(os.Stderr, "fetched %d items across %d pages\n", len(allItems), page)
	} else {
		fmt.Fprintf(os.Stderr, `{"event":"complete","total":%d,"pages":%d}`+"\n", len(allItems), page)
	}
	result, err := json.Marshal(allItems)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(result), nil
}

var snowflakeCursorParams = map[string]bool{"before": true, "after": true, "around": true}

// snowflakeAdvances reports whether next moves past the cursor that produced
// the page: strictly higher when walking forward, strictly lower backward.
func snowflakeAdvances(sent, next string, forward bool) bool {
	if sent == "" {
		return true
	}
	s, err1 := strconv.ParseUint(sent, 10, 64)
	n, err2 := strconv.ParseUint(next, 10, 64)
	if err1 != nil || err2 != nil {
		return true
	}
	if forward {
		return n > s
	}
	return n < s
}

func emitSnowflakeCursorStalledWarning(ctx context.Context, direction string) {
	platform.MarkContextTruncated(ctx, platform.TruncationReason{Kind: "pagination_cursor_repeated", Configured: "advancing_" + direction, Observed: "stalled_" + direction, MoreAvailable: true})
	if humanFriendly {
		fmt.Fprintf(os.Stderr, "warning: --all got a page that did not move past the %s cursor; returning fetched pages only.\n", direction)
	} else {
		fmt.Fprintf(os.Stderr, `{"event":"truncated","reason":"pagination_cursor_repeated","cursor_param":%q,"message":"--all got a page that did not move past the cursor; returning fetched pages only"}`+"\n", direction)
	}
}

// snowflakeEdge returns the highest (wantMax) or lowest snowflake found at
// idPath across items. Discord does not order every list the same way, so the
// edge is computed instead of taken from the first or last element.
func snowflakeEdge(items []json.RawMessage, idPath string, wantMax bool) (string, bool) {
	var edge uint64
	found := false
	for _, item := range items {
		var obj map[string]json.RawMessage
		if json.Unmarshal(item, &obj) != nil {
			continue
		}
		var raw json.RawMessage
		ok := false
		for _, candidate := range strings.Split(idPath, "|") {
			if raw, ok = rawAtPath(obj, candidate); ok {
				break
			}
		}
		if !ok {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) != nil {
			s = strings.TrimSpace(string(raw))
		}
		id, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			continue
		}
		if !found || (wantMax && id > edge) || (!wantMax && id < edge) {
			edge = id
			found = true
		}
	}
	if !found {
		return "", false
	}
	return strconv.FormatUint(edge, 10), true
}
