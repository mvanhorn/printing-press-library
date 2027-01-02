// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"slices"
	"testing"

	"github.com/mark3labs/mcp-go/server"
)

// Kraken rejects PostTrade without a symbol, and MCP calls the endpoint
// without the CLI's own check.
func TestPostTradeToolRequiresSymbol(t *testing.T) {
	s := server.NewMCPServer("test", "test")
	RegisterTools(s)
	tool, ok := s.ListTools()["public_get-post-trade"]
	if !ok {
		t.Fatal("public_get-post-trade is not registered")
	}
	if !slices.Contains(tool.Tool.InputSchema.Required, "symbol") {
		t.Fatalf("required = %v, want symbol", tool.Tool.InputSchema.Required)
	}
}
