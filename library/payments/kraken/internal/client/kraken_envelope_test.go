// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"errors"
	"testing"
)

func TestUnwrapKrakenEnvelope(t *testing.T) {
	got, _, err := unwrapKrakenEnvelope("GET", "/public/Time", []byte(`{"error":[],"result":{"unixtime":1}}`), 200)
	if err != nil || string(got) != `{"unixtime":1}` {
		t.Fatalf("success unwrap = %s, %v", got, err)
	}
	_, code, err := unwrapKrakenEnvelope("GET", "/public/Depth", []byte(`{"error":["EQuery:Unknown asset pair"]}`), 200)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || code != 400 || apiErr.StatusCode != 400 {
		t.Fatalf("error envelope = %d, %v", code, err)
	}
	_, code, _ = unwrapKrakenEnvelope("GET", "/public/Ticker", []byte(`{"error":["EGeneral:Too many requests"]}`), 200)
	if code != 429 {
		t.Fatalf("rate limit code = %d", code)
	}
	raw := []byte(`[1,2]`)
	got, _, err = unwrapKrakenEnvelope("GET", "/x", raw, 200)
	if err != nil || string(got) != `[1,2]` {
		t.Fatalf("non-envelope passthrough = %s, %v", got, err)
	}
}
