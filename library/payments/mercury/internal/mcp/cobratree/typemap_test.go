// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/spf13/cobra"
)

func TestToolOptionsForFlagsSkipsMCPHiddenFlags(t *testing.T) {
	cmd := &cobra.Command{Use: "create"}
	cmd.Flags().Bool("stdin", false, "Read body from stdin")
	cmd.Flags().String("notes", "", "Reimbursement notes")
	if err := cmd.Flags().SetAnnotation("stdin", HiddenAnnotation, []string{"true"}); err != nil {
		t.Fatal(err)
	}

	tool := mcplib.NewTool("create", toolOptionsForFlags(cmd)...)
	if _, ok := tool.InputSchema.Properties["stdin"]; ok {
		t.Error("annotated stdin flag is present in the MCP schema")
	}
	if _, ok := tool.InputSchema.Properties["notes"]; !ok {
		t.Error("ordinary notes flag is missing from the MCP schema")
	}
}
