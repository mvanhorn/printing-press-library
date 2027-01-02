// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: Kraken returns API errors as HTTP 200 with a non-empty
// "error" array, and wraps every success in {"error":[],"result":...}.

package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// unwrapKrakenEnvelope turns Kraken's {"error":[...],"result":...} envelope
// into either the bare result payload or a typed APIError, so commands exit
// non-zero on upstream errors instead of printing them as success.
func unwrapKrakenEnvelope(method, path string, data json.RawMessage, status int) (json.RawMessage, int, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return data, status, nil
	}
	var env struct {
		Error  *[]string       `json:"error"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil || env.Error == nil {
		return data, status, nil
	}
	if len(*env.Error) > 0 {
		msg := strings.Join(*env.Error, "; ")
		code := krakenErrorStatus(msg)
		return nil, code, &APIError{Method: method, Path: path, StatusCode: code, Body: msg, RawBody: msg}
	}
	if len(env.Result) == 0 {
		return data, status, nil
	}
	return env.Result, status, nil
}

// krakenErrorStatus maps Kraken error strings (Severity+Category:Message) to
// the HTTP status the CLI's exit-code classifier understands.
func krakenErrorStatus(msg string) int {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "too many requests"), strings.Contains(lower, "rate limit"), strings.Contains(lower, "throttled"):
		return 429
	case strings.Contains(lower, "eservice:unavailable"), strings.Contains(lower, "eservice:busy"), strings.Contains(lower, "eservice:market in"), strings.Contains(lower, "egeneral:temporary"):
		return 503
	case strings.Contains(lower, "egeneral:permission denied"):
		return 403
	default:
		return 400
	}
}

// krakenRetryableError reports the status and message of an HTTP 200 envelope
// whose error is throttling (429) or an outage (503). Every other body,
// including an envelope with a permanent error, is left for
// unwrapKrakenEnvelope.
func krakenRetryableError(body []byte) (status int, msg string, ok bool) {
	_, code, err := unwrapKrakenEnvelope("", "", body, 200)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || (code != 429 && code != 503) {
		return 0, "", false
	}
	return code, apiErr.Body, true
}
