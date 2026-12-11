// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"reflect"
	"testing"

	"github.com/spf13/cobra"
)

// A false MCP boolean must reach the CLI explicitly. Dropping it would leave a
// flag that defaults to true (collection wallpapers --public-domain) enabled.
func TestCliArgsFromMCP_FalseBoolOverridesTrueDefault(t *testing.T) {
	got := cliArgsFromMCP(map[string]any{"public-domain": false, "limit": float64(2)}, nil)
	want := []string{"--limit=2", "--public-domain=false"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("argv = %v, want %v", got, want)
	}

	var publicDomain bool
	cmd := &cobra.Command{Use: "wallpapers", RunE: func(*cobra.Command, []string) error { return nil }}
	cmd.Flags().BoolVar(&publicDomain, "public-domain", true, "")
	cmd.Flags().Int("limit", 10, "")
	cmd.SetArgs(got)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if publicDomain {
		t.Fatal("public-domain stayed true after MCP passed false")
	}

	if got := cliArgsFromMCP(map[string]any{"public-domain": true}, nil); !reflect.DeepEqual(got, []string{"--public-domain"}) {
		t.Fatalf("true argv = %v, want bare --public-domain", got)
	}
}
