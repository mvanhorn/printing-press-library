// Copyright 2026 Mherzog4 and contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type shutdownTransport func(*http.Request) (*http.Response, error)

func (f shutdownTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSyncWaitsForWorkersAfterOutputFailure(t *testing.T) {
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	path := doctorProbeConfig(t, "https://shutdown.fixture.invalid")
	broken, err := os.CreateTemp(t.TempDir(), "closed-stderr")
	if err != nil {
		t.Fatal(err)
	}
	if err := broken.Close(); err != nil {
		t.Fatal(err)
	}
	previousStderr := os.Stderr
	os.Stderr = broken
	defer func() { os.Stderr = previousStderr }()
	previousTransport := http.DefaultTransport
	defer func() { http.DefaultTransport = previousTransport }()
	started := make(chan struct{})
	canceled := make(chan struct{})
	release := make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer close(release)
	http.DefaultTransport = shutdownTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/filings/" {
			select {
			case <-started:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("[]"))}, nil
		}
		close(started)
		<-r.Context().Done()
		close(canceled)
		<-release
		return nil, r.Context().Err()
	})
	cmd := RootCmd()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--config", path, "--human-friendly", "--no-color", "sync", "--resources", "filings,clients", "--concurrency", "2", "--max-pages", "1", "--db", filepath.Join(t.TempDir(), "data.db")})
	done := make(chan error, 1)
	go func() { done <- cmd.ExecuteContext(ctx) }()
	select {
	case <-canceled:
	case err := <-done:
		t.Fatalf("command returned without canceling and joining workers: %v", err)
	case <-ctx.Done():
		t.Fatal("worker was not canceled after output failure")
	}
	select {
	case err := <-done:
		t.Fatalf("command returned before worker cleanup finished: %v", err)
	default:
	}
	release <- struct{}{}
	select {
	case err := <-done:
		if !errors.Is(err, os.ErrClosed) {
			t.Fatalf("lost output error: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("command did not finish after worker cleanup")
	}
}
