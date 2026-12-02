// Copyright 2026 TheFabulousMoolah and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func chromeTestServer(t *testing.T, h2 bool) *httptest.Server {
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

func TestChromeHTTPClientVerifiesCertificatesByDefault(t *testing.T) {
	srv := chromeTestServer(t, true)
	c := newChromeHTTPClient(5*time.Second, nil, false)
	resp, err := c.Get(srv.URL)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected a certificate error against a self-signed server")
	}
}

func TestChromeHTTPClientSpeaksH2AndFallsBackToH1(t *testing.T) {
	for _, tc := range []struct {
		name  string
		h2    bool
		proto string
	}{{"h2", true, "HTTP/2.0"}, {"h1", false, "HTTP/1.1"}} {
		t.Run(tc.name, func(t *testing.T) {
			srv := chromeTestServer(t, tc.h2)
			c := newChromeHTTPClient(5*time.Second, nil, true)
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
				if string(body) != chromeUserAgent {
					t.Fatalf("request %d: User-Agent = %q, want Chrome default", i, body)
				}
			}
		})
	}
}

func TestChromeHTTPClientPlainHTTPKeepsCallerHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("User-Agent"))
	}))
	defer srv.Close()
	c := newChromeHTTPClient(5*time.Second, nil, false)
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

func TestChromeHTTPClientHeaderTimeoutWithoutClientTimeout(t *testing.T) {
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

	base := newChromeHTTPClient(0, nil, true)
	streaming := &http.Client{
		Jar:       base.Jar,
		Transport: base.Transport.(chromeHeaderTripper).withResponseHeaderTimeout(300 * time.Millisecond),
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

// chromeTestProxy is a minimal CONNECT proxy. status is the reply to
// CONNECT; stall makes it read the request and never answer.
func chromeTestProxy(t *testing.T, status int, stall bool) (*url.URL, *atomic.Value) {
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

func withChromeTestProxy(t *testing.T, proxyURL *url.URL) {
	t.Helper()
	prev := chromeProxyFunc
	chromeProxyFunc = func() func(*url.URL) (*url.URL, error) {
		return func(*url.URL) (*url.URL, error) { return proxyURL, nil }
	}
	t.Cleanup(func() { chromeProxyFunc = prev })
}

func TestChromeHTTPClientTunnelsThroughProxyWithCredentials(t *testing.T) {
	srv := chromeTestServer(t, true)
	proxyURL, auth := chromeTestProxy(t, http.StatusOK, false)
	proxyURL.User = url.UserPassword("user", "secret")
	withChromeTestProxy(t, proxyURL)

	resp, err := newChromeHTTPClient(5*time.Second, nil, true).Get(srv.URL)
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

func TestChromeHTTPClientReportsRejectedTunnel(t *testing.T) {
	srv := chromeTestServer(t, true)
	proxyURL, _ := chromeTestProxy(t, http.StatusProxyAuthRequired, false)
	withChromeTestProxy(t, proxyURL)

	resp, err := newChromeHTTPClient(5*time.Second, nil, true).Get(srv.URL)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected an error when the proxy refuses CONNECT")
	}
	if !strings.Contains(err.Error(), "proxy CONNECT returned") {
		t.Fatalf("error = %v, want the proxy status", err)
	}
}

func TestChromeHTTPClientStalledProxyHonorsCancellation(t *testing.T) {
	srv := chromeTestServer(t, true)
	proxyURL, _ := chromeTestProxy(t, http.StatusOK, true)
	withChromeTestProxy(t, proxyURL)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	start := time.Now()
	resp, err := newChromeHTTPClient(0, nil, true).Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected an error from a proxy that never answers CONNECT")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("cancellation took %s", elapsed)
	}
}

func TestChromeDefaultCookieJarRejectsPublicSuffixCookies(t *testing.T) {
	c := newChromeHTTPClient(time.Second, nil, false)
	first, _ := url.Parse("https://first.cloudfront.net/")
	second, _ := url.Parse("https://second.cloudfront.net/")
	c.Jar.SetCookies(first, []*http.Cookie{{Name: "tenant", Value: "first", Domain: "cloudfront.net"}})
	if got := c.Jar.Cookies(second); len(got) != 0 {
		t.Fatalf("cross-tenant public-suffix cookies accepted: %v", got)
	}
	c.Jar.SetCookies(first, []*http.Cookie{{Name: "host", Value: "first"}})
	if len(c.Jar.Cookies(first)) != 1 || len(c.Jar.Cookies(second)) != 0 {
		t.Fatal("host-only cookies must remain isolated and usable")
	}
}

func TestChromeIPv6ProxyWithoutPortUsesValidAddress(t *testing.T) {
	for _, scheme := range []string{"http", "https"} {
		t.Run(scheme, func(t *testing.T) {
			withChromeTestProxy(t, &url.URL{Scheme: scheme, Host: "[::1]"})
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			_, err := chromeDialTCP(ctx, "origin.example:443", false)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("valid proxy address must reach canceled dial, got %v", err)
			}
		})
	}
}

func TestChromeDetachedTLSHandshakeHasFiniteTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			accepted <- conn
		}
	}()
	transport, err := newChromeTransport(100*time.Millisecond, false)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		conn, err := transport.h1.DialTLSContext(context.Background(), "tcp", ln.Addr().String())
		if err == nil && conn != nil {
			_ = conn.Close()
		}
		done <- err
	}()
	select {
	case conn := <-accepted:
		defer conn.Close()
	case <-time.After(time.Second):
		t.Fatal("dial did not reach local listener")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("stalled TLS handshake error = %v, want its dial deadline", err)
		}
	case <-time.After(time.Second):
		t.Fatal("detached TLS handshake outlived its configured timeout")
	}
}

func TestChromeH2FollowerCancellationDoesNotWaitForSharedDial(t *testing.T) {
	transport, err := newChromeTransport(0, false)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	var once sync.Once
	transport.h2.DialTLSContext = func(context.Context, string, string, *tls.Config) (net.Conn, error) {
		once.Do(func() { close(started) })
		<-release
		return nil, errors.New("test dial released")
	}
	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	defer cancelLeader()
	leader, _ := http.NewRequestWithContext(leaderCtx, http.MethodGet, "https://example.invalid/", nil)
	go func() {
		resp, _ := transport.RoundTrip(leader)
		if resp != nil {
			_ = resp.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("leader dial did not start")
	}
	followerCtx, cancelFollower := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancelFollower()
	follower, _ := http.NewRequestWithContext(followerCtx, http.MethodGet, "https://example.invalid/", nil)
	done := make(chan error, 1)
	go func() {
		resp, err := transport.RoundTrip(follower)
		if resp != nil {
			_ = resp.Body.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("follower error = %v, want its own deadline", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled follower remained blocked on another request's dial")
	}
}
