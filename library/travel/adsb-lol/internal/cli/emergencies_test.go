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

// TestNovelEmergenciesHelpWires smoke-tests that the emergencies command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelEmergenciesHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"emergencies", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("emergencies --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "emergencies"} {
		if !strings.Contains(help, want) {
			t.Fatalf("emergencies --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelEmergenciesBehaviorAndValidationBeforeDryRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/sqk/7700":
			_, _ = w.Write([]byte(`{"ac":[{"hex":"a03235","flight":"AAL10 ","r":"N111ZM","t":"A321","squawk":"7700","dbFlags":1}],"total":1}`))
		case "/v2/sqk/7600":
			_, _ = w.Write([]byte(`{"ac":[{"hex":"a03235","flight":"AAL10 "},{"hex":"4ca87c","flight":"BAW123","t":"B738"}],"total":2}`))
		default:
			_, _ = w.Write([]byte(`{"ac":[],"total":0}`))
		}
	}))
	defer srv.Close()

	testenv.Isolate(t)
	t.Setenv("ADSB_LOL_BASE_URL", srv.URL)

	// Invalid --codes must fail before --dry-run short-circuits.
	bad := RootCmd()
	bad.SetArgs([]string{"emergencies", "--codes", "1200", "--dry-run", "--no-learn"})
	var badOut bytes.Buffer
	bad.SetOut(&badOut)
	bad.SetErr(&badOut)
	if err := bad.Execute(); err == nil || ExitCode(err) != 2 {
		t.Fatalf("expected exit 2 for invalid --codes with --dry-run, got err=%v code=%d", err, ExitCode(err))
	}

	// JSON output deduplicates by hex and annotates meanings.
	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"emergencies", "--codes", "7700,7600", "--json", "--no-cache", "--no-learn"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("emergencies failed: %v", err)
	}
	var hits []emergencyHit
	if err := json.Unmarshal(out.Bytes(), &hits); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if len(hits) != 2 {
		t.Fatalf("got %d hits, want 2 deduplicated hits: %+v", len(hits), hits)
	}
	if hits[0].Squawk != "7600" || hits[0].Meaning != "radio failure" || hits[1].Squawk != "7700" || hits[1].Meaning != "general emergency" {
		t.Fatalf("unexpected hits ordering/meanings: %+v", hits)
	}
}
