// Copyright 2026 markvandeven and contributors. Licensed under Apache-2.0. See LICENSE.
package cliutil

import (
	"errors"
	"testing"
)

type brokenFanoutWriter struct{ err error }

func (w brokenFanoutWriter) Write([]byte) (int, error) { return 0, w.err }
func TestFanoutReportErrorsBrokenWriter(t *testing.T) {
	want := errors.New("fixture broken warning stream")
	err := FanoutReportErrors(brokenFanoutWriter{want}, []FanoutError{{Source: "fixture", Err: errors.New("source failed")}})
	if !errors.Is(err, want) {
		t.Fatalf("warning output failure lost: %v", err)
	}
}
