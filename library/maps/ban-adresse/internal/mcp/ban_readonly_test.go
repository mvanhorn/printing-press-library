// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/mvanhorn/printing-press-library/library/maps/ban-adresse/internal/cliutil"
)

// Both CSV batch endpoints are lookups (POST only because they upload a
// file), so read-only MCP mode must keep them registered.
func TestReadOnlyModeKeepsCSVLookupTools(t *testing.T) {
	t.Setenv(cliutil.MCPReadOnlyEnvVar, "1")
	s := server.NewMCPServer("test", "0")
	RegisterTools(s)
	tools := s.ListTools()
	for _, name := range []string{"geocode_search-csv", "reverse_csv", "reverse_reverse"} {
		entry, ok := tools[name]
		if !ok {
			t.Errorf("tool %q dropped in read-only mode", name)
			continue
		}
		if hint := entry.Tool.Annotations.ReadOnlyHint; hint == nil || !*hint {
			t.Errorf("tool %q missing readOnlyHint=true", name)
		}
	}
}
