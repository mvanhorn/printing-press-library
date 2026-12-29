// Copyright 2026 Chris Drit and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/sec-edgar/internal/config"
)

type baselineTransport func(*http.Request) (*http.Response, error)

func (f baselineTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type baselineBody struct {
	io.Reader
	closeError error
	closed     bool
}

func (b *baselineBody) Close() error {
	b.closed = true
	return b.closeError
}

func TestGetPropagatesResponseCloseFailure(t *testing.T) {
	body := &baselineBody{Reader: strings.NewReader(`{"ok":true}`), closeError: io.ErrClosedPipe}
	c := New(&config.Config{BaseURL: "https://fixture.invalid"}, time.Second, 0)
	c.NoCache = true
	c.HTTPClient.Transport = baselineTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: body, Header: make(http.Header)}, nil
	})
	if _, err := c.Get("/", nil); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected response close error, got %v", err)
	}
	if !body.closed {
		t.Fatal("response body was not closed")
	}
}

func TestGetCacheWriteFailureKeepsLiveResponse(t *testing.T) {
	c := New(&config.Config{BaseURL: "https://fixture.invalid"}, time.Second, 0)
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.cacheDir = blocker
	c.HTTPClient.Transport = baselineTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: make(http.Header)}, nil
	})
	data, err := c.Get("/", nil)
	if err != nil || string(data) != `{"ok":true}` {
		t.Fatalf("cache failure must not discard the live result: %s, %v", data, err)
	}
}
