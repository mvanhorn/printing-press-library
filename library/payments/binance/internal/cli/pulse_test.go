// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/payments/binance/internal/cliutil/testenv"
)

// TestNovelPulseHelpWires smoke-tests that the pulse command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelPulseHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"pulse", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("pulse --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "pulse"} {
		if !strings.Contains(help, want) {
			t.Fatalf("pulse --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestPulseRowAlwaysEmitsLiquidityLowerBound(t *testing.T) {
	b, err := json.Marshal(pulseRow{Symbol: "ETHUSDT"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"liquidity_is_lower_bound":false`) {
		t.Fatalf("row schema must keep liquidity_is_lower_bound when false: %s", b)
	}
}
