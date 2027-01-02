// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/url"
	"strings"
)

// localUnsupportedQueryParams are API Géo filters whose semantics the local
// mirror cannot reproduce (zone is a territory set, type selects which commune
// kinds the API returns, nom is a fuzzy ranked name search that plain equality
// would turn into an exact match). A local read carrying one fails closed
// instead of answering a different question.
var localUnsupportedQueryParams = map[string]bool{"zone": true, "type": true, "nom": true}

// splitLocalReadPath separates the query string that array flags append to
// the request path, merges it into params (csv-joined, matching the API's
// collectionFormat), and returns the bare path. It returns the projected
// field list (from fields) separately so local reads can apply it.
func splitLocalReadPath(path string, params map[string]string) (string, map[string]string, []string, []string) {
	merged := make(map[string]string, len(params))
	for k, v := range params {
		merged[k] = v
	}
	if i := strings.IndexByte(path, '?'); i >= 0 {
		if vals, err := url.ParseQuery(path[i+1:]); err == nil {
			for k, v := range vals {
				merged[k] = strings.Join(v, ",")
			}
		}
		path = path[:i]
	}
	var fields []string
	if raw, ok := merged["fields"]; ok {
		for _, f := range strings.Split(raw, ",") {
			if f = strings.TrimSpace(f); f != "" {
				fields = append(fields, f)
			}
		}
		delete(merged, "fields")
	}
	var unsupported []string
	for k, v := range merged {
		if localUnsupportedQueryParams[k] && strings.TrimSpace(v) != "" {
			unsupported = append(unsupported, k)
		}
	}
	return path, merged, fields, unsupported
}

// projectLocalFields keeps only the requested top-level keys of a JSON object.
// Non-object input and an empty field list are returned unchanged.
func projectLocalFields(raw json.RawMessage, fields []string) json.RawMessage {
	if len(fields) == 0 {
		return raw
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return raw
	}
	out := make(map[string]json.RawMessage, len(fields))
	for _, f := range fields {
		if v, ok := obj[f]; ok {
			out[f] = v
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return raw
	}
	return b
}
