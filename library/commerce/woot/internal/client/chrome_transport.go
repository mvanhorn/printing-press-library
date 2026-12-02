// Copyright 2026 TheFabulousMoolah and contributors. Licensed under Apache-2.0. See LICENSE.

package client

// Chrome-impersonating HTTP client. Replaces github.com/enetx/surf, whose
// github.com/enetx/http3 dependency vanished with the enetx GitHub org and
// broke clean-cache `go install`. Mirrors the current Printing Press
// chrome.go template: a uTLS Chrome ClientHello, HTTP/2 with an HTTP/1.1
// fallback, CONNECT through HTTPS_PROXY/HTTP_PROXY, and certificate
// verification on unless the caller asks to skip it.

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
	"golang.org/x/net/publicsuffix"
)

const (
	chromeMajor = "145"

	chromeUserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + chromeMajor + ".0.0.0 Safari/537.36"
	chromeAccept          = "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7"
	chromeAcceptLanguage  = "en-US,en;q=0.9"
	chromeSecCHUA         = `"Not:A-Brand";v="99", "Google Chrome";v="` + chromeMajor + `", "Chromium";v="` + chromeMajor + `"`
	chromeSecCHUAMobile   = "?0"
	chromeSecCHUAPlatform = `"Windows"`

	// Chrome's flow-control windows exceed the 4 MiB the Go HTTP/2 stack
	// accepts, so they are deliberately left at stack defaults.
	chromeHeaderTableSize = 65536

	chromeIdleConnTimeout     = 90 * time.Second
	chromeMaxIdleConnsPerHost = 32
	chromeDefaultDialTimeout  = 30 * time.Second
)

var chromeHelloID = utls.HelloChrome_Auto

var chromeALPN = []string{"h2", "http/1.1"}

var chromeHeaders = []struct{ name, value string }{
	{"User-Agent", chromeUserAgent},
	{"Accept", chromeAccept},
	{"Accept-Language", chromeAcceptLanguage},
	{"sec-ch-ua", chromeSecCHUA},
	{"sec-ch-ua-mobile", chromeSecCHUAMobile},
	{"sec-ch-ua-platform", chromeSecCHUAPlatform},
}

// chromeProxyFunc reads the environment on each dial so HTTPS_PROXY and
// NO_PROXY changes apply without rebuilding the client. Tests replace it
// because the environment form never proxies loopback addresses.
var chromeProxyFunc = func() func(*url.URL) (*url.URL, error) {
	return httpproxy.FromEnvironment().ProxyFunc()
}

var errChromeNotH2 = errors.New("chrome transport: server did not negotiate h2")

// newChromeHTTPClient returns a client that presents Chrome's TLS fingerprint
// and default headers. A nil jar gets a fresh in-memory cookie jar. timeout
// bounds both the whole request and the wait for response headers.
func newChromeHTTPClient(timeout time.Duration, jar http.CookieJar, insecureSkipVerify bool) *http.Client {
	if jar == nil {
		jar, _ = cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	}
	var rt http.RoundTripper
	if t, err := newChromeTransport(timeout, insecureSkipVerify); err == nil {
		rt = chromeHeaderTripper{next: t}
	} else {
		rt = chromeHeaderTripper{next: http.DefaultTransport}
	}
	return &http.Client{Timeout: timeout, Jar: jar, Transport: rt}
}

// chromeHeaderTripper fills in Chrome's default headers the caller did not
// set. It clones the request because RoundTrippers must not mutate input.
type chromeHeaderTripper struct {
	next http.RoundTripper
}

func (t chromeHeaderTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	if req.Header == nil {
		req.Header = http.Header{}
	}
	for _, h := range chromeHeaders {
		if req.Header.Get(h.name) == "" {
			req.Header.Set(h.name, h.value)
		}
	}
	return t.next.RoundTrip(req)
}

// chromeTransport tries HTTP/2 first and remembers hosts that only speak
// HTTP/1.1, so later requests to them skip the failed h2 attempt. Plain
// http:// requests use a stock transport that honors the proxy environment.
type chromeTransport struct {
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

func newChromeTransport(timeout time.Duration, insecure bool) (*chromeTransport, error) {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("chrome transport: http.DefaultTransport is not *http.Transport")
	}
	// Connection pools can detach dials from request cancellation. Give the
	// complete TCP/CONNECT/TLS phase its own finite lifetime.
	dialTimeout := timeout
	if dialTimeout <= 0 {
		dialTimeout = chromeDefaultDialTimeout
	}
	plain := base.Clone()
	plain.MaxIdleConnsPerHost = chromeMaxIdleConnsPerHost
	plain.ResponseHeaderTimeout = timeout

	h1 := base.Clone()
	// chromeDialTCP tunnels CONNECT itself so the Chrome ClientHello, not
	// crypto/tls, reaches the origin through a proxy.
	h1.Proxy = nil
	h1.ForceAttemptHTTP2 = false
	h1.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	h1.MaxIdleConnsPerHost = chromeMaxIdleConnsPerHost
	h1.ResponseHeaderTimeout = timeout
	h1.DialTLSContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, dialTimeout)
		defer cancel()
		return chromeDialTLS(ctx, addr, []string{"http/1.1"}, insecure)
	}
	h2 := &http2.Transport{
		DialTLSContext: func(ctx context.Context, _, addr string, _ *tls.Config) (net.Conn, error) {
			ctx, cancel := context.WithTimeout(ctx, dialTimeout)
			defer cancel()
			return chromeDialH2(ctx, addr, insecure)
		},
		MaxEncoderHeaderTableSize: chromeHeaderTableSize,
		MaxDecoderHeaderTableSize: chromeHeaderTableSize,
		IdleConnTimeout:           chromeIdleConnTimeout,
	}
	return &chromeTransport{h2: h2, h1: h1, plain: plain, headerTimeout: timeout, h1Hosts: map[string]bool{}}, nil
}

// withResponseHeaderTimeout returns a copy of the client transport whose
// header-only deadline is d. Streaming callers drop http.Client.Timeout so
// long bodies can finish and rely on this to stop a server that never
// answers. The copy shares the HTTP/2 connection pool.
func (t chromeHeaderTripper) withResponseHeaderTimeout(d time.Duration) http.RoundTripper {
	ct, ok := t.next.(*chromeTransport)
	if !ok {
		return t
	}
	h1 := ct.h1.Clone()
	h1.ResponseHeaderTimeout = d
	plain := ct.plain.Clone()
	plain.ResponseHeaderTimeout = d
	return chromeHeaderTripper{next: &chromeTransport{h2: ct.h2, h1: h1, plain: plain, headerTimeout: d, h1Hosts: map[string]bool{}}}
}

func (t *chromeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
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
	if !errors.Is(err, errChromeNotH2) {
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
func (t *chromeTransport) roundTripH2(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancel(req.Context())
	var timer *time.Timer
	if t.headerTimeout > 0 {
		timer = time.AfterFunc(t.headerTimeout, cancel)
	}
	type result struct {
		resp *http.Response
		err  error
	}
	results := make(chan result)
	// x/net's shared dial wait does not select on each follower's context.
	// Return on cancellation and close any response that arrives afterward.
	go func() {
		resp, err := t.h2.RoundTrip(req.WithContext(ctx))
		select {
		case results <- result{resp, err}:
		case <-ctx.Done():
			if resp != nil {
				_ = resp.Body.Close()
			}
		}
	}()
	var resp *http.Response
	var err error
	select {
	case completed := <-results:
		resp, err = completed.resp, completed.err
	case <-ctx.Done():
		err = ctx.Err()
	}
	fired := timer != nil && !timer.Stop()
	if err == nil && (fired || ctx.Err() != nil) {
		_ = resp.Body.Close()
		err = ctx.Err()
		if err == nil {
			err = context.Canceled
		}
	}
	if err != nil {
		cancel()
		if fired && req.Context().Err() == nil && !errors.Is(err, errChromeNotH2) {
			return nil, fmt.Errorf("chrome transport: timeout awaiting response headers after %s: %w", t.headerTimeout, err)
		}
		return nil, err
	}
	resp.Body = &chromeCancelOnClose{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

type chromeCancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *chromeCancelOnClose) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

func chromeDialH2(ctx context.Context, addr string, insecure bool) (net.Conn, error) {
	conn, err := chromeDialTLS(ctx, addr, chromeALPN, insecure)
	if err != nil {
		return nil, err
	}
	if proto := conn.ConnectionState().NegotiatedProtocol; proto != "h2" {
		_ = conn.Close()
		return nil, fmt.Errorf("%w (got %q)", errChromeNotH2, proto)
	}
	return conn, nil
}

func chromeDialTLS(ctx context.Context, addr string, alpn []string, insecure bool) (*utls.UConn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	raw, err := chromeDialTCP(ctx, addr, insecure)
	if err != nil {
		return nil, err
	}
	spec, err := utls.UTLSIdToSpec(chromeHelloID)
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

func chromeDialTCP(ctx context.Context, addr string, insecure bool) (net.Conn, error) {
	var dialer net.Dialer
	proxyURL, err := chromeProxyFunc()(&url.URL{Scheme: "https", Host: addr})
	if err != nil {
		return nil, err
	}
	if proxyURL == nil {
		return dialer.DialContext(ctx, "tcp", addr)
	}
	switch proxyURL.Scheme {
	case "http", "https":
	default:
		return nil, fmt.Errorf("chrome transport: unsupported proxy scheme %q", proxyURL.Scheme)
	}
	proxyAddr := proxyURL.Host
	if _, _, err := net.SplitHostPort(proxyAddr); err != nil {
		port := "80"
		if proxyURL.Scheme == "https" {
			port = "443"
		}
		proxyAddr = net.JoinHostPort(proxyURL.Hostname(), port)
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
	br, err := chromeProxyCONNECT(ctx, conn, addr, proxyURL)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &chromePrefixedConn{Conn: conn, r: br}, nil
}

func chromeProxyCONNECT(ctx context.Context, conn net.Conn, addr string, proxyURL *url.URL) (*bufio.Reader, error) {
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
		return nil, fmt.Errorf("chrome transport: proxy CONNECT returned %s", resp.Status)
	}
	return br, nil
}

// chromePrefixedConn keeps bytes the CONNECT response reader already
// buffered, which would otherwise be dropped with the raw TCP conn.
type chromePrefixedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *chromePrefixedConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}
