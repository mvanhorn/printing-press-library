// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
)

const obsoleteTermBody = `{"_embedded":{"terms":[{"iri":"http://purl.obolibrary.org/obo/HP_0000001","obo_id":"HP:0000001","label":"obsolete thing","ontology_name":"hp","is_obsolete":true,"is_defining_ontology":true,"term_replaced_by":"HP:0000002"}]}}`

func TestResolveOneReportsReplacementLookupFailure(t *testing.T) {
	c := fakeOLS{
		byOboID: map[string]string{"HP:0000001": obsoleteTermBody},
		oboErrs: map[string]error{"HP:0000002": errors.New("HTTP 503")},
		bodies:  map[string]string{"/v2/": `{"definition":"a definition"}`},
	}
	r, failed := resolveOne(context.Background(), c, "HP:0000001", "")
	if !failed {
		t.Fatalf("replacement lookup failed but resolveOne reported success: %+v", r)
	}
	if r.ReplacedBy == nil || r.ReplacedBy.OboID != "HP:0000002" {
		t.Fatalf("replaced_by should keep the raw reference, got %+v", r.ReplacedBy)
	}
	if r.ReplacedByError == "" {
		t.Fatalf("replaced_by_error should carry the lookup failure, got %+v", r)
	}
}

func TestResolveOneReplacementNotFoundIsNotAFailure(t *testing.T) {
	c := fakeOLS{
		byOboID: map[string]string{"HP:0000001": obsoleteTermBody},
		bodies:  map[string]string{"/v2/": `{"definition":"a definition"}`, "/terms": `{"_embedded":{"terms":[]}}`},
	}
	r, failed := resolveOne(context.Background(), c, "HP:0000001", "")
	if failed || r.ReplacedByError != "" {
		t.Fatalf("a replacement OLS does not know is not a request failure: failed=%v row=%+v", failed, r)
	}
	if r.ReplacedBy == nil || r.ReplacedBy.OboID != "HP:0000002" {
		t.Fatalf("replaced_by should keep the raw reference, got %+v", r.ReplacedBy)
	}
}

func TestMapOneSourceFailureUsesErrorMethod(t *testing.T) {
	c := fakeOLS{oboErrs: map[string]error{"HP:0001250": errors.New("HTTP 500")}}
	r, failed := mapOne(context.Background(), c, "HP:0001250", "mondo")
	if !failed || r.Method != "error" || r.Error == "" {
		t.Fatalf("source request failure: got failed=%v method=%q error=%q, want true/error/non-empty", failed, r.Method, r.Error)
	}
}

func TestMapOneSourceMissingUsesNoneMethod(t *testing.T) {
	c := fakeOLS{bodies: map[string]string{"/terms": `{"_embedded":{"terms":[]}}`}}
	r, failed := mapOne(context.Background(), c, "HP:9999999", "mondo")
	if failed || r.Method != "none" {
		t.Fatalf("missing source: got failed=%v method=%q, want false/none", failed, r.Method)
	}
}

func TestIsAAgentOutputKeepsSparseFields(t *testing.T) {
	via := []termSummary{{OboID: "HP:0001250"}, {OboID: "HP:0000707"}}
	rep := isAReport{Under: termSummary{OboID: "HP:0000707"}, Relation: "is_a", Results: []isAResult{
		{Input: "a", IsA: true, Via: via},
		{Input: "b"}, {Input: "c"}, {Input: "d"},
		{Input: "e", Error: "HTTP 503"},
	}}
	var buf bytes.Buffer
	flags := &rootFlags{agent: true, asJSON: true, compact: true}
	if err := printJSONFilteredKeep(&buf, rep, flags, isAKeepFields...); err != nil {
		t.Fatal(err)
	}
	var env struct {
		Results struct {
			Results []map[string]any `json:"results"`
		} `json:"results"`
	}
	if err := json.Unmarshal(buf.Bytes(), &env); err != nil {
		t.Fatalf("decode %s: %v", buf.String(), err)
	}
	got := env.Results
	if len(got.Results) != 5 {
		t.Fatalf("want 5 rows, got %s", buf.String())
	}
	if _, ok := got.Results[0]["via"]; !ok {
		t.Fatalf("--agent dropped via on the matching row: %s", buf.String())
	}
	if got.Results[4]["error"] != "HTTP 503" {
		t.Fatalf("--agent dropped error on the failed row: %s", buf.String())
	}
}
