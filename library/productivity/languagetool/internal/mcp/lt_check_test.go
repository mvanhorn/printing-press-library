// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil/testenv"
)

func TestCheckCreateSendsFormEncodedBody(t *testing.T) {
	testenv.Isolate(t)
	var gotType, gotText, gotLang string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotType = r.Header.Get("Content-Type")
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		gotText, gotLang = r.PostForm.Get("text"), r.PostForm.Get("language")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"language":{"code":"en-US","detectedLanguage":{"code":"en-US"}},"matches":[{"message":"m","offset":0,"length":4,"rule":{"id":"R1"}}]}`))
	}))
	defer srv.Close()
	t.Setenv("LANGUAGETOOL_BASE_URL", srv.URL+"/v2")

	res, err := ltCheckFormHandler()(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name:      "check_create",
		Arguments: map[string]any{"text": "This are bad.", "language": "en-US"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	if !strings.HasPrefix(gotType, "application/x-www-form-urlencoded") {
		t.Fatalf("content type = %q, want form encoding", gotType)
	}
	if gotText != "This are bad." || gotLang != "en-US" {
		t.Fatalf("form fields text=%q language=%q", gotText, gotLang)
	}
	text := res.Content[0].(mcplib.TextContent).Text
	if !strings.Contains(text, `"R1"`) {
		t.Fatalf("result missing match: %s", text)
	}
}

func TestCheckCreateRequiresTextOrData(t *testing.T) {
	testenv.Isolate(t)
	res, err := ltCheckFormHandler()(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name: "check_create", Arguments: map[string]any{"language": "en-US"},
	}})
	if err != nil || !res.IsError {
		t.Fatalf("want tool error, got %v %+v", err, res)
	}
}
