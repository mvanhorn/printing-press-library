// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
)

func TestWithUnknownGemNotFound(t *testing.T) {
	body := func(text string) func(context.Context, mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		return func(context.Context, mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
			return mcplib.NewToolResultText(text), nil
		}
	}
	res, _ := withUnknownGemNotFound(body(`{"version": "unknown"}`))(context.Background(), mcplib.CallToolRequest{})
	if res == nil || !res.IsError {
		t.Fatalf("unknown gem should be a tool error: %+v", res)
	}
	res, _ = withUnknownGemNotFound(body(`{"version":"3.2.0"}`))(context.Background(), mcplib.CallToolRequest{})
	if res == nil || res.IsError {
		t.Fatalf("real version should pass through: %+v", res)
	}
	if sharedMCPLimiter() != sharedMCPLimiter() {
		t.Fatal("MCP calls must share one limiter")
	}
}
