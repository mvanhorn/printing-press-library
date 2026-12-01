// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package navitime

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func firefoxTestServer(t *testing.T, h2 bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Proto", r.Proto)
		_, _ = io.WriteString(w, r.Header.Get("User-Agent"))
	}))
	srv.EnableHTTP2 = h2
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

func TestFirefoxHTTPClientVerifiesCertificatesByDefault(t *testing.T) {
	srv := firefoxTestServer(t, true)
	c := newFirefoxHTTPClient(5*time.Second, nil, false)
	resp, err := c.Get(srv.URL)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected a certificate error against a self-signed server")
	}
}

func TestFirefoxHTTPClientSpeaksH2AndFallsBackToH1(t *testing.T) {
	for _, tc := range []struct {
		name  string
		h2    bool
		proto string
	}{{"h2", true, "HTTP/2.0"}, {"h1", false, "HTTP/1.1"}} {
		t.Run(tc.name, func(t *testing.T) {
			srv := firefoxTestServer(t, tc.h2)
			c := newFirefoxHTTPClient(5*time.Second, nil, true)
			for i := 0; i < 2; i++ {
				resp, err := c.Get(srv.URL)
				if err != nil {
					t.Fatalf("request %d: %v", i, err)
				}
				body, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				if got := resp.Header.Get("X-Proto"); got != tc.proto {
					t.Fatalf("request %d: proto = %q, want %q", i, got, tc.proto)
				}
				if string(body) != firefoxUserAgent {
					t.Fatalf("request %d: User-Agent = %q, want Firefox default", i, body)
				}
			}
		})
	}
}

func TestFirefoxHTTPClientPlainHTTPKeepsCallerHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("User-Agent"))
	}))
	defer srv.Close()
	c := newFirefoxHTTPClient(5*time.Second, nil, false)
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set("User-Agent", "custom-agent")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "custom-agent" {
		t.Fatalf("User-Agent = %q, want caller's value", body)
	}
	if c.Jar == nil {
		t.Fatal("expected a default cookie jar")
	}
}
