// Copyright 2026 markvandeven and contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/sales-and-crm/tenderned/internal/store"
	"github.com/spf13/cobra"
)

type outputFailureWriter struct {
	err   error
	match string
}

func (w outputFailureWriter) Write(p []byte) (int, error) {
	if w.match == "" || strings.Contains(string(p), w.match) {
		return 0, w.err
	}
	return len(p), nil
}

type failingSyncClient struct{ err error }

func (c failingSyncClient) Get(context.Context, string, map[string]string) (json.RawMessage, error) {
	return nil, c.err
}
func (failingSyncClient) RateLimit() float64 { return 0 }
func TestDoctorOutputFailure(t *testing.T) {
	for _, asJSON := range []bool{false, true} {
		t.Run(map[bool]string{false: "human", true: "JSON"}[asJSON], func(t *testing.T) {
			path := doctorProbeConfig(t, "http://127.0.0.1:1")
			ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
			defer cancel()
			want := errors.New("fixture broken output")
			cmd := RootCmd()
			cmd.SetOut(outputFailureWriter{err: want})
			cmd.SetErr(io.Discard)
			args := []string{"--config", path, "--no-color", "doctor"}
			if asJSON {
				args = append(args, "--json")
			}
			cmd.SetArgs(args)
			if err := cmd.ExecuteContext(ctx); !errors.Is(err, want) {
				t.Fatalf("output error lost: %v", err)
			}
		})
	}
}
func TestCacheReportOutputFailure(t *testing.T) {
	doctorProbeConfig(t, "http://127.0.0.1:1")
	want := errors.New("fixture broken cache report")
	report := collectCacheReport(context.Background(), "")
	for _, match := range []string{"", "db_path:"} {
		if err := renderCacheReport(outputFailureWriter{err: want, match: match}, report); !errors.Is(err, want) {
			t.Fatalf("output %q error lost: %v", match, err)
		}
	}
}
func TestSyncOutputFailurePreservesCause(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestResource(t, db)
	old := humanFriendly
	humanFriendly = false
	defer func() { humanFriendly = old }()
	sourceErr := errors.New("fixture upstream failure")
	writeErr := errors.New("fixture broken event stream")
	result := syncResource(context.Background(), failingSyncClient{sourceErr}, db, "notices", "", false, 1, false, nil, outputFailureWriter{err: writeErr, match: "sync_error"})
	if !errors.Is(result.Err, sourceErr) || !errors.Is(result.Err, writeErr) {
		t.Fatalf("sync must preserve both failures: %v", result.Err)
	}
}
func TestSyncHintsOutputFailure(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestResource(t, db)
	want := errors.New("fixture broken hint stream")
	writer := outputFailureWriter{err: want}
	if err := emitSyncHints(writer, db, "notices", time.Hour); !errors.Is(err, want) {
		t.Fatalf("hint output error lost: %v", err)
	}
	cmd := &cobra.Command{}
	cmd.SetErr(writer)
	if hintIfUnsynced(cmd, db, "notices") {
		t.Fatal("failed hint must not count as emitted")
	}
}

type staticSyncClient struct{ body string }

func (c staticSyncClient) Get(context.Context, string, map[string]string) (json.RawMessage, error) {
	return json.RawMessage(c.body), nil
}
func (staticSyncClient) RateLimit() float64 { return 0 }

func TestSyncKeepsStoredCountWhenWarningOutputFails(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestResource(t, db)
	old := humanFriendly
	humanFriendly = true
	defer func() { humanFriendly = old }()
	broken, err := os.CreateTemp(t.TempDir(), "closed-stderr")
	if err != nil {
		t.Fatal(err)
	}
	if err := broken.Close(); err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = broken
	defer func() { os.Stderr = previous }()
	body := `[{"id":"kept"},{},{}]`
	result := syncResource(context.Background(), staticSyncClient{body: body}, db, "notices", "", false, 1, false, nil, io.Discard)
	os.Stderr = previous
	if !errors.Is(result.Err, os.ErrClosed) {
		t.Fatalf("expected the warning-output failure, got %v", result.Err)
	}
	if result.Count != 1 {
		t.Fatalf("sync dropped the committed row from its count: count=%d", result.Count)
	}
}
