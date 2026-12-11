// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"testing"
)

func TestCacheHitRecorder(t *testing.T) {
	ctx, hit := WithCacheHitRecorder(context.Background())
	if hit.Load() {
		t.Fatal("recorder starts set")
	}
	markCacheHit(context.Background()) // no recorder: must not panic
	markCacheHit(ctx)
	if !hit.Load() {
		t.Fatal("markCacheHit did not set the recorder")
	}
}
