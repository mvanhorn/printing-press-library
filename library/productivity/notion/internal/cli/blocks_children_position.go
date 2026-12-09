// Copyright 2026 Nikica Jokic and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"strings"
)

// parseAppendPosition turns the --position flag of `blocks children append`
// into the object Notion expects in the request body's "position" field
// (Notion-Version 2026-03-11):
//
//	<block-id>  -> {"type":"after_block","after_block":{"id":"<block-id>"}}
//	start / end -> {"type":"start"} / {"type":"end"}
//	{...}       -> passed through as a JSON position object
//
// Notion rejects a bare string here, so anything else is a usage error rather
// than a value that is silently dropped or sent as-is.
func parseAppendPosition(raw string) (map[string]any, error) {
	value := strings.TrimSpace(raw)
	switch {
	case value == "":
		return nil, fmt.Errorf("--position must not be empty")
	case strings.HasPrefix(value, "{"):
		var position map[string]any
		if err := json.Unmarshal([]byte(value), &position); err != nil {
			return nil, fmt.Errorf("parsing --position JSON: %w", err)
		}
		return position, nil
	case strings.EqualFold(value, "start"), strings.EqualFold(value, "end"):
		return map[string]any{"type": strings.ToLower(value)}, nil
	}
	if !isNotionID(value) {
		return nil, fmt.Errorf("--position %q is not a block ID, \"start\", \"end\", or a JSON position object", raw)
	}
	return map[string]any{
		"type":        "after_block",
		"after_block": map[string]any{"id": value},
	}, nil
}

// isNotionID reports whether s is a Notion ID: 32 hex digits, with or
// without the UUID dashes.
func isNotionID(s string) bool {
	hex := strings.ReplaceAll(s, "-", "")
	if len(hex) != 32 {
		return false
	}
	for _, r := range hex {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}
