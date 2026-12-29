// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package navitime

// Firefox-impersonating HTTP client. Replaces github.com/enetx/surf, whose
// github.com/enetx/http3 dependency vanished with the enetx GitHub org and
// broke clean-cache `go install`. Adapts the current Printing Press
// chrome.go template to the Firefox identity this CLI was verified with:
// a uTLS Firefox ClientHello, HTTP/2 with an HTTP/1.1 fallback, CONNECT
// through HTTPS_PROXY/HTTP_PROXY, and certificate verification on unless
// the caller asks to skip it.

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
	"net/http/cookiejar"
	"net/url"
	"sync"
	"time"

	utls "github.com/refraction-networking/utls"
	"golang.org/x/net/http/httpproxy"
	"golang.org/x/net/http2"
)

const (
	firefoxMajor = "145"

	firefoxUserAgent      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:" + firefoxMajor + ".0) Gecko/20100101 Firefox/" + firefoxMajor + ".0"
	firefoxAccept         = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	firefoxAcceptLanguage = "en-US,en;q=0.5"

	firefoxHeaderTableSize = 65536

	firefoxIdleConnTimeout     = 90 * time.Second
	firefoxMaxIdleConnsPerHost = 32
)

var firefoxHelloID = utls.HelloFirefox_Auto

var firefoxALPN = []string{"h2", "http/1.1"}

var firefoxHeaders = []struct{ name, value string }{
	{"User-Agent", firefoxUserAgent},
	{"Accept", firefoxAccept},
	{"Accept-Language", firefoxAcceptLanguage},
}

// firefoxProxyFunc reads the environment on each dial so HTTPS_PROXY and
// NO_PROXY changes apply without rebuilding the client. Tests replace it
// because the environment form never proxies loopback addresses.
var firefoxProxyFunc = func() func(*url.URL) (*url.URL, error) {
	return httpproxy.FromEnvironment().ProxyFunc()
}

var errFirefoxNotH2 = errors.New("firefox transport: server did not negotiate h2")

// newFirefoxHTTPClient returns a client that presents Firefox's TLS fingerprint
// and default headers. A nil jar gets a fresh in-memory cookie jar. timeout
// bounds both the whole request and the wait for response headers.
func newFirefoxHTTPClient(timeout time.Duration, jar http.CookieJar, insecureSkipVerify bool) *http.Client {
	if jar == nil {
		jar, _ = cookiejar.New(nil)
	}
	var rt http.RoundTripper
	if t, err := newFirefoxTransport(timeout, insecureSkipVerify); err == nil {
		rt = firefoxHeaderTripper{next: t}
	} else {
		rt = firefoxHeaderTripper{next: http.DefaultTransport}
	}
	return &http.Client{Timeout: timeout, Jar: jar, Transport: rt}
}

// firefoxHeaderTripper fills in Firefox's default headers the caller did not
// set. It clones the request because RoundTrippers must not mutate input.
type firefoxHeaderTripper struct {
	next http.RoundTripper
}

func (t firefoxHeaderTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	if req.Header == nil {
		req.Header = http.Header{}
	}
	for _, h := range firefoxHeaders {
		if req.Header.Get(h.name) == "" {
			req.Header.Set(h.name, h.value)
		}
	}
	return t.next.RoundTrip(req)
}

// firefoxTransport tries HTTP/2 first and remembers hosts that only speak
// HTTP/1.1, so later requests to them skip the failed h2 attempt. Plain
// http:// requests use a stock transport that honors the proxy environment.
type firefoxTransport struct {
	h2    *http2.Transport
	h1    *http.Transport
	plain *http.Transport

	// headerTimeout bounds the wait for response headers on the HTTP/2
	// path; h1 and plain carry it as ResponseHeaderTimeout. Zero means no
	// header-only deadline.
	headerTimeout time.Duration

	mu      sync.Mutex
	h1Hosts map[string]bool
}

func newFirefoxTransport(timeout time.Duration, insecure bool) (*firefoxTransport, error) {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("firefox transport: http.DefaultTransport is not *http.Transport")
	}
	plain := base.Clone()
	plain.MaxIdleConnsPerHost = firefoxMaxIdleConnsPerHost
	plain.ResponseHeaderTimeout = timeout

	h1 := base.Clone()
	// firefoxDialTCP tunnels CONNECT itself so the Firefox ClientHello, not
	// crypto/tls, reaches the origin through a proxy.
	h1.Proxy = nil
	h1.ForceAttemptHTTP2 = false
	h1.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	h1.MaxIdleConnsPerHost = firefoxMaxIdleConnsPerHost
	h1.ResponseHeaderTimeout = timeout
	h1.DialTLSContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
		return firefoxDialTLS(ctx, addr, []string{"http/1.1"}, insecure)
	}
	h2 := &http2.Transport{
		DialTLSContext: func(ctx context.Context, _, addr string, _ *tls.Config) (net.Conn, error) {
			return firefoxDialH2(ctx, addr, insecure)
		},
		MaxEncoderHeaderTableSize: firefoxHeaderTableSize,
		MaxDecoderHeaderTableSize: firefoxHeaderTableSize,
		IdleConnTimeout:           firefoxIdleConnTimeout,
	}
	return &firefoxTransport{h2: h2, h1: h1, plain: plain, headerTimeout: timeout, h1Hosts: map[string]bool{}}, nil
}

// withResponseHeaderTimeout returns a copy of the client transport whose
// header-only deadline is d. Streaming callers drop http.Client.Timeout so
// long bodies can finish and rely on this to stop a server that never
// answers. The copy shares the HTTP/2 connection pool.
func (t firefoxHeaderTripper) withResponseHeaderTimeout(d time.Duration) http.RoundTripper {
	ct, ok := t.next.(*firefoxTransport)
	if !ok {
		return t
	}
	h1 := ct.h1.Clone()
	h1.ResponseHeaderTimeout = d
	plain := ct.plain.Clone()
	plain.ResponseHeaderTimeout = d
	return firefoxHeaderTripper{next: &firefoxTransport{h2: ct.h2, h1: h1, plain: plain, headerTimeout: d, h1Hosts: map[string]bool{}}}
}

func (t *firefoxTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" {
		return t.plain.RoundTrip(req)
	}
	host := req.URL.Host
	t.mu.Lock()
	useH1 := t.h1Hosts[host]
	t.mu.Unlock()
	if useH1 {
		return t.h1.RoundTrip(req)
	}
	resp, err := t.roundTripH2(req)
	if !errors.Is(err, errFirefoxNotH2) {
		return resp, err
	}
	t.mu.Lock()
	t.h1Hosts[host] = true
	t.mu.Unlock()
	return t.h1.RoundTrip(req)
}

// roundTripH2 cancels the request if headers do not arrive within
// headerTimeout, then hands the body a cancel-on-close so the deadline never
// cuts off a download that has started.
func (t *firefoxTransport) roundTripH2(req *http.Request) (*http.Response, error) {
	if t.headerTimeout <= 0 {
		return t.h2.RoundTrip(req)
	}
	ctx, cancel := context.WithCancel(req.Context())
	timer := time.AfterFunc(t.headerTimeout, cancel)
	resp, err := t.h2.RoundTrip(req.WithContext(ctx))
	fired := !timer.Stop()
	if err == nil && fired {
		_ = resp.Body.Close()
		err = context.Canceled
	}
	if err != nil {
		cancel()
		if fired && req.Context().Err() == nil && !errors.Is(err, errFirefoxNotH2) {
			return nil, fmt.Errorf("firefox transport: timeout awaiting response headers after %s: %w", t.headerTimeout, err)
		}
		return nil, err
	}
	resp.Body = &firefoxCancelOnClose{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

type firefoxCancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *firefoxCancelOnClose) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

func firefoxDialH2(ctx context.Context, addr string, insecure bool) (net.Conn, error) {
	conn, err := firefoxDialTLS(ctx, addr, firefoxALPN, insecure)
	if err != nil {
		return nil, err
	}
	if proto := conn.ConnectionState().NegotiatedProtocol; proto != "h2" {
		_ = conn.Close()
		return nil, fmt.Errorf("%w (got %q)", errFirefoxNotH2, proto)
	}
	return conn, nil
}

func firefoxDialTLS(ctx context.Context, addr string, alpn []string, insecure bool) (*utls.UConn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	raw, err := firefoxDialTCP(ctx, addr, insecure)
	if err != nil {
		return nil, err
	}
	spec, err := utls.UTLSIdToSpec(firefoxHelloID)
	if err != nil {
		_ = raw.Close()
		return nil, err
	}
	for _, ext := range spec.Extensions {
		if a, ok := ext.(*utls.ALPNExtension); ok {
			a.AlpnProtocols = alpn
		}
	}
	conn := utls.UClient(raw, &utls.Config{ServerName: host, InsecureSkipVerify: insecure}, utls.HelloCustom)
	if err := conn.ApplyPreset(&spec); err != nil {
		_ = raw.Close()
		return nil, err
	}
	if err := conn.HandshakeContext(ctx); err != nil {
		_ = raw.Close()
		return nil, err
	}
	return conn, nil
}

func firefoxDialTCP(ctx context.Context, addr string, insecure bool) (net.Conn, error) {
	var dialer net.Dialer
	proxyURL, err := firefoxProxyFunc()(&url.URL{Scheme: "https", Host: addr})
	if err != nil {
		return nil, err
	}
	if proxyURL == nil {
		return dialer.DialContext(ctx, "tcp", addr)
	}
	switch proxyURL.Scheme {
	case "http", "https":
	default:
		return nil, fmt.Errorf("firefox transport: unsupported proxy scheme %q", proxyURL.Scheme)
	}
	proxyAddr := proxyURL.Host
	if _, _, err := net.SplitHostPort(proxyAddr); err != nil {
		port := "80"
		if proxyURL.Scheme == "https" {
			port = "443"
		}
		proxyAddr = net.JoinHostPort(proxyAddr, port)
	}
	conn, err := dialer.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, err
	}
	if proxyURL.Scheme == "https" {
		host, _, splitErr := net.SplitHostPort(proxyAddr)
		if splitErr != nil {
			_ = conn.Close()
			return nil, splitErr
		}
		tlsConn := tls.Client(conn, &tls.Config{ServerName: host, InsecureSkipVerify: insecure})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, err
		}
		conn = tlsConn
	}
	br, err := firefoxProxyCONNECT(ctx, conn, addr, proxyURL)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &firefoxPrefixedConn{Conn: conn, r: br}, nil
}

func firefoxProxyCONNECT(ctx context.Context, conn net.Conn, addr string, proxyURL *url.URL) (*bufio.Reader, error) {
	var mu sync.Mutex
	armed := true
	stop := context.AfterFunc(ctx, func() {
		mu.Lock()
		defer mu.Unlock()
		if armed {
			_ = conn.SetDeadline(time.Now())
		}
	})
	defer func() {
		stop()
		mu.Lock()
		armed = false
		_ = conn.SetDeadline(time.Time{})
		mu.Unlock()
	}()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, err
		}
	}
	connect := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Opaque: addr},
		Host:   addr,
		Header: http.Header{},
	}
	if user := proxyURL.User; user != nil {
		password, _ := user.Password()
		connect.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user.Username()+":"+password)))
	}
	if err := connect.Write(conn); err != nil {
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, connect)
	if err != nil {
		return nil, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("firefox transport: proxy CONNECT returned %s", resp.Status)
	}
	return br, nil
}

// firefoxPrefixedConn keeps bytes the CONNECT response reader already
// buffered, which would otherwise be dropped with the raw TCP conn.
type firefoxPrefixedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *firefoxPrefixedConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}
