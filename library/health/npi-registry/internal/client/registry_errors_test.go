// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRegistryErrorsEnvelope(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"bad npi", `{"Errors":[{"description":"NPI must be 10 digits","field":"number","number":"06"}]}`, "NPI must be 10 digits (field: number)"},
		{"generic", `{"Errors":[{"description":"No valid search criteria provided","field":"generic","number":"04"}]}`, "No valid search criteria provided"},
		{"results", `{"result_count":0,"results":[]}`, ""},
		{"empty errors", `{"Errors":[]}`, ""},
		{"array", `[{"Errors":1}]`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := registryErrorsEnvelope("GET", "/api/", json.RawMessage(tc.body))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.Contains(err.Error(), "HTTP 400") {
				t.Fatalf("got %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}
