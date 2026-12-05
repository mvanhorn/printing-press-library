// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"math"
	"strings"
	"testing"
)

func feat(label, typ string, score float64) banFeature {
	var f banFeature
	f.Properties.Label = label
	f.Properties.Type = typ
	f.Properties.Score = score
	return f
}

func TestComputeVerdict(t *testing.T) {
	cases := []struct {
		name     string
		features []banFeature
		want     string
		wantType string
		verdict  string
	}{
		{"none", nil, "", "", "not_found"},
		{"ok", []banFeature{feat("a", "housenumber", 0.95), feat("b", "street", 0.5)}, "housenumber", "", "ok"},
		{"low", []banFeature{feat("a", "housenumber", 0.5)}, "", "", "low_score"},
		{"ambiguous", []banFeature{feat("a", "street", 0.97), feat("b", "street", 0.969)}, "", "", "ambiguous"},
		{"imprecise", []banFeature{feat("a", "street", 0.95)}, "housenumber", "", "imprecise"},
	}
	for _, tc := range cases {
		got, reasons, _ := computeVerdict(tc.features, 0.7, 0.1, tc.want)
		if got != tc.verdict {
			t.Errorf("%s: verdict = %s, want %s (reasons %v)", tc.name, got, tc.verdict, reasons)
		}
		if got != "ok" && len(reasons) == 0 {
			t.Errorf("%s: non-ok verdict without reasons", tc.name)
		}
	}
}

func TestHaversineMeters(t *testing.T) {
	if d := haversineMeters(48.8507, 2.3086, 48.8507, 2.3086); d != 0 {
		t.Fatalf("same point distance = %v", d)
	}
	// Paris (Notre-Dame) to Orléans cathedral is about 111 km.
	d := haversineMeters(48.8530, 2.3499, 47.9019, 1.9097)
	if math.Abs(d-111000) > 3000 {
		t.Fatalf("Paris-Orleans distance = %.0f m, want ~111 km", d)
	}
}

func TestSplitListAndNormalize(t *testing.T) {
	if got := splitList("adresse, ville ,"); len(got) != 2 || got[1] != "ville" {
		t.Fatalf("splitList comma = %v", got)
	}
	if got := splitList(`["a","b"]`); len(got) != 2 || got[0] != "a" {
		t.Fatalf("splitList json = %v", got)
	}
	if got := normalizeListFlag("adresse,ville"); got != `["adresse","ville"]` {
		t.Fatalf("normalizeListFlag = %s", got)
	}
	if got := normalizeListFlag("  "); got != "[]" {
		t.Fatalf("normalizeListFlag empty = %q", got)
	}
}

const geocodedFixture = `adresse,cp,result_score,result_score_next,result_label,result_type,result_postcode,result_status,result_banId
8 boulevard du Port,44380,0.95,0.48,8 Boulevard du Port 44380 Pornichet,housenumber,44380,ok,id-1
8 bd du port,44380,0.67,0.59,8 Boulevard du Port 44380 Pornichet,housenumber,44380,ok,id-1
rue de la gare,,0.977,0.976,Rue de la Gare 45000 Orléans,street,45000,ok,id-2
12 rue du stade,75001,0.9,0.4,Rue du Stade 69001 Lyon,street,69001,ok,id-3
3 rue haute,13001,0.9,0.4,Rue Haute 13001 Marseille,street,13001,ok,id-4
x,,,,,,,not-found,
`

func TestClassifyTriageRow(t *testing.T) {
	tbl, err := readCSVTable(strings.NewReader(geocodedFixture))
	if err != nil {
		t.Fatal(err)
	}
	rules := triageRules{MinScore: 0.7, MinGap: 0.1, PostcodeColumn: "cp", AddressColumn: "adresse"}
	want := []string{"ok", "low", "ambiguous", "postcode_mismatch", "street_fallback", "not_found"}
	for i, row := range tbl.Rows {
		got, reasons := classifyTriageRow(tbl, row, rules)
		if got != want[i] {
			t.Errorf("row %d: bucket = %s, want %s (reasons %v)", i, got, want[i], reasons)
		}
	}
}

func TestGroupDuplicates(t *testing.T) {
	tbl, err := readCSVTable(strings.NewReader(geocodedFixture))
	if err != nil {
		t.Fatal(err)
	}
	groups, above := groupDuplicates(tbl, []string{"adresse", "cp"}, 0.5)
	if len(groups) != 1 || groups[0].BanID != "id-1" || groups[0].Count != 2 {
		t.Fatalf("groups = %+v", groups)
	}
	if above != 5 {
		t.Fatalf("above = %d, want 5", above)
	}
	if groups[0].Members[1].Fields["adresse"] != "8 bd du port" {
		t.Fatalf("member input not carried: %+v", groups[0].Members[1])
	}
	if g, _ := groupDuplicates(tbl, []string{"adresse"}, 0.9); len(g) != 0 {
		t.Fatalf("score floor not applied: %+v", g)
	}
}
