// Copyright 2026 Chris Drit and contributors. Licensed under Apache-2.0. See LICENSE.

package cliutil

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type baselineTransport func(*http.Request) (*http.Response, error)

func (f baselineTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type baselineBody struct{ io.Reader }

func (*baselineBody) Close() error { return io.ErrClosedPipe }

func TestProbePropagatesCloseError(t *testing.T) {
	client := &http.Client{Transport: baselineTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: &baselineBody{strings.NewReader("ok")}}, nil
	})}
	status, code, err := ProbeReachable(context.Background(), client, "https://fixture.invalid")
	if status != ReachabilityReachable || code != http.StatusOK || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected reachable headers with close error, got %s, %d, %v", status, code, err)
	}
}

type baselineFailWriter struct{ calls int }

func (w *baselineFailWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, io.ErrClosedPipe
}

func TestFanoutStopsAfterOutputFailure(t *testing.T) {
	w := &baselineFailWriter{}
	if err := FanoutReportErrors(w, []FanoutError{{Source: "one", Err: io.EOF}, {Source: "two", Err: io.EOF}}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected output error, got %v", err)
	}
	if w.calls != 1 {
		t.Fatalf("wrote %d times after destination failed", w.calls)
	}
}
