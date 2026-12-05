// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"strings"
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

func TestMCPWholeNumber(t *testing.T) {
	if n, err := mcpWholeNumber(map[string]any{}, "offset", 0); err != nil || n != 0 {
		t.Fatalf("default = %d, %v", n, err)
	}
	if n, err := mcpWholeNumber(map[string]any{"offset": float64(12)}, "offset", 0); err != nil || n != 12 {
		t.Fatalf("12 = %d, %v", n, err)
	}
	for _, bad := range []any{float64(-1), 1.5, "3"} {
		if _, err := mcpWholeNumber(map[string]any{"offset": bad}, "offset", 0); err == nil {
			t.Fatalf("%v should be rejected", bad)
		}
	}
}

func TestCompactOversizedGem(t *testing.T) {
	small := json.RawMessage(`{"name":"rack","version":"3.2.0"}`)
	if string(compactOversizedGem(small)) != string(small) {
		t.Fatal("small entry should pass through")
	}
	big, _ := json.Marshal(map[string]any{"name": "huge", "version": "1.0", "info": strings.Repeat("x", maxSearchEntryBytes*2)})
	out := compactOversizedGem(big)
	if len(out) > maxSearchEntryBytes || !strings.Contains(string(out), `"huge"`) || !strings.Contains(string(out), "_pp_compacted") {
		t.Fatalf("oversized entry not compacted: %.200s", out)
	}
}
