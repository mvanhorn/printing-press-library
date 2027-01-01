// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/cliutil/testenv"
)

func TestBatchStdinCancelsWhilePipeOpen(t *testing.T) {
	testenv.Isolate(t)
	pr, pw := io.Pipe()
	defer pw.Close()
	defer pr.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cmd := RootCmd()
	cmd.SetArgs([]string{"batch", "--file", "-", "--json"})
	cmd.SetIn(pr)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	errCh := make(chan error, 1)
	go func() {
		errCh <- cmd.ExecuteContext(ctx)
	}()

	// Give the command a moment to enter the blocking stdin scan, then cancel
	// while the write end of the pipe stays open.
	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if code := ExitCode(err); code != 1 {
			t.Fatalf("ExitCode(%v) = %d, want 1 (not usage error 2)", err, code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("batch --file - stayed blocked on open stdin after context cancellation")
	}
}

func TestFeedbackStdinCancelsWhilePipeOpen(t *testing.T) {
	home := testenv.Isolate(t)
	pr, pw := io.Pipe()
	defer pw.Close()
	defer pr.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cmd := RootCmd()
	cmd.SetArgs([]string{"feedback", "--stdin"})
	cmd.SetIn(pr)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	errCh := make(chan error, 1)
	go func() {
		errCh <- cmd.ExecuteContext(ctx)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("feedback --stdin stayed blocked on open stdin after context cancellation")
	}

	// Ensure cancellation did not write a partial/empty ledger entry.
	var found bool
	_ = filepath.Walk(home, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && filepath.Base(p) == "feedback.jsonl" {
			found = true
		}
		return nil
	})
	if found {
		t.Fatal("cancelled feedback --stdin unexpectedly created feedback.jsonl")
	}
}

func TestFeedbackStdinReadsNormallyWhenClosed(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"feedback", "--stdin", "--json"})
	cmd.SetIn(strings.NewReader("helpful note from stdin\n"))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})

	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("feedback --stdin failed: %v", err)
	}
	if !strings.Contains(out.String(), "helpful note from stdin") {
		t.Fatalf("unexpected output:\n%s", out.String())
	}
}
