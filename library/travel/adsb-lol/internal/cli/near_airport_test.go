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

// TestNovelNearAirportHelpWires smoke-tests that the near-airport command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelNearAirportHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"near-airport", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("near-airport --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "near-airport"} {
		if !strings.Contains(help, want) {
			t.Fatalf("near-airport --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelNearAirportBehaviorAndValidationBeforeDryRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/0/airport/KJFK":
			_, _ = w.Write([]byte(`{"icao":"KJFK","iata":"JFK","name":"John F Kennedy Intl","location":"New York","lat":40.64,"lon":-73.78,"alt_feet":13}`))
		case "/v2/point/40.64/-73.78/15":
			_, _ = w.Write([]byte(`{"ac":[
				{"hex":"a00001","flight":"GND1","alt_baro":"ground","lat":40.64,"lon":-73.78},
				{"hex":"a00002","flight":"AIR1","alt_baro":2013,"lat":40.70,"lon":-73.78}
			],"total":2}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	testenv.Isolate(t)
	t.Setenv("ADSB_LOL_BASE_URL", srv.URL)

	for _, args := range [][]string{
		{"near-airport", "BAD_ICAO!!", "--dry-run", "--no-learn"},
		{"near-airport", "KJFK", "--radius", "999", "--dry-run", "--no-learn"},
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
	cmd.SetArgs([]string{"near-airport", "KJFK", "--radius", "15", "--airborne", "--json", "--no-cache", "--no-learn"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("near-airport failed: %v", err)
	}
	var res nearAirportResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if res.Count != 1 || len(res.Aircraft) != 1 || res.Aircraft[0].Hex != "a00002" || res.Aircraft[0].State != "airborne" {
		t.Fatalf("unexpected near-airport result: %+v", res)
	}
	if res.Aircraft[0].AboveField == nil || *res.Aircraft[0].AboveField != 2000 {
		t.Fatalf("expected 2000 ft above field, got %v", res.Aircraft[0].AboveField)
	}
}
