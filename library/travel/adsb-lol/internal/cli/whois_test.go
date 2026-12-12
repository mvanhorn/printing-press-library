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

// TestNovelWhoisHelpWires smoke-tests that the whois command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelWhoisHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"whois", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("whois --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "whois"} {
		if !strings.Contains(help, want) {
			t.Fatalf("whois --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelWhoisBehaviorAndValidationBeforeDryRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/hex/a03235":
			_, _ = w.Write([]byte(`{"ac":[{"hex":"a03235","flight":"AAL10 ","r":"N111ZM","t":"A321","alt_baro":32000}],"total":1}`))
		case "/1/trace/recent/a03235":
			_, _ = w.Write([]byte(`{"icao":"a03235","r":"N111ZM","t":"A321","ownOp":"Test Air","year":"2020","timestamp":1000,"trace":[[0,40.0,-73.0,30000,450,90,0,0,null],[60,40.1,-73.1,32000,450,90,0,0,null]]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	testenv.Isolate(t)
	t.Setenv("ADSB_LOL_BASE_URL", srv.URL)

	for _, args := range [][]string{
		{"whois", "a03235", "--kind", "bogus", "--dry-run", "--no-learn"},
		{"whois", "not-hex", "--kind", "hex", "--dry-run", "--no-learn"},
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
	cmd.SetArgs([]string{"whois", "a03235", "--json", "--no-cache", "--no-learn"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("whois failed: %v", err)
	}
	var res whoisResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if !res.Live || res.Hex != "a03235" || res.Owner != "Test Air" || res.Trace == nil || res.Trace.Points != 2 {
		t.Fatalf("unexpected whois result: %+v", res)
	}
}
