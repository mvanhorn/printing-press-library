// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/chembl/internal/cliutil/testenv"
)

// TestNovelTargetDrugsHelpWires smoke-tests that the target drugs command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelTargetDrugsHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"target", "drugs", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("target drugs --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "drugs"} {
		if !strings.Contains(help, want) {
			t.Fatalf("target drugs --help missing %q in output:\n%s", want, help)
		}
	}
}

// serveTargetDrugsBatchFailure serves 55 mechanisms whose second molecule batch
// fails: 2 drugs at phase 4, 48 at phase 2 and 5 with no phase to check. It
// returns the order_by values the /mechanism request sent.
func serveTargetDrugsBatchFailure(t *testing.T) *[]string {
	t.Helper()
	mechOrderBy := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/mechanism":
			*mechOrderBy = append([]string(nil), r.URL.Query()["order_by"]...)
			// 55 distinct parent drugs forces 2 molecule-detail batches (50 + 5).
			mechs := make([]map[string]any, 0, 55)
			for i := 1; i <= 55; i++ {
				id := fmt.Sprintf("CHEMBL%04d", 1000+i)
				mechs = append(mechs, map[string]any{
					"molecule_chembl_id":        id,
					"parent_molecule_chembl_id": id,
					"action_type":               "INHIBITOR",
					"mechanism_of_action":       "EGFR inhibitor",
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"mechanisms": mechs,
				"page_meta":  map[string]any{"limit": 1000, "offset": 0, "total_count": len(mechs)},
			})
		case strings.HasPrefix(r.URL.Path, "/molecule/set/"):
			if strings.Contains(r.URL.Path, "CHEMBL1051") {
				http.Error(w, "batch 2 failed", http.StatusBadRequest)
				return
			}
			ids := strings.Split(strings.TrimPrefix(r.URL.Path, "/molecule/set/"), ";")
			mols := make([]map[string]any, 0, len(ids))
			for idx, id := range ids {
				phase := "2.0"
				approval := ""
				if idx < 2 {
					phase = "4.0"
					approval = "2003"
				}
				mols = append(mols, map[string]any{
					"molecule_chembl_id": id,
					"pref_name":          "DRUG_" + id,
					"max_phase":          phase,
					"first_approval":     approval,
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"molecules": mols,
				"page_meta": map[string]any{"limit": 50, "offset": 0, "total_count": len(mols)},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("CHEMBL_BASE_URL", srv.URL)
	return mechOrderBy
}

func TestTargetDrugsMinPhaseFiltersKnownAndSeparatesUnverifiedOnBatchFailure(t *testing.T) {
	testenv.Isolate(t)

	sent := serveTargetDrugsBatchFailure(t)

	cmd := RootCmd()
	cmd.SetArgs([]string{"target", "drugs", "CHEMBL203", "--min-phase", "4", "--json", "--no-cache"})
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("target drugs failed: %v\nstderr: %s", err, stderr.String())
	}

	mechOrderBy := *sent
	if len(mechOrderBy) != 1 || mechOrderBy[0] != "mec_id" {
		t.Fatalf("expected /mechanism order_by=[mec_id], got %v", mechOrderBy)
	}

	var view targetDrugsView
	if err := json.Unmarshal(stdout.Bytes(), &view); err != nil {
		t.Fatalf("unmarshal target drugs JSON: %v\nbody: %s", err, stdout.String())
	}
	if len(view.Drugs) != 2 {
		t.Fatalf("want exactly 2 verified phase>=4 drugs (no phase-2 or unverified leakage), got %d: %+v", len(view.Drugs), view.Drugs)
	}
	for _, d := range view.Drugs {
		if d.MaxPhase == nil || *d.MaxPhase < 4 {
			t.Fatalf("drug below phase 4 leaked into drugs: %+v", d)
		}
	}
	if len(view.UnverifiedDrugs) != 5 {
		t.Fatalf("want 5 unverified drugs from failed batch 2, got %d: %+v", len(view.UnverifiedDrugs), view.UnverifiedDrugs)
	}
	if !view.Partial {
		t.Fatalf("expected partial=true on failed molecule-detail batch")
	}
	if len(view.FetchFailures) == 0 {
		t.Fatalf("expected fetch_failures to record batch failure")
	}
	if !strings.Contains(view.Note, "unverified_drugs") {
		t.Fatalf("expected note to explain unverified_drugs, got %q", view.Note)
	}
}

// Row output picks the only nonempty collection, so with no drug at the
// requested phase it used to print the unchecked ones as the result.
func TestTargetDrugsRowOutputNeverPrintsUnverifiedDrugs(t *testing.T) {
	for _, tc := range []struct {
		minPhase string
		args     []string
		want     int
	}{
		{"4", []string{"--csv"}, 2},
		{"5", []string{"--csv"}, 0},
		{"5", []string{"--plain"}, 0},
		{"5", []string{"--quiet"}, 0},
		{"5", []string{"--csv", "--select", "drugs.molecule_chembl_id"}, 0},
	} {
		t.Run(tc.minPhase+strings.Join(tc.args, " "), func(t *testing.T) {
			testenv.Isolate(t)
			serveTargetDrugsBatchFailure(t)
			cmd := RootCmd()
			cmd.SetArgs(append([]string{"target", "drugs", "CHEMBL203", "--min-phase", tc.minPhase, "--no-cache"}, tc.args...))
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			if err := cmd.Execute(); err != nil {
				t.Fatalf("target drugs failed: %v\nstderr: %s", err, stderr.String())
			}
			rows := 0
			for _, line := range strings.Split(stdout.String(), "\n") {
				if strings.Contains(line, "CHEMBL1") {
					rows++
				}
			}
			if rows != tc.want || strings.Contains(stdout.String(), "CHEMBL105") {
				t.Fatalf("want %d checked drugs and no unchecked ones, got:\n%s", tc.want, stdout.String())
			}
			if !strings.Contains(stderr.String(), "5 drug(s) could not be checked") {
				t.Fatalf("stderr does not say 5 drugs went unchecked: %s", stderr.String())
			}
		})
	}
}

func TestTargetDrugsRejectsNegativeMinPhase(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"target", "drugs", "CHEMBL203", "--min-phase", "-1", "--dry-run"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err == nil {
		t.Fatalf("expected error for negative --min-phase")
	}
}
