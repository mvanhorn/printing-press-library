package flowrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Tokens are the per-session values the Flow app shell embeds in
// WIZ_global_data: `at` (SNlM0e, the CSRF token batchexecute requires),
// the session id (FdrFJe) and the build label (cfb2h).
type Tokens struct {
	At  string
	SID string
	BL  string
}

var wizRE = map[string]*regexp.Regexp{
	"SNlM0e": regexp.MustCompile(`"SNlM0e":"([^"]+)"`),
	"FdrFJe": regexp.MustCompile(`"FdrFJe":"([^"]+)"`),
	"cfb2h":  regexp.MustCompile(`"cfb2h":"([^"]+)"`),
}

// ErrSignedOut means the app shell came back without an `at` token: the
// cookies are missing, expired or for a signed-out session.
var ErrSignedOut = errors.New("flow.google.com served the signed-out page: the Google session cookies are missing or expired; run `flow-pp-cli auth login --browser` (or `auth login --cookies-file <file>`) again")

// ScrapeTokens reads the shell tokens out of the flow.google.com HTML.
func ScrapeTokens(html string) (Tokens, error) {
	get := func(k string) string {
		if m := wizRE[k].FindStringSubmatch(html); len(m) == 2 {
			return m[1]
		}
		return ""
	}
	t := Tokens{At: get("SNlM0e"), SID: get("FdrFJe"), BL: get("cfb2h")}
	if t.At == "" {
		return t, ErrSignedOut
	}
	return t, nil
}

// Transport rewrites the generated client's JSON requests to the
// batchexecute endpoint into Flow's real wire format and rewrites the reply
// into plain JSON. Requests to any other host or path pass through.
//
// The generated command sends POST <BatchPath>?rpcids=<id>[&pp_op=<op>]
// with a JSON body of named inputs (and positional ids as query params).
// Transport sits below http.Client, so the cookie jar has already attached
// the Google session cookies to the request it receives.
type Transport struct {
	Base http.RoundTripper
	// Host is the host to intercept; flow.google.com unless a test overrides it.
	Host string
	// Jar is the client's cookie jar. With it, the app-shell GET follows
	// Google's sign-in redirect (which mints the flow.google.com OSID cookie)
	// and every request reads its cookies from the jar. Without it the
	// incoming Cookie header is copied and redirects are not followed.
	Jar http.CookieJar
	// OnResult, when set, sees every successful normalized reply. The CLI
	// uses it to keep local credit snapshots and media status history, which
	// the charge audit and spend rollups read. Errors it hits are its own.
	OnResult func(rpcid, op string, in map[string]any, normalized []byte)

	// Limiter paces this transport's own outbound calls (the app-shell GET
	// and the batchexecute POST) and backs off when Flow throttles. The
	// generated client keeps its own limiter in front of this one.
	Limiter *cliutil.AdaptiveLimiter

	mu     sync.Mutex
	tokens *Tokens
	reqid  int
	// shellMu makes app-shell loads single-flight without holding mu
	// across the network call.
	shellMu sync.Mutex
}

// NewTransport wraps base.
func NewTransport(base http.RoundTripper) *Transport {
	if base == nil {
		base = http.DefaultTransport
	}
	return &Transport{Base: base, Host: "flow.google.com", reqid: 100000, Limiter: cliutil.NewAdaptiveLimiter(2.0)}
}

func (t *Transport) intercepts(req *http.Request) bool {
	if req.Method != http.MethodPost || req.URL.Path != BatchPath || req.URL.Host != t.Host {
		return false
	}
	if req.URL.Scheme != "https" {
		return false
	}
	if req.URL.Query().Get("rpcids") == "" {
		return false
	}
	// A body that is already form-encoded is a raw batchexecute call: pass it.
	return !strings.HasPrefix(req.Header.Get("Content-Type"), "application/x-www-form-urlencoded")
}

// plaintextBatch reports a batchexecute POST to the Flow host over plain
// http: the session cookies and the `at` token would travel unencrypted.
func (t *Transport) plaintextBatch(req *http.Request) bool {
	return req.Method == http.MethodPost && req.URL.Path == BatchPath && req.URL.Host == t.Host && req.URL.Scheme != "https"
}

// ambiguousWriteMsg is the answer for a write rpc whose outcome is unknown
// once the POST left: Flow may have applied it.
const ambiguousWriteMsg = "outcome unknown: the request may have been applied; check `projects list` / `media list` before retrying"

// ambiguousWrite is a synthetic HTTP 502 for a write whose outcome cannot be
// told from the reply. Not 409: --idempotent turns a 409 into a successful
// "already exists" no-op. The client does not retry a 5xx POST without an
// idempotency key, so the write is never replayed.
func ambiguousWrite(req *http.Request, rpcid, detail string, cookies []string) *http.Response {
	msg := ambiguousWriteMsg
	if detail != "" {
		msg = fmt.Sprintf("%s (%s: %s)", ambiguousWriteMsg, rpcid, detail)
	}
	return synthetic(req, http.StatusBadGateway, errorBody(2, msg), cookies)
}

// RoundTrip implements http.RoundTripper.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.plaintextBatch(req) {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return synthetic(req, http.StatusBadRequest, errorBody(3, "refusing a batchexecute call to "+t.Host+" over plain http; use https"), nil), nil
	}
	if !t.intercepts(req) {
		return t.Base.RoundTrip(req)
	}
	q := req.URL.Query()
	rpcid, op := q.Get("rpcids"), q.Get("pp_op")
	write := IsWrite(rpcid)
	in := map[string]any{}
	if req.Body != nil {
		raw, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, &in); err != nil {
				return synthetic(req, http.StatusBadRequest, errorBody(3, "request body is not a JSON object: "+err.Error()), nil), nil
			}
		}
	}
	for k, vs := range q {
		if k == "rpcids" || k == "pp_op" || len(vs) == 0 {
			continue
		}
		if _, set := in[k]; !set {
			in[k] = vs[0]
		}
	}
	args, err := BuildArgs(rpcid, op, in)
	if err != nil {
		return synthetic(req, http.StatusBadRequest, errorBody(3, err.Error()), nil), nil
	}
	tok, err := t.shellTokens(req)
	if err != nil {
		if errors.Is(err, ErrSignedOut) {
			return synthetic(req, http.StatusUnauthorized, errorBody(16, err.Error()), nil), nil
		}
		return nil, err
	}
	status, header, body, err := t.exchange(req, rpcid, args, tok)
	if err == nil && status == http.StatusBadRequest && !write {
		// A stale `at` answers 400: re-read the shell once and retry a read.
		t.forget(tok)
		fresh, terr := t.shellTokens(req)
		if terr != nil {
			if errors.Is(terr, ErrSignedOut) {
				return synthetic(req, http.StatusUnauthorized, errorBody(16, terr.Error()), nil), nil
			}
			return nil, terr
		}
		tok = fresh
		status, header, body, err = t.exchange(req, rpcid, args, tok)
	}
	if err != nil {
		if write && !errors.Is(err, ErrNotSent) {
			return ambiguousWrite(req, rpcid, err.Error(), nil), nil
		}
		return nil, err
	}
	cookies := header.Values("Set-Cookie")
	if status == http.StatusTooManyRequests && t.Limiter != nil {
		t.Limiter.OnRateLimit()
	}
	if status != http.StatusOK {
		if status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusBadRequest {
			t.forget(tok) // a stale `at` answers 400/401; the next call re-reads the shell
		}
		if write && status >= 500 {
			return ambiguousWrite(req, rpcid, fmt.Sprintf("HTTP %d", status), cookies), nil
		}
		code := 13
		msg := fmt.Sprintf("flow.google.com answered HTTP %d to %s", status, rpcid)
		switch status {
		case http.StatusUnauthorized, http.StatusForbidden:
			code = 16
			msg += ": the Google session is not accepted; log in again with `auth login`"
		case http.StatusTooManyRequests:
			code = 8
			msg += ": Flow is throttling this account; wait before retrying"
		}
		out := synthetic(req, status, errorBody(code, msg), cookies)
		if ra := header.Get("Retry-After"); ra != "" {
			out.Header.Set("Retry-After", ra)
		}
		return out, nil
	}
	frames, err := ParseFrames(body)
	if err != nil {
		t.limiterSuccess()
		if write {
			return ambiguousWrite(req, rpcid, err.Error(), cookies), nil
		}
		return synthetic(req, http.StatusBadGateway, errorBody(13, err.Error()), cookies), nil
	}
	payload, err := Find(frames, rpcid)
	if err != nil {
		var re *RPCError
		if errors.As(err, &re) {
			if re.Code == 8 {
				if t.Limiter != nil {
					t.Limiter.OnRateLimit()
				}
			} else {
				t.limiterSuccess()
			}
			if write && re.NoCode {
				return ambiguousWrite(req, rpcid, "error frame without a status code", cookies), nil
			}
			msg := re.Error()
			switch re.Code {
			case 8:
				msg += ": Flow is throttling this account (the unusual-activity window is about 20 minutes); wait before retrying"
			case 16:
				t.forget(tok)
			}
			return synthetic(req, HTTPStatusForCode(re.Code), errorBody(re.Code, msg), cookies), nil
		}
		t.limiterSuccess()
		if write {
			return ambiguousWrite(req, rpcid, err.Error(), cookies), nil
		}
		return synthetic(req, http.StatusBadGateway, errorBody(13, err.Error()), cookies), nil
	}
	t.limiterSuccess()
	norm, err := Normalize(rpcid, op, payload, in)
	if err != nil {
		var re *RPCError
		if errors.As(err, &re) {
			return synthetic(req, HTTPStatusForCode(re.Code), errorBody(re.Code, re.Error()), cookies), nil
		}
		if write {
			return ambiguousWrite(req, rpcid, err.Error(), cookies), nil
		}
		return synthetic(req, http.StatusBadGateway, errorBody(13, err.Error()), cookies), nil
	}
	out, err := json.Marshal(norm)
	if err != nil {
		return nil, err
	}
	if t.OnResult != nil && !resultHookSkipped(req.Context()) {
		t.OnResult(rpcid, op, in, out)
	}
	return synthetic(req, http.StatusOK, out, cookies), nil
}

func (t *Transport) limiterSuccess() {
	if t.Limiter != nil {
		t.Limiter.OnSuccess()
	}
}

// exchange sends one batchexecute POST and reads the whole reply. A non-nil
// error means the reply could not be read (the POST may still have left).
func (t *Transport) exchange(orig *http.Request, rpcid string, args any, tok Tokens) (int, http.Header, []byte, error) {
	resp, err := t.post(orig, rpcid, args, tok)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
	if err != nil {
		return 0, nil, nil, fmt.Errorf("reading the batchexecute reply: %w", err)
	}
	return resp.StatusCode, resp.Header, body, nil
}

// forget drops the cached tokens, but only when they are still the ones the
// failed call used: a concurrent caller may already have fetched fresh ones.
func (t *Transport) forget(used Tokens) {
	t.mu.Lock()
	if t.tokens != nil && t.tokens.At == used.At {
		t.tokens = nil
	}
	t.mu.Unlock()
}

func (t *Transport) cachedTokens() (Tokens, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tokens == nil {
		return Tokens{}, false
	}
	return *t.tokens, true
}

// shellTokens returns the cached tokens or loads the app shell for fresh
// ones. Loads are single-flight (shellMu) and t.mu is never held across
// the network call.
func (t *Transport) shellTokens(orig *http.Request) (Tokens, error) {
	if tok, ok := t.cachedTokens(); ok {
		return tok, nil
	}
	t.shellMu.Lock()
	defer t.shellMu.Unlock()
	if tok, ok := t.cachedTokens(); ok {
		return tok, nil // another caller loaded it while we waited
	}
	tok, err := t.loadShell(orig)
	if err != nil {
		return Tokens{}, err
	}
	t.mu.Lock()
	t.tokens = &tok
	t.mu.Unlock()
	return tok, nil
}

func (t *Transport) loadShell(orig *http.Request) (Tokens, error) {
	shellURL := *orig.URL
	shellURL.Path, shellURL.RawQuery = "/", ""
	req, err := http.NewRequestWithContext(orig.Context(), http.MethodGet, shellURL.String(), nil) // #nosec G704 -- orig is a request RoundTrip intercepted only for https batchexecute calls to t.Host; path and query are reset to the app shell
	if err != nil {
		return Tokens{}, err
	}
	copyHeader(req.Header, orig.Header, "User-Agent", "Accept-Language")
	if t.Jar == nil {
		copyHeader(req.Header, orig.Header, "Cookie")
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Site", "none")
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	if t.Limiter != nil {
		if err := t.Limiter.Wait(orig.Context()); err != nil {
			return Tokens{}, err
		}
	}
	var resp *http.Response
	if t.Jar != nil {
		hc := &http.Client{Transport: t.Base, Jar: t.Jar, CheckRedirect: shellRedirectPolicy}
		resp, err = hc.Do(req) // #nosec G704 -- same intercepted Flow host; redirects are limited to Google hosts by shellRedirectPolicy
	} else {
		resp, err = t.Base.RoundTrip(req)
	}
	if err != nil {
		return Tokens{}, fmt.Errorf("loading the flow.google.com app shell: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		if t.Limiter != nil {
			t.Limiter.OnRateLimit()
		}
		return Tokens{}, &cliutil.RateLimitError{URL: shellURL.String(), RetryAfter: cliutil.RetryAfter(resp)}
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		t.limiterSuccess()
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return Tokens{}, ErrSignedOut // a redirect to accounts.google.com
	}
	// Redirects ended somewhere else (a sign-in or consent page on another
	// Google host): whatever it serves is not the Flow app shell.
	if resp.Request != nil && resp.Request.URL != nil && resp.Request.URL.Host != t.Host {
		return Tokens{}, ErrSignedOut
	}
	if resp.StatusCode != http.StatusOK {
		return Tokens{}, fmt.Errorf("flow.google.com app shell answered HTTP %d", resp.StatusCode)
	}
	html, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return Tokens{}, err
	}
	return ScrapeTokens(string(html))
}

// ErrNotSent marks a batchexecute POST that failed before any of it was
// written (limiter wait cancelled, encoding, request build, or a dial/DNS
// failure): a write that fails this way was certainly not applied.
var ErrNotSent = errors.New("request not sent")

type notSentError struct{ err error }

func (e *notSentError) Error() string { return e.err.Error() }
func (e *notSentError) Unwrap() []error {
	return []error{ErrNotSent, e.err}
}

func notSent(err error) error { return &notSentError{err: err} }

// isDialError reports a failure to open the connection (refused, DNS,
// unreachable): nothing of the request was written.
func isDialError(err error) bool {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

type resultHookKey struct{}

// WithoutResultHook returns a context whose calls skip Transport.OnResult:
// for a caller that records the reply itself, so it is stored once.
func WithoutResultHook(ctx context.Context) context.Context {
	return context.WithValue(ctx, resultHookKey{}, true)
}

func resultHookSkipped(ctx context.Context) bool {
	skip, _ := ctx.Value(resultHookKey{}).(bool)
	return skip
}

// post sends one batchexecute POST. An error wrapping ErrNotSent means no
// byte of the request left; any other error may follow a sent request.
func (t *Transport) post(orig *http.Request, rpcid string, args any, tok Tokens) (*http.Response, error) {
	if t.Limiter != nil {
		if err := t.Limiter.Wait(orig.Context()); err != nil {
			return nil, notSent(err)
		}
	}
	freq, err := EncodeFReq(rpcid, args)
	if err != nil {
		return nil, notSent(err)
	}
	t.mu.Lock()
	t.reqid += 100000
	reqid := t.reqid
	t.mu.Unlock()
	u := *orig.URL
	qs := url.Values{}
	qs.Set("rpcids", rpcid)
	qs.Set("source-path", "/")
	if tok.BL != "" {
		qs.Set("bl", tok.BL)
	}
	if tok.SID != "" {
		qs.Set("f.sid", tok.SID)
	}
	qs.Set("hl", "en")
	qs.Set("_reqid", strconv.Itoa(reqid))
	qs.Set("rt", "c")
	u.RawQuery = qs.Encode()
	form := url.Values{}
	form.Set("f.req", freq)
	form.Set("at", tok.At)
	// wrote records whether the transport finished writing the request; a
	// dial failure with nothing written is the only RoundTrip error that
	// proves the POST did not leave.
	var wrote bool
	var wroteMu sync.Mutex
	ctx := httptrace.WithClientTrace(orig.Context(), &httptrace.ClientTrace{
		WroteRequest: func(httptrace.WroteRequestInfo) {
			wroteMu.Lock()
			wrote = true
			wroteMu.Unlock()
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(form.Encode())) // #nosec G704 -- u copies the intercepted batchexecute URL (host == t.Host, https only); only the query is rebuilt
	if err != nil {
		return nil, notSent(err)
	}
	copyHeader(req.Header, orig.Header, "User-Agent", "Accept-Language")
	if t.Jar != nil {
		for _, c := range t.Jar.Cookies(req.URL) {
			req.AddCookie(c)
		}
	} else {
		copyHeader(req.Header, orig.Header, "Cookie")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	req.Header.Set("X-Same-Domain", "1")
	origin := u.Scheme + "://" + u.Host
	req.Header.Set("Origin", origin)
	req.Header.Set("Referer", origin+"/")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	resp, err := t.Base.RoundTrip(req)
	if err != nil {
		wroteMu.Lock()
		sent := wrote
		wroteMu.Unlock()
		if !sent && isDialError(err) {
			return nil, notSent(err)
		}
		return nil, err
	}
	return resp, nil
}

// shellRedirectPolicy is the app-shell GET's redirect check (a variable so
// tests can allow a hop between two local servers).
var shellRedirectPolicy = googleOnlyRedirects

// googleOnlyRedirects lets the shell GET follow Google's sign-in hop
// (accounts.google.com sets OSID and sends the browser back) and nothing else.
func googleOnlyRedirects(req *http.Request, via []*http.Request) error {
	if len(via) >= 8 {
		return errors.New("too many redirects loading the Flow app shell")
	}
	h := req.URL.Hostname()
	if req.URL.Scheme != "https" || !(h == "google.com" || strings.HasSuffix(h, ".google.com")) {
		return fmt.Errorf("refusing redirect to %s while loading the Flow app shell", req.URL.Host)
	}
	return nil
}

func copyHeader(dst, src http.Header, keys ...string) {
	for _, k := range keys {
		for _, v := range src.Values(k) {
			dst.Add(k, v)
		}
	}
}

func errorBody(code int, msg string) []byte {
	b, _ := json.Marshal(map[string]any{"error": map[string]any{
		"code": code, "status": CodeName(code), "message": msg,
	}})
	return b
}

func synthetic(req *http.Request, status int, body []byte, setCookies []string) *http.Response {
	h := http.Header{}
	h.Set("Content-Type", "application/json; charset=utf-8")
	for _, c := range setCookies {
		h.Add("Set-Cookie", c)
	}
	return &http.Response{
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        h,
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}
}
