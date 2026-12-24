// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestRollupMoleculeTargets(t *testing.T) {
	rows := []map[string]any{
		{"target_chembl_id": "T1", "target_pref_name": "One", "pchembl_value": "7.0", "standard_type": "IC50"},
		{"target_chembl_id": "T1", "target_pref_name": "One", "pchembl_value": "9.0", "standard_type": "Ki"},
		{"target_chembl_id": "T1", "pchembl_value": "8.0", "standard_type": "IC50"},
		{"target_chembl_id": "T2", "target_pref_name": "Two", "pchembl_value": 6.5, "standard_type": "IC50"},
		{"target_chembl_id": "T3", "pchembl_value": nil},
		{"target_chembl_id": "T4", "pchembl_value": "5.0"},
	}
	got := rollupMoleculeTargets(rows, 6)
	if len(got) != 2 {
		t.Fatalf("want 2 targets (T3 has no pChEMBL, T4 below min), got %d: %+v", len(got), got)
	}
	if got[0].TargetChEMBLID != "T1" || got[0].BestPChEMBL != 9 || got[0].MedianPChEMBL != 8 || got[0].Measurements != 3 {
		t.Fatalf("bad T1 rollup: %+v", got[0])
	}
	if len(got[0].StandardTypes) != 2 || got[0].StandardTypes[0] != "IC50" {
		t.Fatalf("bad types: %v", got[0].StandardTypes)
	}
	if got[1].TargetChEMBLID != "T2" || got[1].BestPChEMBL != 6.5 {
		t.Fatalf("bad T2 rollup: %+v", got[1])
	}
	if empty := rollupMoleculeTargets(nil, 0); len(empty) != 0 || empty == nil {
		t.Fatalf("empty input should give empty non-nil slice, got %#v", empty)
	}
}

func TestBestLigands(t *testing.T) {
	rows := []map[string]any{
		{"molecule_chembl_id": "M1", "molecule_pref_name": "A", "pchembl_value": "8.1", "standard_type": "IC50"},
		{"molecule_chembl_id": "M1", "pchembl_value": "9.4", "standard_type": "Ki"},
		{"molecule_chembl_id": "M2", "pchembl_value": "9.4", "standard_type": "IC50"},
		{"molecule_chembl_id": "M3", "pchembl_value": "7"},
		{"molecule_chembl_id": "", "pchembl_value": "10"},
	}
	got := bestLigands(rows)
	if len(got) != 3 {
		t.Fatalf("want 3 molecules, got %d", len(got))
	}
	if got[0].MoleculeChEMBLID != "M1" || got[0].BestPChEMBL != 9.4 || got[0].Measurements != 2 || got[0].Name != "A" {
		t.Fatalf("tie on 9.4 should sort by ID with M1 first and keep its name: %+v", got[0])
	}
	if got[2].MoleculeChEMBLID != "M3" {
		t.Fatalf("least potent last, got %+v", got[2])
	}
}

func TestCollapseIndications(t *testing.T) {
	rows := []map[string]any{
		{"parent_molecule_chembl_id": "D1", "efo_term": "hypertension", "max_phase_for_ind": "4.0"},
		{"parent_molecule_chembl_id": "D1", "efo_term": "ocular hypertension", "max_phase_for_ind": "2.0"},
		{"molecule_chembl_id": "D2", "efo_term": "hypertension", "max_phase_for_ind": "3.0"},
	}
	got := collapseIndications(rows, "efo_term")
	if len(got) != 2 || got[0].ParentChEMBLID != "D1" || got[0].MaxPhaseForInd != 4 || len(got[0].Indications) != 2 {
		t.Fatalf("bad collapse: %+v", got)
	}
	if got[1].ParentChEMBLID != "D2" || got[1].MaxPhaseForInd != 3 {
		t.Fatalf("molecule_chembl_id fallback failed: %+v", got[1])
	}
}

func TestAssessDruglike(t *testing.T) {
	aspirin := map[string]any{"mw_freebase": "180.16", "alogp": "1.31", "hbd": 1.0, "hba": 3.0, "rtb": 2.0, "psa": "63.60", "qed_weighted": "0.55", "num_ro5_violations": 0.0}
	r := assessDruglike("CHEMBL25", "ASPIRIN", aspirin)
	if r.LipinskiPass == nil || !*r.LipinskiPass || r.LipinskiFails != 0 || r.VeberPass == nil || !*r.VeberPass || len(r.Checks) != 6 || r.LipinskiVerdict != "pass" {
		t.Fatalf("aspirin should pass everything: %+v", r)
	}
	heavy := map[string]any{"mw_freebase": "720", "alogp": "6.2", "hbd": 2.0, "hba": 8.0, "rtb": 14.0, "psa": "90"}
	r = assessDruglike("X", "", heavy)
	if r.LipinskiPass == nil || *r.LipinskiPass || r.LipinskiFails != 2 || r.VeberPass == nil || *r.VeberPass {
		t.Fatalf("two Lipinski violations and too many rotatable bonds should fail: %+v", r)
	}
	r = assessDruglike("BIO", "", nil)
	if r.Note == "" || len(r.Checks) != 0 || r.LipinskiPass != nil || r.VeberPass != nil {
		t.Fatalf("missing properties should produce a note and no verdict: %+v", r)
	}
	// Only MW known: nothing may be reported as a pass.
	r = assessDruglike("PARTIAL", "", map[string]any{"mw_freebase": "300", "alogp": nil})
	if r.LipinskiPass != nil || r.VeberPass != nil || r.LipinskiVerdict != "unknown" || r.VeberVerdict != "unknown" || len(r.MissingInputs) != 5 {
		t.Fatalf("partial properties must give unknown verdicts: %+v", r)
	}
	// Two known Lipinski violations decide the verdict even with gaps; a known
	// Veber failure decides Veber.
	r = assessDruglike("DECIDED", "", map[string]any{"mw_freebase": "800", "alogp": "7", "rtb": 15.0})
	if r.LipinskiVerdict != "fail" || r.VeberVerdict != "fail" || r.LipinskiPass == nil || *r.LipinskiPass {
		t.Fatalf("known failures should decide verdicts despite gaps: %+v", r)
	}
}

func TestClassifyResolveInput(t *testing.T) {
	cases := map[string]string{
		"CHEMBL25":                    "chembl_id",
		"chembl941":                   "chembl_id",
		"BSYNRYMUTXBXSQ-UHFFFAOYSA-N": "inchi_key",
		"P00533":                      "uniprot_accession",
		"aspirin":                     "text",
		"EGFR":                        "text",
	}
	for in, want := range cases {
		if got := classifyResolveInput(in); got != want {
			t.Errorf("classifyResolveInput(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSortTargetDrugs(t *testing.T) {
	rows := []targetDrugRow{
		{ParentChEMBLID: "D"},
		{ParentChEMBLID: "C", MaxPhase: optNum("2.0")},
		{ParentChEMBLID: "B", MaxPhase: optNum("4.0"), FirstApproval: "2004"},
		{ParentChEMBLID: "A", MaxPhase: optNum(4.0), FirstApproval: "2003"},
	}
	sortTargetDrugs(rows)
	if rows[0].ParentChEMBLID != "A" || rows[1].ParentChEMBLID != "B" || rows[2].ParentChEMBLID != "C" || rows[3].ParentChEMBLID != "D" {
		t.Fatalf("want phase desc then approval asc, got %+v", rows)
	}
}

func TestRollupRanksByMedianNotOutlier(t *testing.T) {
	rows := []map[string]any{
		{"target_chembl_id": "OUTLIER", "pchembl_value": "9.5"},
		{"target_chembl_id": "SOLID", "pchembl_value": "8.0"},
		{"target_chembl_id": "SOLID", "pchembl_value": "8.2"},
		{"target_chembl_id": "SOLID", "pchembl_value": "7.9"},
		{"target_chembl_id": "NOISY", "pchembl_value": "9.6"},
		{"target_chembl_id": "NOISY", "pchembl_value": "5.0"},
		{"target_chembl_id": "NOISY", "pchembl_value": "5.2"},
	}
	got := rollupMoleculeTargets(rows, 0)
	if got[0].TargetChEMBLID != "SOLID" || got[1].TargetChEMBLID != "NOISY" || got[2].TargetChEMBLID != "OUTLIER" {
		t.Fatalf("want replicated SOLID(median 8.0), NOISY(5.2), then single-measurement OUTLIER; got %+v", got)
	}
}

func TestIsProteinTargetType(t *testing.T) {
	for typ, want := range map[string]bool{"SINGLE PROTEIN": true, "PROTEIN COMPLEX": true, "PROTEIN FAMILY": true, "SELECTIVITY GROUP": true, "CELL-LINE": false, "ORGANISM": false, "TISSUE": false, "": false} {
		if got := isProteinTargetType(typ); got != want {
			t.Errorf("isProteinTargetType(%q) = %v, want %v", typ, got, want)
		}
	}
}

func TestNewTargetScanMetaMarksCappedScansPartial(t *testing.T) {
	if m := newTargetScanMeta(2000, 4878); !m.Partial || m.Note == "" || m.ScannedActivities != 2000 || m.TotalActivities != 4878 {
		t.Fatalf("capped scan should be partial with counts: %+v", m)
	}
	if m := newTargetScanMeta(120, 120); m.Partial || m.Note != "" {
		t.Fatalf("complete scan should not be partial: %+v", m)
	}
}
