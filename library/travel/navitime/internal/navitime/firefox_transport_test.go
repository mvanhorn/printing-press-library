// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package navitime

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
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

func TestFirefoxHTTPClientHeaderTimeoutWithoutClientTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stall" {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		time.Sleep(600 * time.Millisecond)
		_, _ = io.WriteString(w, "slow body")
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	defer close(release)

	base := newFirefoxHTTPClient(0, nil, true)
	streaming := &http.Client{
		Jar:       base.Jar,
		Transport: base.Transport.(firefoxHeaderTripper).withResponseHeaderTimeout(300 * time.Millisecond),
	}

	start := time.Now()
	resp, err := streaming.Get(srv.URL + "/stall")
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected a header timeout from a server that never answers")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("header timeout took %s", elapsed)
	}

	resp, err = streaming.Get(srv.URL + "/slow-body")
	if err != nil {
		t.Fatalf("slow body after prompt headers: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != "slow body" {
		t.Fatalf("body = %q, err = %v; the header deadline must not cut off the download", body, err)
	}
	if resp.ProtoMajor != 2 {
		t.Fatalf("proto = %s, want HTTP/2", resp.Proto)
	}
}

// firefoxTestProxy is a minimal CONNECT proxy. status is the reply to
// CONNECT; stall makes it read the request and never answer.
func firefoxTestProxy(t *testing.T, status int, stall bool) (*url.URL, *atomic.Value) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var auth atomic.Value
	auth.Store("")
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				br := bufio.NewReader(conn)
				req, err := http.ReadRequest(br)
				if err != nil || req.Method != http.MethodConnect {
					return
				}
				auth.Store(req.Header.Get("Proxy-Authorization"))
				if stall {
					_, _ = io.Copy(io.Discard, br)
					return
				}
				if status != http.StatusOK {
					_, _ = fmt.Fprintf(conn, "HTTP/1.1 %d %s\r\n\r\n", status, http.StatusText(status))
					return
				}
				upstream, err := net.Dial("tcp", req.Host)
				if err != nil {
					return
				}
				defer upstream.Close()
				_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
				go func() { _, _ = io.Copy(upstream, br) }()
				_, _ = io.Copy(conn, upstream)
			}(conn)
		}
	}()
	return &url.URL{Scheme: "http", Host: ln.Addr().String()}, &auth
}

func withFirefoxTestProxy(t *testing.T, proxyURL *url.URL) {
	t.Helper()
	prev := firefoxProxyFunc
	firefoxProxyFunc = func() func(*url.URL) (*url.URL, error) {
		return func(*url.URL) (*url.URL, error) { return proxyURL, nil }
	}
	t.Cleanup(func() { firefoxProxyFunc = prev })
}

func TestFirefoxHTTPClientTunnelsThroughProxyWithCredentials(t *testing.T) {
	srv := firefoxTestServer(t, true)
	proxyURL, auth := firefoxTestProxy(t, http.StatusOK, false)
	proxyURL.User = url.UserPassword("user", "secret")
	withFirefoxTestProxy(t, proxyURL)

	resp, err := newFirefoxHTTPClient(5*time.Second, nil, true).Get(srv.URL)
	if err != nil {
		t.Fatalf("request through proxy: %v", err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("X-Proto"); got != "HTTP/2.0" {
		t.Fatalf("proto through tunnel = %q, want HTTP/2.0", got)
	}
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:secret"))
	if got := auth.Load().(string); got != want {
		t.Fatalf("Proxy-Authorization = %q, want %q", got, want)
	}
}

func TestFirefoxHTTPClientReportsRejectedTunnel(t *testing.T) {
	srv := firefoxTestServer(t, true)
	proxyURL, _ := firefoxTestProxy(t, http.StatusProxyAuthRequired, false)
	withFirefoxTestProxy(t, proxyURL)

	resp, err := newFirefoxHTTPClient(5*time.Second, nil, true).Get(srv.URL)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected an error when the proxy refuses CONNECT")
	}
	if !strings.Contains(err.Error(), "proxy CONNECT returned") {
		t.Fatalf("error = %v, want the proxy status", err)
	}
}

func TestFirefoxHTTPClientStalledProxyHonorsCancellation(t *testing.T) {
	srv := firefoxTestServer(t, true)
	proxyURL, _ := firefoxTestProxy(t, http.StatusOK, true)
	withFirefoxTestProxy(t, proxyURL)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	start := time.Now()
	resp, err := newFirefoxHTTPClient(0, nil, true).Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected an error from a proxy that never answers CONNECT")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("cancellation took %s", elapsed)
	}
}
