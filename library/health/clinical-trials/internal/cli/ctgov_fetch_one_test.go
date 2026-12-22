// Copyright 2026 laci141 and contributors. Licensed under Apache-2.0. See LICENSE.

// ctgov_fetch_one_test.go pins the single-study fetch contracts of
// ctgovFetchOne and ctgovFetchTimeline. The two differ on purpose: a record
// ctgovFetchOne cannot parse is ok=false with a nil error, while
// ctgovFetchTimeline returns the unmarshal error. Both contracts are recorded
// here as they stand.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// singleStudyCall is one recorded Get call.
type singleStudyCall struct {
	path   string
	params map[string]string
}

// singleStudyCtgov returns a scripted body or error and records every call.
type singleStudyCtgov struct {
	body  json.RawMessage
	err   error
	calls []singleStudyCall
}

func (s *singleStudyCtgov) Get(_ context.Context, path string, params map[string]string) (json.RawMessage, error) {
	cp := map[string]string{}
	for k, v := range params {
		cp[k] = v
	}
	s.calls = append(s.calls, singleStudyCall{path: path, params: cp})
	if s.err != nil {
		return nil, s.err
	}
	return s.body, nil
}

const singleStudyBody = `{"protocolSection":{"identificationModule":{"nctId":"NCT01234567","briefTitle":"Worked example"},"statusModule":{"overallStatus":"RECRUITING"}}}`

func TestFetchOneRejectsBlankIDWithoutACall(t *testing.T) {
	for _, id := range []string{"", "   \t"} {
		c := &singleStudyCtgov{body: json.RawMessage(singleStudyBody)}
		_, ok, err := ctgovFetchOne(context.Background(), c, id)
		if err == nil {
			t.Errorf("id %q: err = nil, want an error", id)
		}
		if ok {
			t.Errorf("id %q: ok = true, want false", id)
		}
		if len(c.calls) != 0 {
			t.Errorf("id %q: %d client calls, want 0", id, len(c.calls))
		}
	}
}

func TestFetchOneTrimsIDAndRequestsNormalizedFields(t *testing.T) {
	c := &singleStudyCtgov{body: json.RawMessage(singleStudyBody)}
	if _, _, err := ctgovFetchOne(context.Background(), c, "  NCT01234567 \n"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(c.calls) != 1 {
		t.Fatalf("%d client calls, want 1", len(c.calls))
	}
	got := c.calls[0]
	if got.path != "/studies/NCT01234567" {
		t.Errorf("path = %q, want %q", got.path, "/studies/NCT01234567")
	}
	if got.params["format"] != "json" {
		t.Errorf("format = %q, want json", got.params["format"])
	}
	if got.params["fields"] != normalizedFields {
		t.Errorf("fields = %q, want normalizedFields", got.params["fields"])
	}
}

func TestFetchOnePassesTransportErrorThrough(t *testing.T) {
	c := &singleStudyCtgov{err: errCtgovProbe}
	_, ok, err := ctgovFetchOne(context.Background(), c, "NCT01234567")
	if !errors.Is(err, errCtgovProbe) {
		t.Fatalf("err = %v, want the client's own error", err)
	}
	if ok {
		t.Error("ok = true alongside a transport error, want false")
	}
}

func TestFetchOneUnusableRecordIsNotAnError(t *testing.T) {
	bodies := map[string]string{
		"malformed":  `{"protocolSection":`,
		"empty":      `{}`,
		"no nct id":  `{"protocolSection":{"identificationModule":{"briefTitle":"No id"}}}`,
		"empty body": ``,
	}
	for name, body := range bodies {
		c := &singleStudyCtgov{body: json.RawMessage(body)}
		_, ok, err := ctgovFetchOne(context.Background(), c, "NCT01234567")
		if err != nil {
			t.Errorf("%s: err = %v, want nil (the error is for transport failures)", name, err)
		}
		if ok {
			t.Errorf("%s: ok = true, want false", name)
		}
	}
}

func TestFetchOneParsesAValidStudy(t *testing.T) {
	c := &singleStudyCtgov{body: json.RawMessage(singleStudyBody)}
	tr, ok, err := ctgovFetchOne(context.Background(), c, "NCT01234567")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if tr.NCTID != "NCT01234567" {
		t.Errorf("NCTID = %q, want NCT01234567", tr.NCTID)
	}
	if tr.Title != "Worked example" {
		t.Errorf("Title = %q, want %q", tr.Title, "Worked example")
	}
}

func TestFetchTimelineRequestsTimelineFields(t *testing.T) {
	c := &singleStudyCtgov{body: json.RawMessage(singleStudyBody)}
	if _, _, err := ctgovFetchTimeline(context.Background(), c, "NCT01234567"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(c.calls) != 1 {
		t.Fatalf("%d client calls, want 1", len(c.calls))
	}
	got := c.calls[0]
	if got.path != "/studies/NCT01234567" {
		t.Errorf("path = %q, want %q", got.path, "/studies/NCT01234567")
	}
	if got.params["format"] != "json" {
		t.Errorf("format = %q, want json", got.params["format"])
	}
	if got.params["fields"] != timelineFields {
		t.Errorf("fields = %q, want timelineFields", got.params["fields"])
	}
}

func TestFetchTimelinePassesTransportErrorThrough(t *testing.T) {
	c := &singleStudyCtgov{err: errCtgovProbe}
	_, ok, err := ctgovFetchTimeline(context.Background(), c, "NCT01234567")
	if !errors.Is(err, errCtgovProbe) {
		t.Fatalf("err = %v, want the client's own error", err)
	}
	if ok {
		t.Error("ok = true alongside a transport error, want false")
	}
}

func TestFetchTimelineReturnsTheUnmarshalError(t *testing.T) {
	c := &singleStudyCtgov{body: json.RawMessage(`not json`)}
	_, ok, err := ctgovFetchTimeline(context.Background(), c, "NCT01234567")
	if err == nil {
		t.Error("err = nil for a non-JSON body, want the unmarshal error")
	}
	if ok {
		t.Error("ok = true, want false")
	}
}

func TestFetchTimelineRecordWithoutIDIsNotFound(t *testing.T) {
	c := &singleStudyCtgov{body: json.RawMessage(`{"protocolSection":{"identificationModule":{"briefTitle":"No id"}}}`)}
	s, ok, err := ctgovFetchTimeline(context.Background(), c, "NCT01234567")
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if ok {
		t.Error("ok = true, want false")
	}
	if s.ProtocolSection.IdentificationModule.BriefTitle != "" {
		t.Errorf("returned record not zero: title %q", s.ProtocolSection.IdentificationModule.BriefTitle)
	}
}

func TestFetchTimelineReadsAValidRecord(t *testing.T) {
	c := &singleStudyCtgov{body: json.RawMessage(singleStudyBody)}
	s, ok, err := ctgovFetchTimeline(context.Background(), c, "NCT01234567")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if got := s.ProtocolSection.IdentificationModule.NCTID; got != "NCT01234567" {
		t.Errorf("NCTID = %q, want NCT01234567", got)
	}
}
