// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
)

func fp(v float64) *float64 { return &v }

func fact(spatial string, year int, dim1 string, v float64) ghoFact {
	f := ghoFact{SpatialDimType: "COUNTRY", SpatialDim: spatial, ParentLocationCode: "EUR", TimeDim: year, Dim1: dim1, NumericValue: fp(v)}
	if dim1 != "" {
		f.Dim1Type = "SEX"
	}
	return f
}

func TestODataHelpers(t *testing.T) {
	if got := odataAnyEq("SpatialDim", []string{"USA", "GBR"}); got != "(SpatialDim eq 'USA' or SpatialDim eq 'GBR')" {
		t.Fatalf("odataAnyEq = %q", got)
	}
	if got := odataAnyEq("SpatialDim", []string{"USA"}); got != "SpatialDim eq 'USA'" {
		t.Fatalf("single odataAnyEq = %q", got)
	}
	if got := odataQuote("Cote d'Ivoire"); got != "'Cote d''Ivoire'" {
		t.Fatalf("odataQuote = %q", got)
	}
	if got := odataAnd("a eq 1", "", "b eq 2"); got != "a eq 1 and b eq 2" {
		t.Fatalf("odataAnd = %q", got)
	}
}

func TestValidateIndicatorCode(t *testing.T) {
	for _, ok := range []string{"WHOSIS_000001", "MDG_0000000007", "TB_e_inc_num"} {
		if err := validateIndicatorCode(ok); err != nil {
			t.Fatalf("%s rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "..", ".", "../Indicator", "A?$top=1", "a b"} {
		if err := validateIndicatorCode(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestNormalizeSex(t *testing.T) {
	cases := map[string]string{"both": "SEX_BTSX", "Male": "SEX_MLE", "female": "SEX_FMLE", "": ""}
	for in, want := range cases {
		got, err := normalizeSex(in)
		if err != nil || got != want {
			t.Fatalf("normalizeSex(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := normalizeSex("other"); err == nil {
		t.Fatal("expected error for unknown sex")
	}
}

func TestSelectSeriesPrefersBothSexes(t *testing.T) {
	rows := []ghoFact{fact("USA", 2020, "SEX_MLE", 75), fact("USA", 2020, "SEX_BTSX", 77), fact("USA", 2020, "SEX_FMLE", 80)}
	out, sel := selectSeries(rows, "")
	if len(out) != 1 || out[0].Dim1 != "SEX_BTSX" || sel.Series != "SEX_BTSX" {
		t.Fatalf("selectSeries = %+v %+v", out, sel)
	}
	out, sel = selectSeries(rows, "SEX_FMLE")
	if len(out) != 1 || *out[0].NumericValue != 80 || sel.Series != "SEX_FMLE" {
		t.Fatalf("explicit sex = %+v %+v", out, sel)
	}
	out, _ = selectSeries(nil, "")
	if len(out) != 0 {
		t.Fatalf("empty input should stay empty, got %v", out)
	}
}

func TestLatestPerSpatialAndRanking(t *testing.T) {
	rows := []ghoFact{fact("USA", 2019, "", 78), fact("USA", 2021, "", 76), fact("JPN", 2020, "", 84), fact("GBR", 2021, "", 80)}
	latest := latestPerSpatial(rows)
	if latest["USA"].TimeDim != 2021 || *latest["USA"].NumericValue != 76 {
		t.Fatalf("latest USA = %+v", latest["USA"])
	}
	top := buildRanking(latest, map[string]string{"JPN": "Japan"}, false, 2)
	if len(top) != 2 || top[0].Country != "JPN" || top[0].Name != "Japan" || top[1].Country != "GBR" {
		t.Fatalf("top ranking = %+v", top)
	}
	bottom := buildRanking(latest, nil, true, 1)
	if len(bottom) != 1 || bottom[0].Country != "USA" {
		t.Fatalf("bottom ranking = %+v", bottom)
	}
}

func TestBuildComparison(t *testing.T) {
	rows := []ghoFact{fact("USA", 2010, "", 78), fact("USA", 2020, "", 77), fact("GBR", 2010, "", 80), fact("GBR", 2020, "", 81)}
	summaries, table, missing := buildComparison(rows, []string{"USA", "GBR", "FRA"}, nil)
	if len(summaries) != 2 || *summaries[0].Change != -1 || *summaries[1].Change != 1 {
		t.Fatalf("summaries = %+v", summaries)
	}
	if len(table) != 2 || table[0]["year"] != 2010 {
		t.Fatalf("table = %+v", table)
	}
	if len(missing) != 1 || missing[0] != "FRA" {
		t.Fatalf("missing = %v", missing)
	}
}

func TestComputeMoversWithFallback(t *testing.T) {
	rows := []ghoFact{fact("A", 2010, "", 100), fact("A", 2020, "", 50), fact("B", 2011, "", 10), fact("B", 2020, "", 20), fact("C", 2015, "", 1)}
	out := computeMovers(rows, 2010, 2020, 2, false)
	if len(out) != 2 {
		t.Fatalf("expected A and B only, got %+v", out)
	}
	if out[0].Country != "A" || out[0].Change != -50 || out[0].Fallback {
		t.Fatalf("first mover = %+v", out[0])
	}
	if out[1].Country != "B" || !out[1].Fallback || out[1].FromYear != 2011 {
		t.Fatalf("second mover = %+v", out[1])
	}
	pct := computeMovers(rows, 2010, 2020, 2, true)
	if pct[0].Country != "B" {
		t.Fatalf("pct sort should put B (+100%%) first, got %+v", pct[0])
	}
}

func TestComputeSexGaps(t *testing.T) {
	rows := []ghoFact{
		fact("X", 2020, "SEX_MLE", 70), fact("X", 2020, "SEX_FMLE", 76),
		fact("X", 2021, "SEX_MLE", 71), // no female row in 2021
		fact("Y", 2020, "SEX_MLE", 60), fact("Y", 2020, "SEX_FMLE", 61),
		fact("Z", 2020, "SEX_BTSX", 65),
	}
	gaps, without := computeSexGaps(rows)
	if len(gaps) != 2 || gaps[0].Country != "X" || gaps[0].Gap != -6 || gaps[0].Year != 2020 {
		t.Fatalf("gaps = %+v", gaps)
	}
	if len(without) != 1 || without[0] != "Z" {
		t.Fatalf("without = %v", without)
	}
}

func TestMatchCountryName(t *testing.T) {
	names := map[string]string{"KEN": "Kenya", "IND": "India", "IDN": "Indonesia", "USA": "United States of America"}
	if got := matchCountryName(names, "kenya"); got != "KEN" {
		t.Fatalf("exact = %q", got)
	}
	if got := matchCountryName(names, "united states"); got != "USA" {
		t.Fatalf("substring = %q", got)
	}
	if got := matchCountryName(names, "ind"); got != "IND" {
		t.Fatalf("code match = %q", got)
	}
	if got := matchCountryName(names, "atlantis"); got != "" {
		t.Fatalf("unknown = %q", got)
	}
}

func TestDecodeODataRowsAndSummary(t *testing.T) {
	var rows []ghoFact
	raw := json.RawMessage(`{"value":[{"SpatialDimType":"COUNTRY","SpatialDim":"IND","TimeDim":2020,"Dim1Type":"SEX","Dim1":"SEX_BTSX","NumericValue":1,"Low":0.5,"High":1.5,"Date":"2026-01-01"}]}`)
	if err := decodeODataRows(raw, &rows); err != nil || len(rows) != 1 {
		t.Fatalf("decode = %v %v", rows, err)
	}
	sum := summarizeIndicator(rows, "IND")
	if sum.Rows != 1 || sum.RowsWithBounds != 1 || sum.FirstYear != 2020 || len(sum.Dimensions) != 1 || sum.CountryYears["SEX_BTSX"][0] != 2020 {
		t.Fatalf("summary = %+v", sum)
	}
}
