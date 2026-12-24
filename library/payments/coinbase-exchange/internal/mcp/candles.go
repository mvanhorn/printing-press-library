// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: response shaping for MCP endpoint tools.

package mcp

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/cli"
)

// mcpResponseTransforms rewrites a successful endpoint response before it is
// wrapped as an MCP result, keyed by the tool's path template.
var mcpResponseTransforms = map[string]func(data json.RawMessage, args map[string]any) json.RawMessage{
	"/products/{product_id}/candles": func(data json.RawMessage, args map[string]any) json.RawMessage {
		return cli.CandleRowsToObjects(data, fmt.Sprint(args["product_id"]), mcpIntArg(args["granularity"]))
	},
}

func applyMCPResponseTransform(pathTemplate string, data json.RawMessage, args map[string]any) json.RawMessage {
	if fn, ok := mcpResponseTransforms[pathTemplate]; ok && len(data) > 0 {
		return fn(data, args)
	}
	return data
}

func mcpIntArg(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}
