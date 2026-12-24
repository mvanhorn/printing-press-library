// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"testing"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/cli"
	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/mcp/cobratree"
)

// server-diff takes an arbitrary --against host, so it must not become an
// MCP tool.
func TestServerDiffNotExposedOverMCP(t *testing.T) {
	root := cli.RootCmd()
	cmd := cobratree.CommandAtPath(root, []string{"server-diff"})
	if cmd == nil {
		t.Fatal("server-diff not found")
	}
	if cobratree.CommandExposableOverMCP(cmd) {
		t.Fatal("server-diff is exposed over MCP")
	}
}
