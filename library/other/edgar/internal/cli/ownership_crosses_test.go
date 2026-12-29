// Copyright 2026 magoo242 and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestOwnershipCrossesMatchesBothFormNames runs the command against a stubbed
// submissions index that holds the older "SC 13x" names, the current
// "SCHEDULE 13x" names, and one unrelated form.
func TestOwnershipCrossesMatchesBothFormNames(t *testing.T) {
	want := []string{
		"SC 13D", "SC 13D/A", "SC 13G", "SC 13G/A",
		"SCHEDULE 13D", "SCHEDULE 13D/A", "SCHEDULE 13G", "SCHEDULE 13G/A",
	}
	forms := append([]string{"10-K"}, want...)
	var accessions, dates, docs []string
	for i := range forms {
		accessions = append(accessions, "0000000042-25-00000"+string(rune('0'+i)))
		dates = append(dates, "2025-02-01")
		docs = append(docs, "doc.htm")
	}
	index, err := json.Marshal(map[string]any{
		"cik": "42",
		"filings": map[string]any{"recent": map[string]any{
			"accessionNumber": accessions, "filingDate": dates, "form": forms, "primaryDocument": docs,
		}},
	})
	if err != nil {
		t.Fatalf("marshal index: %v", err)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("COMPANY_PP_CONTACT_EMAIL", "test@example.com")
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := "Percent of class represented by amount in row (9): 6.1%"
		if r.URL.Host == "data.sec.gov" {
			body = string(index)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})

	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"ownership-crosses", "42", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("ownership-crosses: %v", err)
	}
	var rows []ownershipCross
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("decode output: %v\n%s", err, out.String())
	}
	got := map[string]bool{}
	for _, row := range rows {
		got[row.Form] = true
	}
	for _, form := range want {
		if !got[form] {
			t.Errorf("form %q missing from output", form)
		}
	}
	if len(rows) != len(want) {
		t.Errorf("got %d rows, want %d", len(rows), len(want))
	}
}
