// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
)

func TestRequireOneSelectorRejectsNoneAndMany(t *testing.T) {
	called := 0
	next := func(context.Context, mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		called++
		return mcplib.NewToolResultText("ok"), nil
	}
	h := requireOneSelector([]string{"ingredient", "category", "area"}, next)
	for _, args := range []map[string]any{
		{},
		{"category": "Seafood", "area": "British"},
		{"category": " ", "area": ""},
	} {
		req := mcplib.CallToolRequest{}
		req.Params.Arguments = args
		res, err := h(context.Background(), req)
		if err != nil || res == nil || !res.IsError {
			t.Fatalf("args %v: want tool error, got %+v err=%v", args, res, err)
		}
	}
	req := mcplib.CallToolRequest{}
	req.Params.Arguments = map[string]any{"category": "Seafood"}
	if res, err := h(context.Background(), req); err != nil || res.IsError || called != 1 {
		t.Fatalf("single selector should pass through: %+v err=%v called=%d", res, err, called)
	}
}
