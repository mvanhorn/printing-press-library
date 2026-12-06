// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/travel/swiss-transport/internal/cli"
)

// mcpBodyObject turns a whole-body MCP argument into the request body for
// POST /v1/fare. It accepts an object, or a JSON string holding one, and
// reduces a connections response or list to the single connection the fare
// service prices, so the MCP tool matches `fare --stdin`.
func mcpBodyObject(name string, v any) (map[string]any, error) {
	var raw []byte
	switch t := v.(type) {
	case nil:
		return nil, fmt.Errorf("%s is required: pass one connection object from connections_search", name)
	case string:
		if strings.TrimSpace(t) == "" {
			return nil, fmt.Errorf("%s is required: pass one connection object from connections_search", name)
		}
		raw = []byte(t)
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return nil, fmt.Errorf("%s is not JSON-encodable: %w", name, err)
		}
		raw = b
	}
	obj, err := cli.FareConnectionBody(raw)
	if err != nil {
		msg := strings.ReplaceAll(err.Error(), "stdin", name)
		return nil, fmt.Errorf("%s", msg)
	}
	return obj, nil
}
