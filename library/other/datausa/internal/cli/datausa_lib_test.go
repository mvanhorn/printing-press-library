// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestMatchScore(t *testing.T) {
	cases := []struct {
		q, caption string
		want       int
	}{
		{"Texas", "Texas", 3},
		{"seattle", "Seattle, WA", 2},
		{"Boise", "Boise City, ID", 2},
		{"Seattle", "Seattle-Tacoma-Bellevue, WA", 1},
	}
	for _, c := range cases {
		if got := matchScore(c.q, c.caption); got != c.want {
			t.Errorf("matchScore(%q,%q)=%d want %d", c.q, c.caption, got, c.want)
		}
	}
}

func TestLookupHeadline(t *testing.T) {
	for in, want := range map[string]string{"income": "median_household_income", "Home Value": "median_property_value", "pop": "population", "gini": "wage_gini"} {
		m, err := lookupHeadline(in)
		if err != nil || m.Key != want {
			t.Errorf("lookupHeadline(%q)=%q,%v want %q", in, m.Key, err, want)
		}
	}
	if _, err := lookupHeadline("crime"); err == nil {
		t.Error("expected error for unknown measure")
	}
}

func TestLookupGeoLevel(t *testing.T) {
	for in, want := range map[string]string{"city": "Place", "counties": "County", "metro": "MSA", "State": "State"} {
		l, err := lookupGeoLevel(in)
		if err != nil || l.Name != want {
			t.Errorf("lookupGeoLevel(%q)=%q,%v want %q", in, l.Name, err, want)
		}
	}
	if _, err := lookupGeoLevel("planet"); err == nil {
		t.Error("expected error for unknown level")
	}
}

func TestParseThreshold(t *testing.T) {
	f, err := parseThreshold("income>60000")
	if err != nil || f.Measure.Key != "median_household_income" || f.Op != ">" || f.Value != 60000 {
		t.Fatalf("parseThreshold: %+v %v", f, err)
	}
	if !f.keep(60001) || f.keep(60000) {
		t.Error("keep > boundary wrong")
	}
	g, err := parseThreshold("population>=100")
	if err != nil || g.Op != ">=" || !g.keep(100) {
		t.Errorf("parseThreshold >=: %+v %v", g, err)
	}
	for _, bad := range []string{"income", "income>abc", ">5"} {
		if _, err := parseThreshold(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestFormatNumber(t *testing.T) {
	for in, want := range map[float64]string{754195: "754,195", 100: "100", -1234567: "-1,234,567", 0.4902: "0.4902"} {
		if got := formatNumber(in); got != want {
			t.Errorf("formatNumber(%v)=%q want %q", in, got, want)
		}
	}
}

func TestTesseractPageMeta(t *testing.T) {
	meta := map[string]any{}
	tesseractPageMetaMap(tesseractPage{Limit: 3, Offset: 0, Total: 52}, 3, meta)
	if meta["has_more"] != true || meta["total"] != 52 || meta["next_limit"] != "3,3" {
		t.Fatalf("truncated meta wrong: %v", meta)
	}
	meta = map[string]any{}
	tesseractPageMetaMap(tesseractPage{Limit: 0, Offset: 0, Total: 1}, 1, meta)
	if meta["has_more"] != false || meta["next_limit"] != nil {
		t.Fatalf("complete meta wrong: %v", meta)
	}
	if _, _, ok := readTesseractPage([]byte(`[{"a":1}]`)); ok {
		t.Fatal("array body should have no page")
	}
	p, n, ok := readTesseractPage([]byte(`{"page":{"limit":2,"offset":4,"total":9},"data":[{},{}]}`))
	if !ok || p.Offset != 4 || n != 2 {
		t.Fatalf("readTesseractPage: %+v %d %v", p, n, ok)
	}
}
