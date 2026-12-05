// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: no cross-process pacing where flock is unavailable.

//go:build !unix

package client

import "context"

func paceAcrossProcesses(ctx context.Context) error { return nil }
