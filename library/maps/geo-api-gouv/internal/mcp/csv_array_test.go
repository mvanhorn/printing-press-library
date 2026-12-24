// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"net/url"
	"testing"
)

// MCP array bindings must send one csv value per the API Géo spec.
func TestMCPArrayQueryParamIsCSV(t *testing.T) {
	got := appendMCPArrayQueryParam("/communes", "fields", []any{"nom", "code"}, "form", false)
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if vals := u.Query()["fields"]; len(vals) != 1 || vals[0] != "nom,code" {
		t.Fatalf("want fields=nom,code, got %q", got)
	}
}
