// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/mvanhorn/printing-press-library/library/maps/osrm/internal/cliutil"
)

func TestMCPReadOnlyPreservesLocalWriteLearningTools(t *testing.T) {
	t.Setenv(cliutil.MCPReadOnlyEnvVar, "")
	fullServer := server.NewMCPServer("osrm", "test")
	RegisterTools(fullServer)
	fullTools := fullServer.ListTools()

	// Confirm the non-local-write mutating commands exist when read-only is off
	// so the assertions below actually verify filtering.
	for _, mutating := range []string{"learnings_forget", "learnings_reject"} {
		if _, ok := fullTools[mutating]; !ok {
			t.Fatalf("expected %q to be registered when %s is unset", mutating, cliutil.MCPReadOnlyEnvVar)
		}
	}

	t.Setenv(cliutil.MCPReadOnlyEnvVar, "1")
	roServer := server.NewMCPServer("osrm", "test")
	RegisterTools(roServer)
	roTools := roServer.ListTools()

	localWriteTools := []string{
		"teach",
		"teach_playbook",
		"teach_lookup",
		"teach_pattern",
		"playbook_amend",
		"learnings_confirm",
	}
	for _, name := range localWriteTools {
		entry, ok := roTools[name]
		if !ok {
			t.Fatalf("local-write learning tool %q was dropped under %s=1", name, cliutil.MCPReadOnlyEnvVar)
		}
		if entry.Tool.Annotations.ReadOnlyHint != nil && *entry.Tool.Annotations.ReadOnlyHint {
			t.Fatalf("local-write tool %q must not set readOnlyHint=true", name)
		}
		if entry.Tool.Annotations.OpenWorldHint == nil || !*entry.Tool.Annotations.OpenWorldHint {
			t.Fatalf("local-write tool %q openWorldHint = %v, want true", name, entry.Tool.Annotations.OpenWorldHint)
		}
	}

	for _, readOnly := range []string{"route_get", "table_get", "closest", "directions", "assign", "tour", "detour", "recall", "sql", "context"} {
		if _, ok := roTools[readOnly]; !ok {
			t.Fatalf("read-only tool %q missing under %s=1", readOnly, cliutil.MCPReadOnlyEnvVar)
		}
	}

	for _, mutating := range []string{"learnings_forget", "learnings_reject"} {
		if _, ok := roTools[mutating]; ok {
			t.Fatalf("non-local-write mutating tool %q survived under %s=1", mutating, cliutil.MCPReadOnlyEnvVar)
		}
	}

	// Any other tool without readOnlyHint=true and without local-write metadata
	// must still be removed (fail closed).
	roServer.AddTool(
		mcplib.NewTool("custom_write", mcplib.WithDescription("write external state")),
		func(context.Context, mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
			return mcplib.NewToolResultText("ok"), nil
		},
	)
	dropNonReadOnlyTools(roServer)
	if _, ok := roServer.ListTools()["custom_write"]; ok {
		t.Fatal("dropNonReadOnlyTools failed to remove unannotated write tool")
	}
	if _, ok := roServer.ListTools()["teach"]; !ok {
		t.Fatal("dropNonReadOnlyTools removed local-write tool teach on direct call")
	}
}
