// Copyright 2026 markvandeven and contributors. Licensed under Apache-2.0. See LICENSE.
package client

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

	"github.com/mvanhorn/printing-press-library/library/sales-and-crm/tenderned/internal/config"
)

type failureRoundTripper func(*http.Request) (*http.Response, error)

func (f failureRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type failureBody struct {
	io.Reader
	readErr, closeErr error
}

func (b failureBody) Read(p []byte) (int, error) {
	if b.readErr != nil {
		return 0, b.readErr
	}
	return b.Reader.Read(p)
}
func (b failureBody) Close() error { return b.closeErr }
func TestResponseReadAndCloseErrors(t *testing.T) {
	readErr := errors.New("fixture read failure")
	closeErr := errors.New("fixture close failure")
	for _, tc := range []struct {
		name              string
		status            int
		readErr, closeErr error
	}{
		{"close", 200, nil, closeErr}, {"read and close", 200, readErr, closeErr}, {"HTTP error and close", 403, nil, closeErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New(&config.Config{BaseURL: "https://fixture.invalid"}, time.Second, 0)
			c.NoCache = true
			c.HTTPClient.Transport = failureRoundTripper(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: failureBody{Reader: strings.NewReader("{}"), readErr: tc.readErr, closeErr: tc.closeErr}}, nil
			})
			_, err := c.Get(context.Background(), "/fixture", nil)
			if tc.readErr != nil && !errors.Is(err, tc.readErr) {
				t.Fatalf("lost read error: %v", err)
			}
			if !errors.Is(err, tc.closeErr) {
				t.Fatalf("lost close error: %v", err)
			}
			if tc.status >= 400 {
				var apiErr *APIError
				if !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status {
					t.Fatalf("lost API status: %v", err)
				}
			}
		})
	}
}
func TestCacheFailurePreservesSuccessfulResponse(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		t.Run(map[bool]string{false: "cached read", true: "fresh read"}[fresh], func(t *testing.T) {
			c := New(&config.Config{BaseURL: "https://fixture.invalid"}, time.Second, 0)
			c.cacheDir = filepath.Join(t.TempDir(), "blocked")
			if err := os.WriteFile(c.cacheDir, []byte("file blocks cache directory"), 0600); err != nil {
				t.Fatal(err)
			}
			c.HTTPClient.Transport = failureRoundTripper(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("{}"))}, nil
			})
			var data []byte
			var err error
			if fresh {
				data, err = c.GetNoCache(context.Background(), "/fixture", nil)
			} else {
				data, err = c.Get(context.Background(), "/fixture", nil)
			}
			if err != nil || string(data) != "{}" {
				t.Fatalf("optional cache broke successful response: %s %v", data, err)
			}
		})
	}
}
