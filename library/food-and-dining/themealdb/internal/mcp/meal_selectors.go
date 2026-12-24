// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"fmt"
	"strings"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// requireOneSelector wraps a TheMealDB tool whose endpoint accepts exactly one
// selector (search.php: name or letter; filter.php: ingredient, category or
// area). The free API does not combine selectors, so a call with none or
// several is rejected before any request instead of returning rows that ignore
// a constraint.
func requireOneSelector(names []string, next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		args := req.GetArguments()
		var set []string
		for _, name := range names {
			if v, ok := args[name]; ok && v != nil && strings.TrimSpace(fmt.Sprint(v)) != "" {
				set = append(set, name)
			}
		}
		if len(set) != 1 {
			msg := fmt.Sprintf("supply exactly one of %s", strings.Join(names, ", "))
			if len(set) > 1 {
				msg += "; got " + strings.Join(set, " and ")
			}
			return mcpToolError(msg), nil
		}
		return next(ctx, req)
	}
}
