// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func callFareTool(t *testing.T, args map[string]any) (*mcplib.CallToolResult, []map[string]any) {
	t.Helper()
	resetMCPPathEnv(t)
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/fare" {
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		bodies = append(bodies, got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"prices":[{"class":2,"amount":42}]}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("SWISS_TRANSPORT_BASE_URL", srv.URL)

	s := server.NewMCPServer("swiss-transport", "test")
	RegisterTools(s)
	tool := s.GetTool("fare_fare")
	if tool == nil {
		t.Fatal("fare_fare not registered")
	}
	if _, ok := tool.Tool.InputSchema.Properties["connection"]; !ok {
		t.Fatalf("fare_fare schema has no connection input: %+v", tool.Tool.InputSchema.Properties)
	}
	if len(tool.Tool.InputSchema.Required) != 1 || tool.Tool.InputSchema.Required[0] != "connection" {
		t.Fatalf("fare_fare required = %v, want [connection]", tool.Tool.InputSchema.Required)
	}
	req := mcplib.CallToolRequest{}
	req.Params.Name = "fare_fare"
	req.Params.Arguments = args
	res, err := tool.Handler(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	return res, bodies
}

func resultText(res *mcplib.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(mcplib.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestMCPFareToolSendsConnectionAsBody(t *testing.T) {
	conn := map[string]any{
		"from":     map[string]any{"station": map[string]any{"name": "Bern"}},
		"to":       map[string]any{"station": map[string]any{"name": "Basel SBB"}},
		"sections": []any{map[string]any{"journey": map[string]any{"name": "IC 61"}}},
	}
	res, bodies := callFareTool(t, map[string]any{"connection": conn})
	if res.IsError {
		t.Fatalf("fare_fare returned error: %s", resultText(res))
	}
	if len(bodies) != 1 {
		t.Fatalf("fare requests = %d, want 1", len(bodies))
	}
	if _, ok := bodies[0]["sections"]; !ok {
		t.Fatalf("fare body has no sections: %v", bodies[0])
	}
	if _, ok := bodies[0]["connection"]; ok {
		t.Fatalf("fare body wrapped the connection instead of sending it: %v", bodies[0])
	}
	if !strings.Contains(resultText(res), "42") {
		t.Fatalf("fare result missing price: %s", resultText(res))
	}
}

func TestMCPFareToolUnwrapsConnectionsResponse(t *testing.T) {
	resp := map[string]any{"connections": []any{
		map[string]any{"sections": []any{}, "duration": "00d01:00:00"},
		map[string]any{"sections": []any{}, "duration": "00d02:00:00"},
	}}
	res, bodies := callFareTool(t, map[string]any{"connection": resp})
	if res.IsError {
		t.Fatalf("fare_fare returned error: %s", resultText(res))
	}
	if len(bodies) != 1 || bodies[0]["duration"] != "00d01:00:00" {
		t.Fatalf("fare body = %v, want the first connection", bodies)
	}
}

func TestMCPFareToolRejectsMissingOrInvalidConnection(t *testing.T) {
	for name, args := range map[string]map[string]any{
		"missing":     {},
		"no-sections": {"connection": map[string]any{"foo": "bar"}},
		"empty-list":  {"connection": map[string]any{"connections": []any{}}},
	} {
		t.Run(name, func(t *testing.T) {
			res, bodies := callFareTool(t, args)
			if !res.IsError {
				t.Fatalf("expected tool error, got %s", resultText(res))
			}
			if len(bodies) != 0 {
				t.Fatalf("invalid input reached the API: %v", bodies)
			}
			if strings.Contains(resultText(res), "stdin") {
				t.Fatalf("error mentions stdin: %s", resultText(res))
			}
		})
	}
}
