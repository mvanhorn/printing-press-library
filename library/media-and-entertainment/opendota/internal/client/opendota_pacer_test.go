// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// A queued caller must give up when its ctx ends while another holder keeps the lock.
func TestPaceWithFileHonorsContextWhileLockHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pace.lock")
	holder, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	ok, err := tryLockPaceFile(holder)
	if err != nil || !ok {
		t.Skipf("file locking unavailable: ok=%v err=%v", ok, err)
	}
	defer func() { _ = unlockPaceFile(holder) }()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	err = paceWithFile(ctx, path)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("paceWithFile error = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("paceWithFile blocked %s past its deadline", elapsed)
	}
}

// A caller right after another request waits out the interval; ctx cancels that wait too.
func TestPaceWithFileSpacesRequests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pace.lock")
	if err := os.WriteFile(path, []byte(strconv.FormatInt(time.Now().UnixNano(), 10)), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := paceWithFile(ctx, path); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected the interval wait to honor ctx, got %v", err)
	}
	if err := os.WriteFile(path, []byte(strconv.FormatInt(time.Now().Add(-2*paceInterval).UnixNano(), 10)), 0o600); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := paceWithFile(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > paceInterval/2 {
		t.Fatalf("stale timestamp should not delay the request")
	}
}
