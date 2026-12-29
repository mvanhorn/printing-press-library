// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// Kraken sends throttling and outages as HTTP 200 with an error array. They
// must take the same retry path as a real 429 or 503.
func TestKrakenErrorEnvelopeIsRetried(t *testing.T) {
	for name, tc := range map[string]struct {
		body      string
		wantCalls int32
		wantErr   bool
		rateLimit bool
	}{
		"throttled":   {`{"error":["EGeneral:Too many requests"]}`, 2, false, true},
		"unavailable": {`{"error":["EService:Unavailable"]}`, 2, false, false},
		"permanent":   {`{"error":["EQuery:Unknown asset pair"]}`, 1, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", "0")
				if calls.Add(1) == 1 {
					_, _ = w.Write([]byte(tc.body))
					return
				}
				_, _ = w.Write([]byte(`{"error":[],"result":{"ok":true}}`))
			}))
			defer server.Close()

			client, session := platformRateLimitTestClient(t, server)
			got, err := client.Get(context.Background(), "/public/Ticker", nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if !tc.wantErr && string(got) != `{"ok":true}` {
				t.Fatalf("body = %s, want the unwrapped result", got)
			}
			if calls.Load() != tc.wantCalls {
				t.Fatalf("calls = %d, want %d", calls.Load(), tc.wantCalls)
			}
			if retried := session.RateLimitMetadata().Retries == 1; retried != tc.rateLimit {
				t.Fatalf("rate-limit retries = %d", session.RateLimitMetadata().Retries)
			}
		})
	}
}
