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

// TestNovelNotableHelpWires smoke-tests that the notable command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelNotableHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"notable", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("notable --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "notable"} {
		if !strings.Contains(help, want) {
			t.Fatalf("notable --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelNotableBehaviorAndValidationBeforeDryRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/point/38.9/-77/60" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ac":[
			{"hex":"a00001","flight":"PLAIN1","t":"B738","lat":38.91,"lon":-77.01},
			{"hex":"ae1234","flight":"RCH01 ","t":"C17","dbFlags":1,"lat":38.95,"lon":-77.05}
		],"total":2}`))
	}))
	defer srv.Close()

	testenv.Isolate(t)
	t.Setenv("ADSB_LOL_BASE_URL", srv.URL)

	for _, args := range [][]string{
		{"notable", "--lat", "95", "--lon", "0", "--dry-run", "--no-learn"},
		{"notable", "--lat", "38.9", "--dry-run", "--no-learn"},
		{"notable", "--lat", "38.9", "--lon=-77", "--radius", "0", "--dry-run", "--no-learn"},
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
	cmd.SetArgs([]string{"notable", "--lat", "38.9", "--lon=-77", "--radius", "60", "--types", "C17", "--json", "--no-cache", "--no-learn"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("notable failed: %v", err)
	}
	var rows []notableRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if len(rows) != 1 || rows[0].Hex != "ae1234" || len(rows[0].Reasons) != 2 {
		t.Fatalf("unexpected notable rows: %+v", rows)
	}
}
