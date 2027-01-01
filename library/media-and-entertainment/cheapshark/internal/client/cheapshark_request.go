// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: CheapShark request quirks (see .printing-press-patches/).

package client

import (
	"net/url"
	"strings"
)

// UserAgent is sent on every request. CheapShark answers HTTP 400 when no
// User-Agent is present and asks clients to identify themselves. The cli
// package overwrites this with the build version at startup.
var UserAgent = "cheapshark-pp-cli/0.1.0"

// normalizeQueryValue undoes CheapShark's pre-encoding of deal IDs. The API
// returns dealID values already URL-encoded ("...%2B...%3D"). Passed through a
// query encoder unchanged they become "%252B" and the lookup returns nothing,
// so the deal-lookup "id" parameter is unescaped before it is encoded once.
func normalizeQueryValue(path, key, value string) string {
	if key != "id" || !strings.Contains(value, "%") {
		return value
	}
	if p := strings.TrimRight(path, "/"); !strings.HasSuffix(p, "/deals") {
		return value
	}
	return UnescapeDealID(value)
}

// UnescapeDealID returns the decoded form of a CheapShark dealID. Values that
// are not valid escapes are returned unchanged.
func UnescapeDealID(id string) string {
	id = strings.TrimSpace(id)
	if !strings.Contains(id, "%") {
		return id
	}
	decoded, err := url.PathUnescape(id)
	if err != nil {
		return id
	}
	return decoded
}
