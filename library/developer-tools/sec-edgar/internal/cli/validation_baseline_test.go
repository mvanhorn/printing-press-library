// Copyright 2026 Chris Drit and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
)

type baselineFailWriter struct{}

func (baselineFailWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestDiscoveryPropagatesOutputFailure(t *testing.T) {
	for _, scenario := range []string{"empty", "list", "methods"} {
		t.Run(scenario, func(t *testing.T) {
			root := &cobra.Command{Use: "test"}
			cmd := newAPICmd(&rootFlags{})
			root.AddCommand(cmd)
			args := []string{"api"}
			if scenario != "empty" {
				hidden := &cobra.Command{Use: "hidden", Hidden: true, Short: "test interface"}
				hidden.AddCommand(&cobra.Command{Use: "read"})
				root.AddCommand(hidden)
				if scenario == "methods" {
					args = append(args, "hidden")
				}
			}
			root.SetOut(baselineFailWriter{})
			root.SetErr(io.Discard)
			root.SetArgs(args)
			if err := root.Execute(); !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("expected output error, got %v", err)
			}
		})
	}
}

func TestAuthStatusPropagatesOutputFailure(t *testing.T) {
	t.Setenv("SEC_EDGAR_USER_AGENT", "")
	cmd := newAuthStatusCmd(&rootFlags{configPath: filepath.Join(t.TempDir(), "config.toml")})
	cmd.SetOut(baselineFailWriter{})
	if err := cmd.RunE(cmd, nil); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected output error, got %v", err)
	}
}

func TestOutputFormatsPropagateWriterFailure(t *testing.T) {
	for _, mode := range []struct {
		name  string
		flags rootFlags
	}{
		{"json", rootFlags{asJSON: true}},
		{"csv", rootFlags{csv: true}},
		{"plain", rootFlags{plain: true}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			data := json.RawMessage(`[{"id":"fixture","name":"test"}]`)
			if err := printOutputWithFlags(baselineFailWriter{}, data, &mode.flags); !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("expected output error, got %v", err)
			}
		})
	}
}

type baselineFailCloser struct{}

func (baselineFailCloser) Close() error { return io.ErrClosedPipe }

func TestCloseIntoPreservesOperationAndCleanupErrors(t *testing.T) {
	resultErr := io.ErrUnexpectedEOF
	closeInto(baselineFailCloser{}, &resultErr)
	if !errors.Is(resultErr, io.ErrUnexpectedEOF) || !errors.Is(resultErr, io.ErrClosedPipe) {
		t.Fatalf("lost operation or cleanup error: %v", resultErr)
	}
}

func TestCacheReportPropagatesOutputFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := renderCacheReport(baselineFailWriter{}, collectCacheReport(context.Background(), "")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected cache report output error, got %v", err)
	}
}

func TestSyncPropagatesClosedOutput(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("SEC_EDGAR_CONFIG", filepath.Join(home, "config.toml"))
	t.Setenv("SEC_EDGAR_USER_AGENT", "Regression fixture fixture@example.invalid")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `[]`); err != nil {
			t.Errorf("fixture response: %v", err)
		}
	}))
	defer server.Close()
	t.Setenv("SEC_EDGAR_BASE_URL", server.URL)
	closed, err := os.CreateTemp(home, "closed-output")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	originalOutput, originalHumanFriendly := os.Stdout, humanFriendly
	os.Stdout, humanFriendly = closed, false
	t.Cleanup(func() { os.Stdout, humanFriendly = originalOutput, originalHumanFriendly })
	cmd := newSyncCmd(&rootFlags{})
	cmd.SetArgs([]string{})
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("expected closed output error, got %v", err)
	}
}
