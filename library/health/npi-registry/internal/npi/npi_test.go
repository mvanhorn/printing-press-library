// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package npi

import (
	"os"
	"strings"
	"testing"
)

func load(t *testing.T, name string) Provider {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := ParseResults(data)
	if err != nil || len(ps) != 1 {
		t.Fatalf("ParseResults(%s) = %d records, err %v", name, len(ps), err)
	}
	return ps[0]
}

func TestValidCheckDigit(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"1003000126", true},
		{"1174173272", true},
		{"1234567893", true},
		{"1234567890", false},
		{"123", false},
		{"12345678a3", false},
		{"3234567893", false},
	}
	for _, tc := range cases {
		got, reason := ValidCheckDigit(tc.in)
		if got != tc.want {
			t.Errorf("ValidCheckDigit(%q) = %v (%s), want %v", tc.in, got, reason, tc.want)
		}
		if !got && reason == "" {
			t.Errorf("ValidCheckDigit(%q) gave no reason", tc.in)
		}
	}
}

func TestParseResultsShapes(t *testing.T) {
	for _, body := range []string{`{"result_count":0,"results":[]}`, `[]`, ``, `{"meta":{"source":"live"},"results":[]}`} {
		ps, err := ParseResults([]byte(body))
		if err != nil || len(ps) != 0 {
			t.Fatalf("ParseResults(%q) = %v, %v", body, ps, err)
		}
	}
	ps, err := ParseResults([]byte(`[{"number":"1003000126","enumeration_type":"NPI-1"}]`))
	if err != nil || len(ps) != 1 || ps[0].Number != "1003000126" {
		t.Fatalf("array parse = %v, %v", ps, err)
	}
	ps, err = ParseResults([]byte(`{"number":"1003000126"}`))
	if err != nil || len(ps) != 1 {
		t.Fatalf("object parse = %v, %v", ps, err)
	}
}

func TestSummarize(t *testing.T) {
	ind := Summarize(load(t, "individual.json"))
	if ind.NPI != "1003000126" || !strings.Contains(ind.Name, "ENKESHAFI") || ind.Status != "active" || ind.PrimaryTaxonomy != "Hospitalist" {
		t.Fatalf("individual summary = %+v", ind)
	}
	org := Summarize(load(t, "organization.json"))
	if org.Type != "NPI-2" || !strings.Contains(org.Name, "PSYCHOLOGY") {
		t.Fatalf("org summary = %+v", org)
	}
}

func TestFlatten(t *testing.T) {
	p := load(t, "individual.json")
	for by, min := range map[string]int{"provider": 1, "taxonomy": len(p.Taxonomies), "address": len(p.Addresses) + len(p.PracticeLocation)} {
		rows, err := Flatten([]Provider{p}, by)
		if err != nil || len(rows) != min {
			t.Fatalf("Flatten by %s = %d rows, err %v, want %d", by, len(rows), err, min)
		}
	}
	if _, err := Flatten([]Provider{p}, "bogus"); err == nil {
		t.Fatal("expected error for unknown --by")
	}
}

func TestAuditLicenses(t *testing.T) {
	rows := AuditLicenses(load(t, "individual.json"))
	if len(rows) != 5 {
		t.Fatalf("rows = %d, want 5", len(rows))
	}
	for _, r := range rows {
		if r.License == "" {
			t.Fatalf("expected licenses on every row: %+v", r)
		}
	}
	none := AuditLicenses(Provider{Number: "1", EnumerationType: "NPI-1"})
	if len(none) != 1 || none[0].Flags[0] != "no-taxonomy" {
		t.Fatalf("empty record audit = %+v", none)
	}
	s := func(v string) *string { return &v }
	multi := AuditLicenses(Provider{Number: "2", EnumerationType: "NPI-1",
		Addresses:  []Address{{Purpose: "LOCATION", State: "WA"}},
		Taxonomies: []Taxonomy{{Code: "a", Primary: true, State: s("OR"), License: s("x")}, {Code: "b", Primary: true}}})
	got := strings.Join(multi[0].Flags, ",") + "|" + strings.Join(multi[1].Flags, ",")
	for _, want := range []string{"multiple-primary-taxonomies", "license-state-not-a-practice-state", "missing-license"} {
		if !strings.Contains(got, want) {
			t.Fatalf("flags %q missing %q", got, want)
		}
	}
}

func TestRank(t *testing.T) {
	p := load(t, "individual.json")
	other := Provider{Number: "1999999999", EnumerationType: "NPI-1", Basic: Basic{FirstName: "JOHN", LastName: "ENKESHAFI", Status: "A"}}
	got := Rank([]Provider{other, p, p}, MatchQuery{First: "Ardalan", Last: "Enkeshafi", State: "MD", Credential: "MD"})
	if len(got) != 2 || got[0].NPI != "1003000126" || got[0].Score <= got[1].Score {
		t.Fatalf("rank = %+v", got)
	}
	// Negative: a query that matches nothing scores only the active bonus.
	miss := Score(p, MatchQuery{First: "Zed", Last: "Nobody"})
	if miss.Score != 5 {
		t.Fatalf("mismatch score = %d, want 5", miss.Score)
	}
}

func TestDiff(t *testing.T) {
	p := load(t, "individual.json")
	if d := Diff(p, p); len(d) != 0 {
		t.Fatalf("identical snapshots diff = %+v", d)
	}
	q := p
	q.Basic.Status = "D"
	q.Taxonomies = q.Taxonomies[:1]
	d := Diff(p, q)
	fields := []string{}
	for _, c := range d {
		fields = append(fields, c.Field)
	}
	if !strings.Contains(strings.Join(fields, ","), "status") || !strings.Contains(strings.Join(fields, ","), "taxonomies") {
		t.Fatalf("diff fields = %v", fields)
	}
}

func TestDiffShowsSwappedLicenses(t *testing.T) {
	lic := func(s string) *string { return &s }
	before := Provider{Taxonomies: []Taxonomy{
		{Code: "207R00000X", License: lic("A1"), State: lic("MD"), Primary: true},
		{Code: "207Q00000X", License: lic("B2"), State: lic("MD")},
	}}
	after := Provider{Taxonomies: []Taxonomy{
		{Code: "207R00000X", License: lic("B2"), State: lic("MD"), Primary: true},
		{Code: "207Q00000X", License: lic("A1"), State: lic("MD")},
	}}
	found := false
	for _, c := range Diff(before, after) {
		if c.Field == "licenses" {
			found = true
		}
	}
	if !found {
		t.Fatal("swapping licenses between taxonomies was not reported")
	}
}
