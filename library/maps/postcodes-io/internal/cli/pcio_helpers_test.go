// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNormalizePostcode(t *testing.T) {
	cases := map[string]string{
		"sw1a2aa":    "SW1A 2AA",
		" SW1A 2AA ": "SW1A 2AA",
		"e1w  1uu":   "E1W 1UU",
		"m11ae":      "M1 1AE",
		"ab1":        "AB1",
	}
	for in, want := range cases {
		if got := normalizePostcode(in); got != want {
			t.Errorf("normalizePostcode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsWellFormedPostcode(t *testing.T) {
	good := []string{"SW1A 2AA", "sw1a2aa", "M1 1AE", "EH1 2NG", "B33 8TH", "CR2 6XH", "DN55 1PT"}
	bad := []string{"hello", "12345", "SW1A", "SW1A 2A", "1AA 2BB", ""}
	for _, p := range good {
		if !isWellFormedPostcode(p) {
			t.Errorf("expected %q to be well-formed", p)
		}
	}
	for _, p := range bad {
		if isWellFormedPostcode(p) {
			t.Errorf("expected %q to be malformed", p)
		}
	}
}

func TestHaversineKm(t *testing.T) {
	// SW1A 2AA -> EH1 2NG, coordinates from postcodes.io.
	got := haversineKm(51.503541, -0.12767, 55.948961, -3.190713)
	if math.Abs(got-533.9) > 1 {
		t.Fatalf("haversineKm London->Edinburgh = %.2f, want ~533.9", got)
	}
	if d := haversineKm(51.5, -0.1, 51.5, -0.1); d != 0 {
		t.Fatalf("same point distance = %v, want 0", d)
	}
}

func TestParseDistance(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		err  bool
	}{
		{"10km", 10, false},
		{"10", 10, false},
		{"1mi", kmPerMile, false},
		{"800m", 0.8, false},
		{"", 0, false},
		{"far", 0, true},
		{"-5km", 0, true},
	}
	for _, c := range cases {
		got, err := parseDistance(c.in)
		if (err != nil) != c.err {
			t.Errorf("parseDistance(%q) err = %v, want err %v", c.in, err, c.err)
			continue
		}
		if !c.err && math.Abs(got-c.want) > 1e-9 {
			t.Errorf("parseDistance(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestReadPostcodeList(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "in.csv")
	if err := os.WriteFile(csvPath, []byte("name,Postcode\nA,SW1A 2AA\nB,\nC,EH1 2NG\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readPostcodeList(csvPath, "postcode")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"SW1A 2AA", "EH1 2NG"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("csv list = %v, want %v", got, want)
	}

	txtPath := filepath.Join(dir, "in.txt")
	if err := os.WriteFile(txtPath, []byte("SW1A2AA\nM1 1AE\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = readPostcodeList(txtPath, "postcode")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"SW1A2AA", "M1 1AE"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("txt list = %v, want %v", got, want)
	}

	if _, err := readPostcodeList(csvPath, "zip"); err == nil {
		t.Fatal("expected error for missing column in multi-column CSV")
	}
}

func TestFieldString(t *testing.T) {
	rec := map[string]any{
		"postcode": "SW1A 2AA",
		"latitude": 51.503541,
		"codes":    map[string]any{"admin_district": "E09000033"},
		"region":   nil,
	}
	cases := map[string]string{
		"postcode":             "SW1A 2AA",
		"latitude":             "51.503541",
		"codes.admin_district": "E09000033",
		"region":               "",
		"missing.path":         "",
	}
	for path, want := range cases {
		if got := fieldString(rec, path); got != want {
			t.Errorf("fieldString(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestOutwardCode(t *testing.T) {
	cases := map[string]string{
		"SW1A 2A":  "SW1A",
		"sw1a":     "SW1A",
		"E1W 1UU":  "E1W",
		"M1":       "M1",
		"AB?XYZ":   "",
		"hello":    "",
		"ZZ99 9ZZ": "ZZ99",
	}
	for in, want := range cases {
		if got := outwardCode(in); got != want {
			t.Errorf("outwardCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReadPostcodeListBOMAndHeader(t *testing.T) {
	dir := t.TempDir()
	bom := filepath.Join(dir, "bom.txt")
	if err := os.WriteFile(bom, []byte(utf8BOM+"SW1A 2AA\nEH1 2NG\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readPostcodeList(bom, "postcode")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"SW1A 2AA", "EH1 2NG"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("bom list = %v, want %v", got, want)
	}
	quoted := filepath.Join(dir, "q.csv")
	if err := os.WriteFile(quoted, []byte(utf8BOM+"\"postcode\",\"name\"\nM1 1AE,x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err = readPostcodeList(quoted, "postcode"); err != nil || len(got) != 1 || got[0] != "M1 1AE" {
		t.Fatalf("quoted BOM header list = %v, err %v", got, err)
	}
	hdr := filepath.Join(dir, "hdr.txt")
	if err := os.WriteFile(hdr, []byte("pc\nSW1A 2AA\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err = readPostcodeList(hdr, "postcode"); err != nil || !reflect.DeepEqual(got, []string{"SW1A 2AA"}) {
		t.Fatalf("one-column header list = %v, err %v", got, err)
	}
}

func TestParseDistanceRejectsNonFinite(t *testing.T) {
	for _, in := range []string{"inf", "nan", "+Infkm"} {
		if _, err := parseDistance(in); err == nil {
			t.Errorf("parseDistance(%q) should fail", in)
		}
	}
}

func TestValidLatLon(t *testing.T) {
	if !validLatLon(51.5, -0.12) || validLatLon(91, 0) || validLatLon(0, 181) || validLatLon(math.NaN(), 0) {
		t.Fatal("validLatLon range checks wrong")
	}
}

func TestReadPostcodeListKeepsNonHeaderFirstRow(t *testing.T) {
	p := filepath.Join(t.TempDir(), "word.txt")
	if err := os.WriteFile(p, []byte("hello\nSW1A 2AA\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readPostcodeList(p, "postcode")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"hello", "SW1A 2AA"}) {
		t.Fatalf("non-header first row dropped: %v", got)
	}
}

func TestReadPostcodeListKeepsMalformedFirstRow(t *testing.T) {
	p := filepath.Join(t.TempDir(), "typo.txt")
	if err := os.WriteFile(p, []byte("SW1A2A\nSW1A 2AA\nEH1 2NG\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readPostcodeList(p, "postcode")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0] != "SW1A2A" {
		t.Fatalf("malformed first row dropped: %v", got)
	}
}

func TestPlaceNameMatchesAndRank(t *testing.T) {
	if !placeNameMatches(map[string]any{"name_1": "Casnewydd", "name_2": "Newport"}, "newport") {
		t.Fatal("name_2 should match")
	}
	if placeNameMatches(map[string]any{"name_1": "Hebden Bridge"}, "Hebden") {
		t.Fatal("prefix should not count as exact match")
	}
	if placeTypeRank("City") >= placeTypeRank("Town") || placeTypeRank("Hamlet") >= placeTypeRank("Other") {
		t.Fatal("rank order wrong")
	}
}
