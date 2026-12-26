// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/mvanhorn/printing-press-library/library/productivity/granola/internal/granola"
	"github.com/mvanhorn/printing-press-library/library/productivity/granola/internal/store"
)

// withPublicNoteID lets a public API tool take the id the listing tools return.
// The store lists a meeting under its document UUID, which that API rejects.
func withPublicNoteID(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		args := req.GetArguments()
		if id, ok := args["note_id"].(string); ok && !granola.IsPublicNoteID(id) {
			if db, err := store.OpenReadOnly(dbPath()); err == nil {
				defer db.Close()
				if noteID, err := granola.PublicNoteID(ctx, db.DB(), id); err == nil {
					args["note_id"] = noteID
				}
			}
		}
		return next(ctx, req)
	}
}
