// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// fakeOLS answers by path; a path with an error entry fails.
type fakeOLS struct {
	bodies map[string]string
	errs   map[string]error
	// byOboID answers /terms/findByIdAndIsDefiningOntology per obo_id.
	byOboID map[string]string
	oboErrs map[string]error
}

func (f fakeOLS) Get(_ context.Context, path string, params map[string]string) (json.RawMessage, error) {
	if path == "/terms/findByIdAndIsDefiningOntology" {
		id := params["obo_id"]
		if err := f.oboErrs[id]; err != nil {
			return nil, err
		}
		if b, ok := f.byOboID[id]; ok {
			return json.RawMessage(b), nil
		}
		return json.RawMessage(`{"page":{"totalElements":0}}`), nil
	}
	for p, err := range f.errs {
		if strings.HasPrefix(path, p) {
			return nil, err
		}
	}
	for p, b := range f.bodies {
		if strings.HasPrefix(path, p) {
			return json.RawMessage(b), nil
		}
	}
	return json.RawMessage(`{"response":{"docs":[]}}`), nil
}

func TestResourcePageParamsStartsAtZero(t *testing.T) {
	cfg := resourceReadConfigFor("ontologies")
	if got := resourcePageParams(cfg, "", 0, 0)["page"]; got != "0" {
		t.Fatalf("first page = %q, want 0", got)
	}
	if got := resourcePageParams(cfg, "", 3, 0)["page"]; got != "3" {
		t.Fatalf("fourth page = %q, want 3", got)
	}
}

func TestResourceLastPage(t *testing.T) {
	cases := map[string]bool{
		`{"page":{"number":0,"totalPages":15}}`:  false,
		`{"page":{"number":14,"totalPages":15}}`: true,
		`{"page":{"number":0,"totalPages":0}}`:   true,
		`{"_embedded":{}}`:                       false,
	}
	for body, want := range cases {
		if got := resourceLastPage(json.RawMessage(body)); got != want {
			t.Errorf("resourceLastPage(%s) = %v, want %v", body, got, want)
		}
	}
}

func TestTermDefinitionNeverUsesV1Description(t *testing.T) {
	term := olsTerm{OntologyName: "hp", IRI: "http://purl.obolibrary.org/obo/HP_0001250", Description: []string{"an rdfs:comment"}}
	failing := fakeOLS{errs: map[string]error{"/v2/": errors.New("HTTP 503")}}
	def, err := termDefinition(context.Background(), failing, term)
	if err == nil || def != "" {
		t.Fatalf("v2 failure: got def=%q err=%v, want empty definition and an error", def, err)
	}
	empty := fakeOLS{bodies: map[string]string{"/v2/": `{"iri":"x"}`}}
	def, err = termDefinition(context.Background(), empty, term)
	if err != nil || def != "" {
		t.Fatalf("no v2 definition: got def=%q err=%v, want empty and nil", def, err)
	}
}

func TestMapTermPropagatesLookupErrors(t *testing.T) {
	src := olsTerm{OboID: "HP:0001250", Label: "Seizure", OntologyName: "hp", IRI: "http://purl.obolibrary.org/obo/HP_0001250"}
	src.TermReplacedBy = json.RawMessage(`"MONDO:0000001"`)
	c := fakeOLS{oboErrs: map[string]error{"MONDO:0000001": errors.New("HTTP 500")}}
	res, err := mapTerm(context.Background(), c, src, "mondo")
	if err == nil {
		t.Fatalf("want error from failed replacement lookup, got method=%s", res.Method)
	}
	if res.Target != nil {
		t.Fatalf("target must stay empty when a stronger check failed, got %+v", res.Target)
	}
}
