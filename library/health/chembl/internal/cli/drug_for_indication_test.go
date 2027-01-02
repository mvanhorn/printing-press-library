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

	"github.com/mvanhorn/printing-press-library/library/health/chembl/internal/cliutil/testenv"
)

// TestNovelDrugForIndicationHelpWires smoke-tests that the drug for-indication command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelDrugForIndicationHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"drug", "for-indication", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("drug for-indication --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "for-indication"} {
		if !strings.Contains(help, want) {
			t.Fatalf("drug for-indication --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestDrugForIndicationSendsMechanismTieBreakerAndRejectsNegativeMinPhase(t *testing.T) {
	testenv.Isolate(t)

	var mechOrderBy []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/drug_indication":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"drug_indications": []map[string]any{
					{"parent_molecule_chembl_id": "CHEMBL25", "efo_term": "hypertension", "max_phase_for_ind": "4.0"},
				},
				"page_meta": map[string]any{"limit": 1000, "offset": 0, "total_count": 1},
			})
		case strings.HasPrefix(r.URL.Path, "/molecule/set/"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"molecules": []map[string]any{{"molecule_chembl_id": "CHEMBL25", "pref_name": "ASPIRIN"}},
				"page_meta": map[string]any{"limit": 50, "offset": 0, "total_count": 1},
			})
		case r.URL.Path == "/mechanism":
			mechOrderBy = append([]string(nil), r.URL.Query()["order_by"]...)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"mechanisms": []map[string]any{
					{"parent_molecule_chembl_id": "CHEMBL25", "mechanism_of_action": "COX inhibitor", "action_type": "INHIBITOR"},
				},
				"page_meta": map[string]any{"limit": 1000, "offset": 0, "total_count": 1},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("CHEMBL_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"drug", "for-indication", "hypertension", "--min-phase", "4", "--json", "--no-cache"})
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("drug for-indication failed: %v\nstderr: %s", err, stderr.String())
	}
	if len(mechOrderBy) != 1 || mechOrderBy[0] != "mec_id" {
		t.Fatalf("expected /mechanism order_by=[mec_id], got %v", mechOrderBy)
	}

	negCmd := RootCmd()
	negCmd.SetArgs([]string{"drug", "for-indication", "hypertension", "--min-phase", "-1", "--dry-run"})
	var negOut bytes.Buffer
	negCmd.SetOut(&negOut)
	negCmd.SetErr(&negOut)
	if err := negCmd.Execute(); err == nil {
		t.Fatalf("expected error for negative --min-phase")
	}
}
