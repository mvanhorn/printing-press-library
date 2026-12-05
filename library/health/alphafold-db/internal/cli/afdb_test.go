// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestComputeSegments(t *testing.T) {
	rc := residueConfidence{
		ResidueNumber:   []int{1, 2, 3, 4, 5, 6, 7, 8},
		ConfidenceScore: []float64{40, 45, 90, 91, 60, 92, 93, 30},
	}
	low, keep := computeSegments(rc, 70, 1)
	wantLow := [][2]int{{1, 2}, {5, 5}, {8, 8}}
	if len(low) != len(wantLow) {
		t.Fatalf("low segments = %+v, want %v", low, wantLow)
	}
	for i, w := range wantLow {
		if low[i].Start != w[0] || low[i].End != w[1] {
			t.Fatalf("low[%d] = %d-%d, want %d-%d", i, low[i].Start, low[i].End, w[0], w[1])
		}
	}
	if low[0].MeanPLDDT != 42.5 || low[0].MinPLDDT != 40 {
		t.Fatalf("low[0] stats = %+v", low[0])
	}
	if len(keep) != 2 || keep[0].Start != 3 || keep[0].End != 4 || keep[1].Start != 6 || keep[1].End != 7 {
		t.Fatalf("keep = %+v", keep)
	}

	// --min-length 2 absorbs the single-residue dips at 5 and 8.
	low, keep = computeSegments(rc, 70, 2)
	if len(low) != 1 || low[0].Start != 1 || low[0].End != 2 {
		t.Fatalf("min-length low = %+v", low)
	}
	if len(keep) != 1 || keep[0].Start != 3 || keep[0].End != 8 {
		t.Fatalf("min-length keep = %+v", keep)
	}

	// All residues confident: no low segments, and the slice is non-nil for JSON [].
	low, _ = computeSegments(residueConfidence{ResidueNumber: []int{1, 2}, ConfidenceScore: []float64{95, 96}}, 70, 1)
	if low == nil || len(low) != 0 {
		t.Fatalf("expected empty non-nil low, got %#v", low)
	}
}

func TestFormatSelection(t *testing.T) {
	segs := []confidenceSegment{{Start: 3, End: 4}, {Start: 7, End: 7}}
	cases := map[string]string{
		"ranges":   "3-4,7",
		"pymol":    "select confident, polymer and resi 3-4+7",
		"chimerax": "select :3-4,7",
	}
	for mode, want := range cases {
		if got := formatSelection(segs, mode); got != want {
			t.Errorf("formatSelection(%s) = %q, want %q", mode, got, want)
		}
	}
	if got := formatSelection(nil, "pymol"); got != "" {
		t.Errorf("empty selection = %q", got)
	}
}

func TestParseAlphaMissenseCSVAndHotspots(t *testing.T) {
	csv := []byte("protein_variant,am_pathogenicity,am_class\nM1A,0.2011,LBen\nM1C,0.40,Amb\nG2E,0.95,LPath\nG2A,0.85,LPath\nK3R,0.10,LBen\nbad,row,x\n")
	rows, err := parseAlphaMissenseCSV(csv)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("rows = %d, want 5 (malformed row skipped)", len(rows))
	}
	if rows[2].Variant != "G2E" || rows[2].Position != 2 || rows[2].Class != "likely_pathogenic" || rows[0].Class != "likely_benign" || rows[1].Class != "ambiguous" {
		t.Fatalf("parsed rows = %+v", rows)
	}
	scores := map[int]float64{1: 95, 2: 80, 3: 40}
	kept, scored, skipped := rankHotspots(rows, scores, 70, 10)
	if scored != 3 || skipped != 1 {
		t.Fatalf("scored=%d skipped=%d", scored, skipped)
	}
	if len(kept) != 2 || kept[0].Position != 2 || kept[0].PathogenicCount != 2 || kept[0].MeanPathogenicity != 0.9 {
		t.Fatalf("kept = %+v", kept)
	}
	// Negative: position 3 is below the pLDDT floor and must not appear.
	for _, k := range kept {
		if k.Position == 3 {
			t.Fatalf("low-confidence position leaked into hotspots: %+v", k)
		}
	}
	kept, _, _ = rankHotspots(rows, scores, 99, 10)
	if len(kept) != 0 {
		t.Fatalf("expected no hotspots above pLDDT 99, got %+v", kept)
	}
	if _, err := parseAlphaMissenseCSV([]byte("a,b\n1,2\n")); err == nil {
		t.Fatal("expected header error")
	}
}

func TestClassifyVersion(t *testing.T) {
	iv := func(v int) *int { return &v }
	all := []int{1, 2, 3, 4, 5, 6}
	cases := []struct {
		pin, latest *int
		want        string
	}{
		{nil, iv(6), "current"},
		{iv(6), iv(6), "current"},
		{iv(4), iv(6), "behind"},
		{iv(7), iv(6), "pin_ahead"},
		{iv(4), nil, "unknown"},
	}
	for _, c := range cases {
		if got := classifyVersion(c.pin, c.latest, all); got != c.want {
			t.Errorf("classifyVersion(%v,%v) = %s, want %s", c.pin, c.latest, got, c.want)
		}
	}
	if got := classifyVersion(iv(3), iv(6), []int{4, 5, 6}); got != "pin_unpublished" {
		t.Errorf("unpublished pin = %s", got)
	}
	if got := versionedCifName("AF-P00520-F1", 4); got != "AF-P00520-F1-model_v4.cif" {
		t.Errorf("versionedCifName = %s", got)
	}
}

func TestPAEBlockStats(t *testing.T) {
	m := [][]float64{
		{0, 2, 20, 22},
		{2, 0, 24, 26},
		{20, 24, 0, 3},
		{22, 26, 3, 0},
	}
	ab := paeBlockStats(m, "a_to_b", residueRange{1, 2}, residueRange{3, 4})
	if ab.Pairs != 4 || ab.Mean != 23 || ab.Max != 26 || ab.Median != 23 {
		t.Fatalf("a_to_b = %+v", ab)
	}
	within := paeBlockStats(m, "within_a", residueRange{1, 2}, residueRange{1, 2})
	if within.Pairs != 2 || within.Mean != 2 {
		t.Fatalf("within_a = %+v (diagonal must be skipped)", within)
	}
	if v, _ := paeVerdict(23); v != "low" {
		t.Fatalf("verdict for 23 = %s", v)
	}
	if v, _ := paeVerdict(3); v != "confident" {
		t.Fatalf("verdict for 3 = %s", v)
	}
	if _, err := parsePAE([]byte(`[{"predicted_aligned_error":[[0,1],[1,0]],"max_predicted_aligned_error":31.75}]`)); err != nil {
		t.Fatal(err)
	}
	if _, err := parsePAE([]byte(`{}`)); err == nil {
		t.Fatal("expected error for empty PAE")
	}
}

func TestParseResidueRange(t *testing.T) {
	r, err := parseResidueRange("10-20")
	if err != nil || r != (residueRange{10, 20}) {
		t.Fatalf("got %+v %v", r, err)
	}
	for _, bad := range []string{"20-10", "0-5", "abc", "5"} {
		if _, err := parseResidueRange(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestReadAccessionList(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "list.txt")
	content := "# my genes\nP00520\n>sp|Q5VSL9|STRP1_HUMAN Striatin-interacting protein 1\nMEPAVGGPGPLIVNNK\nP00520\n"
	if err := os.WriteFile(f, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readAccessionList([]string{"p04637,P00520"}, f, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"P04637", "P00520", "Q5VSL9"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCanonicalPredictionAndBand(t *testing.T) {
	preds := []afPrediction{{ModelEntityID: "AF-Q5VSL9-2-F1"}, {ModelEntityID: "AF-Q5VSL9-F1"}}
	p, ok := canonicalPrediction(preds, "q5vsl9")
	if !ok || p.ModelEntityID != "AF-Q5VSL9-F1" {
		t.Fatalf("canonical = %+v", p)
	}
	p, _ = canonicalPrediction(preds, "AF-Q5VSL9-2-F1")
	if p.ModelEntityID != "AF-Q5VSL9-2-F1" {
		t.Fatalf("exact model match = %+v", p)
	}
	if _, err := selectModel(preds, "Q5VSL9", "AF-NOPE-F1"); err == nil {
		t.Fatal("expected not-found for unknown --model")
	}
	if plddtBand(nil) != "unknown" {
		t.Fatal("nil pLDDT must stay unknown, not zero")
	}
	zero := 0.0
	if plddtBand(&zero) != "very_low" {
		t.Fatal("zero pLDDT is very_low")
	}
	if _, err := normalizeQualifier("P0052 0"); err == nil {
		t.Fatal("expected invalid qualifier error")
	}
}

func TestReviewFixes(t *testing.T) {
	// bare FASTA header must not panic
	got, err := readAccessionList([]string{">", "> ", "P00519"}, "", nil)
	if err != nil || len(got) != 1 || got[0] != "P00519" {
		t.Fatalf("bare header: %v %v", got, err)
	}
	// strict file tokens skip gene symbols
	dir := t.TempDir()
	f := dir + "/ids.csv"
	if err := os.WriteFile(f, []byte("P00520,ABL1\nQ5VSL9-2\tTP53\n>\nAF-P69905-F1\n\"P00519\",\"ABL1\"\n\"P04637\"\t\"TP53, tumor protein\"\n\"P68871\"\n\"P69905\",\"HBA1\tglobin\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = readAccessionList(nil, f, nil)
	if err != nil || strings.Join(got, ",") != "P00520,Q5VSL9-2,AF-P69905-F1,P00519,P04637,P68871,P69905" {
		t.Fatalf("csv tokens: %v %v", got, err)
	}
	// download names drop query strings and reject odd names
	if n, err := safeFileName("https://alphafold.ebi.ac.uk/files/AF-P00520-F1-model_v6.cif?x=1"); err != nil || n != "AF-P00520-F1-model_v6.cif" {
		t.Fatalf("safeFileName: %q %v", n, err)
	}
	if _, err := safeFileName("https://alphafold.ebi.ac.uk/files/"); err == nil {
		t.Fatal("expected error for empty name")
	}
	// file URLs follow the configured origin and reject other hosts
	if u, err := resolveFileURL("https://alphafold.ebi.ac.uk/files/x.json", "http://127.0.0.1:9999/api"); err != nil || u != "http://127.0.0.1:9999/files/x.json" {
		t.Fatalf("resolveFileURL: %q %v", u, err)
	}
	if _, err := resolveFileURL("https://evil.example/files/x.json", "https://alphafold.ebi.ac.uk/api"); err == nil {
		t.Fatal("expected refusal for foreign host")
	}
	// zero off-diagonal pairs
	m := [][]float64{{0, 1}, {1, 0}}
	r := residueRange{Start: 1, End: 1}
	if b := paeBlockStats(m, "x", r, r); b.Pairs != 0 {
		t.Fatalf("expected zero pairs, got %d", b.Pairs)
	}
}

func TestSplitAccessionLine(t *testing.T) {
	cases := []struct {
		name, line string
		want       []string
	}{
		{"plain", "P00519", []string{"P00519"}},
		{"single quoted column", `"P00519"`, []string{"P00519"}},
		{"whitespace list", "P00519  Q5VSL9", []string{"P00519", "Q5VSL9"}},
		{"csv", "P00520,ABL1", []string{"P00520", "ABL1"}},
		{"quoted csv", `"P00519","ABL1"`, []string{"P00519", "ABL1"}},
		{"tsv", "Q5VSL9-2\tTP53", []string{"Q5VSL9-2", "TP53"}},
		{"quoted tsv cell with comma", "\"P04637\"\t\"TP53, tumor protein\"", []string{"P04637", "TP53,", "tumor", "protein"}},
		{"tab inside quoted csv cell", "\"P00519\",\"ABL1\tkinase\"", []string{"P00519", "ABL1", "kinase"}},
		{"comma inside quoted csv cell", `"P00519","ABL1, kinase"`, []string{"P00519", "ABL1,", "kinase"}},
		{"single quotes", "'P00519'", []string{"P00519"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := splitAccessionLine(tc.line); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("splitAccessionLine(%q) = %q, want %q", tc.line, got, tc.want)
			}
		})
	}
}
