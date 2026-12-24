// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bufio"
	"context"
	"io"
	"strings"
	"time"
)

// readAllContext reads all bytes from r until EOF or ctx cancellation.
// Execute catches the first SIGINT/SIGTERM to cancel cmd.Context(), so
// blocking stdin reads must select on ctx.Done() rather than hanging until
// the pipe closes or a second signal arrives.
func readAllContext(ctx context.Context, r io.Reader) ([]byte, error) {
	if ctx == nil {
		return io.ReadAll(r)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	type readResult struct {
		data []byte
		err  error
	}
	done := make(chan readResult, 1)
	go func() {
		data, err := io.ReadAll(r)
		done <- readResult{data: data, err: err}
	}()
	select {
	case res := <-done:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return res.data, res.err
	case <-ctx.Done():
		unblockReader(r)
		return nil, ctx.Err()
	}
}

// scanBatchLinesContext reads trimmed non-empty, non-comment lines from r
// until EOF or ctx cancellation.
func scanBatchLinesContext(ctx context.Context, r io.Reader) ([]string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	type scanResult struct {
		lines []string
		err   error
	}
	done := make(chan scanResult, 1)
	go func() {
		var lines []string
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			if err := ctx.Err(); err != nil {
				done <- scanResult{err: err}
				return
			}
			if line := strings.TrimSpace(sc.Text()); line != "" && !strings.HasPrefix(line, "#") {
				lines = append(lines, line)
			}
		}
		done <- scanResult{lines: lines, err: sc.Err()}
	}()
	select {
	case res := <-done:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return res.lines, res.err
	case <-ctx.Done():
		unblockReader(r)
		return nil, ctx.Err()
	}
}

// unblockReader wakes a pollable reader (such as a pipe *os.File) when the
// context is cancelled without closing shared handles like os.Stdin.
func unblockReader(r io.Reader) {
	if dl, ok := r.(interface{ SetReadDeadline(time.Time) error }); ok {
		_ = dl.SetReadDeadline(time.Now())
	}
}
