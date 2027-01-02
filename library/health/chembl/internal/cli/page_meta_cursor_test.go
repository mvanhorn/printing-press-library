// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
)

// ChEMBL reports its total under page_meta. Without it every page looked like
// the last one.
func TestSinglePageNextCursorReadsPageMeta(t *testing.T) {
	body := json.RawMessage(`{"molecules":[{"molecule_chembl_id":"A"},{"molecule_chembl_id":"B"}],"page_meta":{"limit":2,"offset":2,"total_count":5}}`)
	for _, tc := range []struct{ name, offset, want string }{
		{"first page", "", "2"},
		{"middle page", "2", "4"},
		{"last page", "4", ""},
	} {
		params := map[string]string{"limit": "2"}
		if tc.offset != "" {
			params["offset"] = tc.offset
		}
		next, sawTotal, _, ok := SinglePageNextCursor(body, "", "", "offset", "offset", "limit", params, "/molecule")
		if !ok || !sawTotal || next != tc.want {
			t.Errorf("%s: next = %q (total seen %v, ok %v), want %q", tc.name, next, sawTotal, ok, tc.want)
		}
	}
}
