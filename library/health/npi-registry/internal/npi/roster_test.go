// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package npi

import (
	"strings"
	"testing"
)

func TestParseRoster(t *testing.T) {
	withHeader := "NPI,first_name,last_name,taxonomy\n1003000126,Ardalan,Enkeshafi,Hospitalist\n\n# comment\n1234567893,,,\n"
	got, err := ParseRoster(strings.NewReader(withHeader))
	if err != nil || len(got) != 2 {
		t.Fatalf("header roster = %+v, %v", got, err)
	}
	if got[0].ExpectedName != "Ardalan Enkeshafi" || got[0].ExpectedTaxonomy != "Hospitalist" {
		t.Fatalf("expectations = %+v", got[0])
	}
	plain, err := ParseRoster(strings.NewReader("1003000126\n1234567890, extra\n"))
	if err != nil || len(plain) != 2 || plain[1].NPI != "1234567890" {
		t.Fatalf("plain roster = %+v, %v", plain, err)
	}
	empty, err := ParseRoster(strings.NewReader(""))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty roster = %+v, %v", empty, err)
	}
}

func TestNameAndTaxonomyMatches(t *testing.T) {
	p := load(t, "individual.json")
	if !NameMatches(p, "Ardalan Enkeshafi, MD") || NameMatches(p, "John Enkeshafi") {
		t.Fatal("name matching wrong")
	}
	if !TaxonomyMatches(p, "hospitalist") || !TaxonomyMatches(p, "207R00000X") || TaxonomyMatches(p, "Dentist") {
		t.Fatal("taxonomy matching wrong")
	}
	org := load(t, "organization.json")
	if !NameMatches(org, "Example Psychology") {
		t.Fatal("org name matching wrong")
	}
}

func TestParseRosterLinesAndHeaders(t *testing.T) {
	in := "# roster\n\nNPI Number,Name\n1003000126,Ardalan Enkeshafi\n# skipped\n1234567893,Example\n"
	got, err := ParseRoster(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Line != 4 || got[1].Line != 6 || got[0].ExpectedName != "Ardalan Enkeshafi" {
		t.Fatalf("unexpected entries: %+v", got)
	}
	if _, err := ParseRoster(strings.NewReader("Provider ID,Name\n1003000126,X\n")); err == nil {
		t.Fatal("expected an error for a header without an npi column")
	}
}

func TestScoreIgnoresBlankCriteria(t *testing.T) {
	p := load(t, "individual.json")
	base := Score(p, MatchQuery{Last: p.Basic.LastName})
	blank := Score(p, MatchQuery{Last: p.Basic.LastName, Zip: "   ", Taxonomy: "*", State: " ", First: " "})
	if base.Score != blank.Score {
		t.Fatalf("blank criteria changed the score: %d vs %d (%v)", base.Score, blank.Score, blank.Reasons)
	}
}

func TestScoreRegistryAlias(t *testing.T) {
	p := load(t, "individual.json")
	q := MatchQuery{Last: p.Basic.LastName, First: "Zzalias"}
	without := Score(p, q)
	q.FirstSearched = true
	with := Score(p, q)
	if with.Score != without.Score+10 {
		t.Fatalf("registry alias match should add 10: %d vs %d", with.Score, without.Score)
	}
}

func TestDiffSeesSuiteChange(t *testing.T) {
	before := load(t, "individual.json")
	after := load(t, "individual.json")
	loc := after.PrimaryLocation()
	if loc == nil {
		t.Skip("fixture has no practice location")
	}
	for i := range after.Addresses {
		if &after.Addresses[i] == loc || after.Addresses[i].Purpose == loc.Purpose {
			after.Addresses[i].Address2 = "SUITE 999"
		}
	}
	found := false
	for _, c := range Diff(before, after) {
		if c.Field == "practice_address" {
			found = true
		}
	}
	if !found {
		t.Fatal("a suite change should show as a practice_address change")
	}
}
