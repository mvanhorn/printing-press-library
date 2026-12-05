// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lt

import (
	"context"
	"sync"
	"time"
)

// ByteWindow enforces "at most Limit bytes in any Window" with a sliding log
// of past sends, matching the free tier's per-minute byte allowance (the
// request-count limiter alone lets five 18 KB chunks through in seconds).
type ByteWindow struct {
	Limit  int
	Window time.Duration

	mu    sync.Mutex
	sends []byteSend
	now   func() time.Time
	sleep func(context.Context, time.Duration) error
}

type byteSend struct {
	at    time.Time
	bytes int
}

// NewByteWindow returns a limiter allowing limit bytes per window.
func NewByteWindow(limit int, window time.Duration) *ByteWindow {
	return &ByteWindow{Limit: limit, Window: window, now: time.Now, sleep: sleepCtx}
}

// SetClock replaces the clock and sleep function (tests simulate minutes of
// pacing without waiting).
func (w *ByteWindow) SetClock(now func() time.Time, sleep func(context.Context, time.Duration) error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.now, w.sleep = now, sleep
}

// Wait blocks until sending n bytes keeps the window total within Limit, then
// records the send. A single request larger than Limit waits for an empty
// window and is then allowed through on its own.
func (w *ByteWindow) Wait(ctx context.Context, n int) error {
	if w == nil || w.Limit <= 0 || n <= 0 {
		return nil
	}
	for {
		w.mu.Lock()
		now := w.now()
		cut := 0
		for cut < len(w.sends) && now.Sub(w.sends[cut].at) >= w.Window {
			cut++
		}
		w.sends = w.sends[cut:]
		total := 0
		for _, s := range w.sends {
			total += s.bytes
		}
		if total+n <= w.Limit || len(w.sends) == 0 {
			w.sends = append(w.sends, byteSend{at: now, bytes: n})
			w.mu.Unlock()
			return nil
		}
		// Wait until enough of the oldest sends expire.
		need := total + n - w.Limit
		var wait time.Duration
		freed := 0
		for _, s := range w.sends {
			freed += s.bytes
			wait = w.Window - now.Sub(s.at)
			if freed >= need {
				break
			}
		}
		w.mu.Unlock()
		if wait <= 0 {
			wait = time.Millisecond
		}
		if err := w.sleep(ctx, wait); err != nil {
			return err
		}
	}
}
