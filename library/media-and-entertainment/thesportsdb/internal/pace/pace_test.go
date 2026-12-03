// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

package pace

import (
	"testing"
	"time"
)

func TestNextSlot(t *testing.T) {
	now := time.Unix(1000, 0)
	cases := []struct {
		name string
		last time.Time
		want time.Duration
	}{
		{"never", time.Time{}, 0},
		{"long ago", now.Add(-5 * time.Second), 0},
		{"half a gap ago", now.Add(-time.Second), time.Second},
		{"booked ahead by another process", now.Add(time.Second), 3 * time.Second},
		{"broken far-future value", now.Add(time.Hour), 2 * time.Second},
	}
	for _, c := range cases {
		if got := nextSlot(c.last, now, 2*time.Second); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestReadLast(t *testing.T) {
	if !readLast([]byte("junk")).IsZero() || !readLast(nil).IsZero() {
		t.Error("broken state must read as never")
	}
	if readLast([]byte("1000000000")).UnixNano() != 1000000000 {
		t.Error("stored nanoseconds not read back")
	}
}
