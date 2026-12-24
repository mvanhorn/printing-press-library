// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/osv/internal/cliutil/testenv"
)

func TestUbuntuPackageMappingToolDeclaresAndSendsStringArray(t *testing.T) {
	testenv.Isolate(t)

	s := server.NewMCPServer("ubuntu-mapping-test", "test")
	RegisterTools(s)

	const toolName = "v1experimental_osv-query-ubuntu-package-mapping"
	entry := s.GetTool(toolName)
	if entry == nil {
		t.Fatalf("tool %s not registered", toolName)
	}
	prop, ok := entry.Tool.InputSchema.Properties["binary_names"].(map[string]any)
	if !ok {
		t.Fatalf("binary_names property missing or non-object: %#v", entry.Tool.InputSchema.Properties["binary_names"])
	}
	if prop["type"] != "array" {
		t.Fatalf("binary_names schema type = %v, want \"array\"", prop["type"])
	}
	items, ok := prop["items"].(map[string]any)
	if !ok || items["type"] != "string" {
		t.Fatalf("binary_names items schema = %#v, want {\"type\":\"string\"}", prop["items"])
	}

	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1experimental/ubuntu/binary-to-source" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"source_names":["openssl"]},{"source_names":["glibc"]}]}`))
	}))
	defer srv.Close()
	t.Setenv("OSV_BASE_URL", srv.URL)

	res, err := entry.Handler(context.Background(), mcplib.CallToolRequest{
		Params: mcplib.CallToolParams{
			Name: toolName,
			Arguments: map[string]any{
				"binary_names": []any{"libssl3", "libc6"},
				"ecosystem":    "Ubuntu:22.04:LTS",
			},
		},
	})
	if err != nil {
		t.Fatalf("handler protocol error: %v", err)
	}
	if res == nil || res.IsError {
		t.Fatalf("handler returned tool error: %#v", res)
	}
	gotNames, ok := gotBody["binary_names"].([]any)
	if !ok || len(gotNames) != 2 || gotNames[0] != "libssl3" || gotNames[1] != "libc6" {
		t.Fatalf("wire binary_names = %#v, want [\"libssl3\" \"libc6\"]", gotBody["binary_names"])
	}
	if gotBody["ecosystem"] != "Ubuntu:22.04:LTS" {
		t.Fatalf("wire ecosystem = %#v, want Ubuntu:22.04:LTS", gotBody["ecosystem"])
	}
}
