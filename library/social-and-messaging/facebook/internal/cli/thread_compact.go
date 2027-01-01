// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import "encoding/json"

// The generic compactor treats empty comments as optional metadata. For a
// thread, an observed empty list is distinct from a missing comments field.
func compactThread(data json.RawMessage) json.RawMessage {
	compact := compactFields(data, nil)
	var thread struct {
		Comments []json.RawMessage `json:"comments"`
	}
	if json.Unmarshal(data, &thread) != nil || thread.Comments == nil || len(thread.Comments) != 0 {
		return compact
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(compact, &fields) != nil || fields == nil {
		return compact
	}
	fields["comments"] = json.RawMessage("[]")
	out, err := json.Marshal(fields)
	if err != nil {
		return compact
	}
	return out
}
