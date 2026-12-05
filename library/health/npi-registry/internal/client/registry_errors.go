// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"encoding/json"
	"net/http"
	"strings"
)

// registryErrorsEnvelope turns the NPPES "HTTP 200 + {"Errors":[...]}" reply
// into an APIError so callers exit nonzero instead of printing the envelope
// as a successful result. Non-object bodies and bodies without a non-empty
// Errors array pass through unchanged.
func registryErrorsEnvelope(method, path string, body json.RawMessage) error {
	trimmed := strings.TrimSpace(string(body))
	if !strings.HasPrefix(trimmed, "{") || !strings.Contains(trimmed, `"Errors"`) {
		return nil
	}
	var env struct {
		Errors []struct {
			Description string `json:"description"`
			Field       string `json:"field"`
			Number      string `json:"number"`
		} `json:"Errors"`
	}
	if err := json.Unmarshal(body, &env); err != nil || len(env.Errors) == 0 {
		return nil
	}
	parts := make([]string, 0, len(env.Errors))
	for _, e := range env.Errors {
		msg := e.Description
		if e.Field != "" && e.Field != "generic" {
			msg += " (field: " + e.Field + ")"
		}
		parts = append(parts, msg)
	}
	return &APIError{
		Method:     method,
		Path:       path,
		StatusCode: http.StatusBadRequest,
		Body:       "NPI Registry rejected the request: " + strings.Join(parts, "; "),
		RawBody:    trimmed,
	}
}
