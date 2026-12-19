// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"context"
	"reflect"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/spf13/cobra"
)

func osrmMirrorRoot() (*cobra.Command, *cobra.Command, *cobra.Command) {
	root := &cobra.Command{Use: "osrm-pp-cli"}
	closest := &cobra.Command{Use: "closest <origin> <candidate> [candidate...]", RunE: func(*cobra.Command, []string) error { return nil }}
	closest.Flags().String("within", "", "")
	tour := &cobra.Command{Use: "tour <stop> <stop> [stop...]", RunE: func(*cobra.Command, []string) error { return nil }}
	tour.Flags().Bool("roundtrip", true, "")
	root.AddCommand(closest, tour)
	return root, closest, tour
}

func callMirror(t *testing.T, bin string, cmd *cobra.Command, path []string, positionals []positionalArg, args map[string]any) []string {
	t.Helper()
	allowed := map[string]bool{"args": true}
	for k := range args {
		allowed[k] = true
	}
	blocked := map[string]bool{"args": true}
	for _, p := range positionals {
		blocked[p.InputName] = true
	}
	handler := shellOutToCLI(func() (string, error) { return bin, nil }, path, blocked, allowed, positionals, true, nil, cmd)
	result, err := handler(context.Background(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: args}})
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if result.IsError {
		t.Fatalf("tool error: %s", toolResultText(result))
	}
	return decodeArgvResult(t, result)
}

// Regression: negative longitudes were refused as flag-like positionals.
func TestShellOutNegativeCoordinatePositionals(t *testing.T) {
	bin := writeArgvHelper(t)
	_, closest, _ := osrmMirrorRoot()
	positionals := []positionalArg{
		{InputName: "origin", Display: "<origin>", Required: true},
		{InputName: "candidate", Display: "<candidate>", Required: true, Variadic: true},
	}
	got := callMirror(t, bin, closest, []string{"closest"}, positionals, map[string]any{
		"origin":    "-122.67,45.52",
		"candidate": []any{"-122.68,45.51", "-122.60,45.53"},
		"within":    "15m",
	})
	want := []string{"closest", "--within=15m", "--", "-122.67,45.52", "-122.68,45.51", "-122.60,45.53"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("argv = %#v, want %#v", got, want)
	}
}

func TestShellOutStillRefusesFlagLikePositionals(t *testing.T) {
	for _, tok := range []string{"--json", "-x", "--rate-limit=0"} {
		if err := validateStructuredPositionalToken(tok, "origin", 0, 0, true, nil); err == nil {
			t.Fatalf("flag-like token %q was accepted", tok)
		}
	}
	for _, tok := range []string{"-122.67,45.52", "-.5,1", "-0.1"} {
		if err := validateStructuredPositionalToken(tok, "origin", 0, 0, true, nil); err != nil {
			t.Fatalf("negative number %q refused: %v", tok, err)
		}
	}
}

// Regression: an explicit false boolean was dropped, so tour roundtrip=false
// still ran a round trip.
func TestShellOutExplicitFalseBoolean(t *testing.T) {
	bin := writeArgvHelper(t)
	_, _, tour := osrmMirrorRoot()
	positionals := []positionalArg{{InputName: "stop", Display: "<stop>", Required: true, Variadic: true}}
	got := callMirror(t, bin, tour, []string{"tour"}, positionals, map[string]any{
		"stop":      []any{"13.38,52.51", "13.39,52.52"},
		"roundtrip": false,
	})
	want := []string{"tour", "--roundtrip=false", "13.38,52.51", "13.39,52.52"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("argv = %#v, want %#v", got, want)
	}
	if got := cliArgsFromMCP(map[string]any{"roundtrip": true}, nil); !reflect.DeepEqual(got, []string{"--roundtrip"}) {
		t.Fatalf("true bool argv = %#v", got)
	}
}

func TestLocalPathRefusalAfterSeparator(t *testing.T) {
	if msg := localPathArgRefusal([]string{"--", "-122.67,45.52"}, nil); msg != "" {
		t.Fatalf("separator refused: %s", msg)
	}
	if msg := localPathArgRefusal([]string{"--", "/etc/passwd"}, nil); msg == "" {
		t.Fatal("absolute path after separator was not refused")
	}
}
