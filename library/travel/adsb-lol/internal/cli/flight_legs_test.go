// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/cliutil/testenv"
)

// TestNovelFlightLegsHelpWires smoke-tests that the flight-legs command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelFlightLegsHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"flight-legs", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("flight-legs --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "flight-legs"} {
		if !strings.Contains(help, want) {
			t.Fatalf("flight-legs --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelFlightLegsBehaviorAndValidationBeforeDryRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/1/trace/full/a03235" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"icao":"a03235","r":"N111ZM","t":"A321","ownOp":"Test Air","timestamp":1000,"trace":[
			[0,40.0,-73.0,"ground",5,0,0,0,null],
			[60,40.1,-73.1,5000,250,90,0,0,null],
			[120,40.5,-73.5,25000,400,90,0,0,null],
			[180,41.0,-74.0,"ground",15,90,0,0,null]
		]}`))
	}))
	defer srv.Close()

	testenv.Isolate(t)
	t.Setenv("ADSB_LOL_BASE_URL", srv.URL)

	// Invalid hex and invalid --gap must fail before --dry-run.
	for _, args := range [][]string{
		{"flight-legs", "not-hex", "--dry-run", "--no-learn"},
		{"flight-legs", "~2a1b3c", "--dry-run", "--no-learn"},
		{"flight-legs", "a03235", "--gap", "0s", "--dry-run", "--no-learn"},
	} {
		bad := RootCmd()
		var buf bytes.Buffer
		bad.SetOut(&buf)
		bad.SetErr(&buf)
		bad.SetArgs(args)
		if err := bad.Execute(); err == nil || ExitCode(err) != 2 {
			t.Fatalf("args %v: expected exit 2, got err=%v code=%d", args, err, ExitCode(err))
		}
	}

	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"flight-legs", "a03235", "--json", "--no-cache", "--no-learn"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("flight-legs failed: %v", err)
	}
	var res flightLegsResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if res.Hex != "a03235" || res.Points != 4 || len(res.Legs) != 1 || res.Legs[0].MaxAltFt != 25000 {
		t.Fatalf("unexpected flight-legs result: %+v", res)
	}
}
