// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

//go:build !unix

package client

import "context"

// paceAcrossProcesses is a no-op where flock is unavailable; the in-process
// limiter still holds each process to 1 req/s.
func paceAcrossProcesses(ctx context.Context, targetURL string) error { return nil }
