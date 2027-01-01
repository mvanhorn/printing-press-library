// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"reflect"
	"testing"
)

func TestSplitTerms(t *testing.T) {
	cases := []struct {
		in   []string
		want []string
	}{
		{[]string{"HP:1,HP:2", "HP:3"}, []string{"HP:1", "HP:2", "HP:3"}},
		{[]string{"HP:1, HP:1 ,HP:2"}, []string{"HP:1", "HP:2"}},
		{nil, []string{}},
	}
	for _, c := range cases {
		if got := splitTerms(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("splitTerms(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestLooksLikeCURIE(t *testing.T) {
	for in, want := range map[string]bool{"MONDO:0007947": true, "HP:0001166": true, "marfan": false, "a:": false, ":1": false, "marfan syndrome:x y": false} {
		if got := looksLikeCURIE(in); got != want {
			t.Errorf("looksLikeCURIE(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestFrequencyRankOrdersObligateFirst(t *testing.T) {
	if !(frequencyRank("HP:0040280") < frequencyRank("HP:0040282") && frequencyRank("HP:0040282") < frequencyRank("") && frequencyRank("") < frequencyRank("HP:0040285")) {
		t.Fatal("frequency ranks out of order")
	}
}

func TestNormalizeSemsimGroup(t *testing.T) {
	if g, err := normalizeSemsimGroup("human genes"); err != nil || g != "Human Genes" {
		t.Fatalf("got %q, %v", g, err)
	}
	if _, err := normalizeSemsimGroup("dogs"); err == nil {
		t.Fatal("expected error for unknown group")
	}
}

func TestBuildGenePanelDedupesAndSorts(t *testing.T) {
	rows := map[string]map[string][]kgAssoc{
		"MONDO:1": {"causal": {{Subject: "HGNC:1", SubjectLabel: "AAA", Object: "MONDO:1", PrimaryKnowledgeSource: "infores:omim"}, {Subject: "HGNC:2", SubjectLabel: "BBB", Object: "MONDO:1", PrimaryKnowledgeSource: "infores:orphanet"}}},
		"MONDO:2": {"causal": {{Subject: "HGNC:2", SubjectLabel: "BBB", Object: "MONDO:2", PrimaryKnowledgeSource: "infores:omim"}}, "correlated": {{Subject: "HGNC:3", SubjectLabel: "CCC", Object: "MONDO:2"}}},
	}
	got := buildGenePanel(rows, []string{"MONDO:1", "MONDO:2"})
	if len(got) != 3 {
		t.Fatalf("want 3 genes, got %d: %+v", len(got), got)
	}
	if got[0].Symbol != "BBB" || got[0].DiseaseCount != 2 || !reflect.DeepEqual(got[0].Sources, []string{"infores:omim", "infores:orphanet"}) {
		t.Errorf("first row = %+v, want BBB in 2 diseases with both sources", got[0])
	}
	if got[1].Symbol != "AAA" || got[2].Relation != "correlated" {
		t.Errorf("causal genes should sort before correlated: %+v", got)
	}
}

func TestClassifyCrosswalk(t *testing.T) {
	maps := []sssomMapping{
		{SubjectID: "MONDO:1", ObjectID: "OMIM:10", ObjectLabel: "x", PredicateID: "skos:exactMatch"},
		{SubjectID: "MONDO:1", ObjectID: "OMIM:11", PredicateID: "skos:exactMatch"},
		{SubjectID: "MONDO:1", ObjectID: "UMLS:C1", PredicateID: "skos:exactMatch"},
	}
	if r := classifyCrosswalk("MONDO:1", "OMIM", maps); r.Status != "one-to-many" || len(r.Matches) != 2 {
		t.Errorf("OMIM filter: %+v", r)
	}
	if r := classifyCrosswalk("MONDO:1", "UMLS", maps); r.Status != "ok" || r.Matches[0].ID != "UMLS:C1" {
		t.Errorf("UMLS filter: %+v", r)
	}
	if r := classifyCrosswalk("OMIM:10", "MONDO", maps[:1]); r.Status != "ok" || r.Matches[0].ID != "MONDO:1" {
		t.Errorf("reverse direction: %+v", r)
	}
	if r := classifyCrosswalk("MONDO:9", "", nil); r.Status != "unmapped" || r.Matches == nil {
		t.Errorf("empty: %+v", r)
	}
}

func TestNormalizeCrosswalkInput(t *testing.T) {
	for in, want := range map[string]string{"ORPHA:558": "Orphanet:558", "omim:154700": "OMIM:154700", "MONDO:1": "MONDO:1", "bogus": "bogus"} {
		if got := normalizeCrosswalkInput(in); got != want {
			t.Errorf("normalizeCrosswalkInput(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLooksLikeCURIERejectsURLMetacharacters(t *testing.T) {
	for _, in := range []string{"HP:1?x=1", "HP:1#frag", "HP:../x", "HP:1%2F", "https://evil.example/x"} {
		if looksLikeCURIE(in) {
			t.Errorf("looksLikeCURIE(%q) = true, want false", in)
		}
	}
}

func TestScrubDropsBidiAndControls(t *testing.T) {
	if got := scrub("a‮b\x1b[31mc d"); got != "ab[31mcd" {
		t.Errorf("scrub = %q", got)
	}
}

func TestClassifyCrosswalkUpgradesToExact(t *testing.T) {
	maps := []sssomMapping{
		{SubjectID: "MONDO:1", ObjectID: "OMIM:10", PredicateID: "skos:closeMatch"},
		{SubjectID: "MONDO:1", ObjectID: "OMIM:10", PredicateID: "skos:exactMatch"},
		{SubjectID: "MONDO:1", ObjectID: "OMIM:11", PredicateID: "skos:exactMatch"},
	}
	r := classifyCrosswalk("MONDO:1", "OMIM", maps)
	if r.Status != "one-to-many" || r.Matches[0].Predicate != "skos:exactMatch" {
		t.Errorf("got %+v", r)
	}
}

func TestKgExcluded(t *testing.T) {
	cases := []struct {
		a    kgAssoc
		want bool
	}{
		{kgAssoc{}, false},
		{kgAssoc{Negated: true}, true},
		{kgAssoc{FrequencyQualifier: "HP:0040285"}, true},
		{kgAssoc{FrequencyQualifier: "HP:0040281"}, false},
	}
	for _, c := range cases {
		if got := kgExcluded(c.a); got != c.want {
			t.Errorf("kgExcluded(%+v) = %v, want %v", c.a, got, c.want)
		}
	}
}
