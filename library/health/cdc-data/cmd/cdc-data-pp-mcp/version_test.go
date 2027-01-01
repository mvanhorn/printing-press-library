// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// TestMCPServerUsesVersionVariable verifies that main.go declares `var version`
// (so release stamping and -ldflags -X main.version work) and passes that
// identifier rather than a hardcoded literal to server.NewMCPServer.
func TestMCPServerUsesVersionVariable(t *testing.T) {
	if version == "" {
		t.Fatal("version variable must be non-empty")
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", nil, 0)
	if err != nil {
		t.Fatalf("parse main.go: %v", err)
	}
	foundCall := false
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "NewMCPServer" {
			return true
		}
		foundCall = true
		if len(call.Args) < 2 {
			t.Fatalf("NewMCPServer call has %d args, want at least 2", len(call.Args))
		}
		ident, ok := call.Args[1].(*ast.Ident)
		if !ok || ident.Name != "version" {
			t.Fatalf("NewMCPServer version argument must be identifier 'version', got %T (%v)", call.Args[1], call.Args[1])
		}
		return false
	})
	if !foundCall {
		t.Fatal("server.NewMCPServer call not found in main.go")
	}
}
