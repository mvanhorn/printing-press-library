// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

//go:build !unix

package pace

import (
	"net/http"
	"time"
)

// wait does nothing where file locks are not available; the per-process
// limiter still applies.
func wait(_ *http.Request, _ string, _ time.Duration) error { return nil }
