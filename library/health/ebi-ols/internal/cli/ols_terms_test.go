// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/ebi-ols/internal/cliutil"
)

func TestClassifyTermInput(t *testing.T) {
	cases := map[string]string{
		"HP:0001250": "curie",
		"http://purl.obolibrary.org/obo/GO_0008150": "iri",
		"type 2 diabetes mellitus":                  "label",
		"NCIT:C2962":                                "curie",
	}
	for in, want := range cases {
		if got := classifyTermInput(in); got != want {
			t.Errorf("classifyTermInput(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEscapePathParamDoubleEncodesIRIs(t *testing.T) {
	got := cliutil.EscapePathParam("http://purl.obolibrary.org/obo/GO_0008150")
	want := "http%253A%252F%252Fpurl.obolibrary.org%252Fobo%252FGO_0008150"
	if got != want {
		t.Fatalf("EscapePathParam = %q, want %q", got, want)
	}
	if got := cliutil.EscapePathParam("go"); got != "go" {
		t.Fatalf("ontology id escaped to %q", got)
	}
}

func TestReplacementRef(t *testing.T) {
	cases := map[string]string{
		`"GO_0008150"`: "GO:0008150",
		`"http://purl.obolibrary.org/obo/MONDO_0005015"`: "http://purl.obolibrary.org/obo/MONDO_0005015",
		`["HP:0000001"]`: "HP:0000001",
		`null`:           "",
	}
	for raw, want := range cases {
		if got := replacementRef(json.RawMessage(raw)); got != want {
			t.Errorf("replacementRef(%s) = %q, want %q", raw, got, want)
		}
	}
}

func TestSplitXref(t *testing.T) {
	cases := []struct {
		in, prefix, id string
		ok             bool
	}{
		{"mesh:D003924", "MESH", "D003924", true},
		{"DOID:9352", "DOID", "9352", true},
		{"http://purl.obolibrary.org/obo/DOID_9352", "DOID", "9352", true},
		{"no-colon", "", "", false},
	}
	for _, c := range cases {
		p, id, ok := splitXref(c.in)
		if p != c.prefix || id != c.id || ok != c.ok {
			t.Errorf("splitXref(%q) = %q,%q,%v", c.in, p, id, ok)
		}
	}
}

func TestMergeXrefsDedupesAcrossFields(t *testing.T) {
	term := olsTerm{
		OboXref:    []olsOboXref{{Database: "DOID", ID: "9352", URL: "http://purl.obolibrary.org/obo/DOID_9352"}},
		Annotation: map[string]any{"database_cross_reference": []any{"doid:9352", "MESH:D003924"}},
	}
	got := mergeXrefs(term)
	if len(got) != 2 {
		t.Fatalf("mergeXrefs len = %d, want 2: %+v", len(got), got)
	}
	if got[0].CURIE != "DOID:9352" || !reflect.DeepEqual(got[0].Sources, []string{"obo_xref", "database_cross_reference"}) {
		t.Fatalf("unexpected DOID entry: %+v", got[0])
	}
	if f := filterXrefs(got, "mesh"); len(f) != 1 || f[0].Prefix != "MESH" {
		t.Fatalf("filterXrefs(mesh) = %+v", f)
	}
}

func TestHierarchyPathsAndCommonAncestor(t *testing.T) {
	h := hierarchy{
		nodes: map[string]olsTerm{"a": {IRI: "a"}, "b": {IRI: "b"}, "c": {IRI: "c"}, "root": {IRI: "root"}, "d": {IRI: "d"}},
		parents: map[string][]string{
			"a": {"b", "c"}, "b": {"root"}, "c": {"root"}, "root": {}, "d": {"c"},
		},
	}
	paths := h.pathsToRoots("a", 10)
	if len(paths) != 2 || strings.Join(paths[0], ">") != "a>b>root" || strings.Join(paths[1], ">") != "a>c>root" {
		t.Fatalf("pathsToRoots = %v", paths)
	}
	if p := h.shortestPathTo("d", "root"); strings.Join(p, ">") != "d>c>root" {
		t.Fatalf("shortestPathTo = %v", p)
	}
	shared := map[string]bool{"c": true, "root": true}
	if got := mostSpecific(&h, shared); !reflect.DeepEqual(got, []string{"c"}) {
		t.Fatalf("mostSpecific = %v", got)
	}
}

func TestReadTermInputs(t *testing.T) {
	got, err := readTermInputs([]string{"HP:1"}, "-", strings.NewReader("# c\nHP:2\n\nGO:3\n"))
	if err != nil || !reflect.DeepEqual(got, []string{"HP:1", "HP:2", "GO:3"}) {
		t.Fatalf("readTermInputs = %v, %v", got, err)
	}
}

func TestPickDefinitionSkipsComment(t *testing.T) {
	doc := `{"definition":["a comment",{"type":["reification"],"value":"the definition"}],"http://www.w3.org/2000/01/rdf-schema#comment":"a comment"}`
	if got := pickDefinition(json.RawMessage(doc)); got != "the definition" {
		t.Fatalf("pickDefinition = %q", got)
	}
	plain := `{"definition":"only plain","http://www.w3.org/2000/01/rdf-schema#comment":"other"}`
	if got := pickDefinition(json.RawMessage(plain)); got != "only plain" {
		t.Fatalf("pickDefinition plain = %q", got)
	}
	ordered := `{"definition":["a comment","the definition"],"definitionProperty":["http://purl.obolibrary.org/obo/IAO_0000115","http://www.w3.org/2000/01/rdf-schema#comment"],"http://purl.obolibrary.org/obo/IAO_0000115":"the definition","http://www.w3.org/2000/01/rdf-schema#comment":"a comment"}`
	if got := pickDefinition(json.RawMessage(ordered)); got != "the definition" {
		t.Fatalf("pickDefinition ordered = %q", got)
	}
}
