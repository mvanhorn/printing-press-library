// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/mvanhorn/printing-press-library/library/productivity/granola/internal/granola"
	"github.com/mvanhorn/printing-press-library/library/productivity/granola/internal/store"
)

func TestNotesGetTakesTheIDTheListingToolsReturn(t *testing.T) {
	const doc, note = "11111111-2222-4333-8444-555555555555", "not_PlanningNote01"
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GRANOLA_BASE_URL", srv.URL)
	t.Setenv("GRANOLA_API_KEY", "grn_test_key")
	t.Setenv("GRANOLA_CONFIG", "")
	db, err := store.OpenWithContext(context.Background(), dbPath())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := granola.SyncFromAPI(context.Background(), db.DB(), []granola.APINote{
		{ID: note, Title: "Planning", WebURL: "https://notes.granola.ai/d/" + doc},
	}); err != nil {
		t.Fatal(err)
	}

	s := server.NewMCPServer("test", "0")
	RegisterTools(s)
	for _, id := range []string{doc, note} {
		var req mcplib.CallToolRequest
		req.Params.Name = "notes_get"
		req.Params.Arguments = map[string]any{"note_id": id}
		res, err := s.GetTool("notes_get").Handler(context.Background(), req)
		if err != nil || res.IsError {
			t.Fatalf("notes_get %s: %v %+v", id, err, res)
		}
		if path != "/v1/notes/"+note {
			t.Errorf("notes_get %s requested %s", id, path)
		}
	}
}
