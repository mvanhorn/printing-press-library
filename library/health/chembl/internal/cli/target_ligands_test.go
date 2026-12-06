// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/chembl/internal/cliutil/testenv"
)

// TestNovelTargetLigandsHelpWires smoke-tests that the target ligands command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelTargetLigandsHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"target", "ligands", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("target ligands --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "ligands"} {
		if !strings.Contains(help, want) {
			t.Fatalf("target ligands --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestTargetLigandsSendsActivityIDTieBreakerOrderBy(t *testing.T) {
	testenv.Isolate(t)

	var seenOrderBy [][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/activity":
			seenOrderBy = append(seenOrderBy, append([]string(nil), r.URL.Query()["order_by"]...))
			offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			// Page 1 returns 100 rows for only 2 molecules so chemblScanUntil fetches page 2 for --limit 3.
			var rows []map[string]any
			if offset == 0 {
				for i := 0; i < 100; i++ {
					mol := "CHEMBL1"
					if i >= 50 {
						mol = "CHEMBL2"
					}
					rows = append(rows, map[string]any{
						"molecule_chembl_id": mol,
						"molecule_pref_name": "MOL_" + mol,
						"pchembl_value":      "9.0",
						"standard_type":      "IC50",
					})
				}
			} else {
				rows = []map[string]any{
					{"molecule_chembl_id": "CHEMBL3", "molecule_pref_name": "MOL_3", "pchembl_value": "9.0", "standard_type": "Ki"},
					{"molecule_chembl_id": "CHEMBL4", "molecule_pref_name": "MOL_4", "pchembl_value": "8.5", "standard_type": "IC50"},
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"activities": rows,
				"page_meta":  map[string]any{"limit": 100, "offset": offset, "total_count": 102},
			})
		case strings.HasPrefix(r.URL.Path, "/molecule/set/"):
			ids := strings.Split(strings.TrimPrefix(r.URL.Path, "/molecule/set/"), ";")
			mols := make([]map[string]any, 0, len(ids))
			for _, id := range ids {
				mols = append(mols, map[string]any{"molecule_chembl_id": id, "pref_name": "NAME_" + id, "max_phase": "4.0"})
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
	defer srv.Close()
	t.Setenv("CHEMBL_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"target", "ligands", "CHEMBL203", "--min-pchembl", "8", "--limit", "3", "--json", "--no-cache"})
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("target ligands failed: %v\nstderr: %s", err, stderr.String())
	}

	wantOrder := []string{"-pchembl_value", "activity_id"}
	if len(seenOrderBy) != 2 {
		t.Fatalf("expected 2 activity pages, got %d (%v)", len(seenOrderBy), seenOrderBy)
	}
	for i, got := range seenOrderBy {
		if !reflect.DeepEqual(got, wantOrder) {
			t.Fatalf("page %d order_by = %v, want %v", i, got, wantOrder)
		}
	}

	var view targetLigandsView
	if err := json.Unmarshal(stdout.Bytes(), &view); err != nil {
		t.Fatalf("unmarshal target ligands JSON: %v", err)
	}
	if len(view.Ligands) != 3 || view.Ligands[2].MoleculeChEMBLID != "CHEMBL3" {
		t.Fatalf("unexpected ligands: %+v", view.Ligands)
	}
}
