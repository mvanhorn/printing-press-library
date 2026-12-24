// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored regression test: verify reads the local filesystem and must stay CLI-only.

package mcp

import (
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"
)

func TestFigshareVerifyNotExposedOverMCP(t *testing.T) {
	s := server.NewMCPServer("figshare-verify-hidden", "test")
	RegisterTools(s)
	tools := s.ListTools()
	if len(tools) == 0 {
		t.Fatal("RegisterTools registered no tools")
	}
	sawManifest := false
	for name := range tools {
		if name == "verify" || strings.HasSuffix(name, "_verify") {
			t.Errorf("verify must not be an MCP tool, found %q", name)
		}
		if name == "manifest" || strings.HasSuffix(name, "manifest") {
			sawManifest = true
		}
	}
	if !sawManifest {
		t.Error("expected the manifest novel command to remain exposed")
	}
}
