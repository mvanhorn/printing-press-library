package flowrpc

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const testShell = `<html><script>window.WIZ_global_data = {"SNlM0e":"tok","FdrFJe":"sid-1","cfb2h":"boq_label"};</script></html>`

// customFlow is a TLS fake whose batchexecute handler the test writes; n is
// the 1-based count of batch POSTs so far.
type customFlow struct {
	srv   *httptest.Server
	shell atomic.Int32
	batch atomic.Int32
}

func newCustomFlow(t *testing.T, shell func(w http.ResponseWriter, n int32), batch func(w http.ResponseWriter, r *http.Request, n int32)) *customFlow {
	f := &customFlow{}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/" && r.Method == http.MethodGet:
			n := f.shell.Add(1)
			if shell != nil {
				shell(w, n)
				return
			}
			io.WriteString(w, testShell)
		case r.URL.Path == BatchPath && r.Method == http.MethodPost:
			batch(w, r, f.batch.Add(1))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *customFlow) transport() (*Transport, *http.Client) {
	tr := NewTransport(f.srv.Client().Transport)
	tr.Host = strings.TrimPrefix(f.srv.URL, "https://")
	return tr, &http.Client{Transport: tr}
}

func doPost(t *testing.T, hc *http.Client, url, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatalf("transport returned a raw error: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// S10: a batchexecute POST to the Flow host over http is refused, not passed through.
func TestTransportRefusesPlainHTTPBatch(t *testing.T) {
	var hit atomic.Int32
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		hit.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("passed")), Header: http.Header{}, Request: r}, nil
	})
	tr := NewTransport(base)
	hc := &http.Client{Transport: tr}
	status, body := doPost(t, hc, "http://flow.google.com"+BatchPath+"?rpcids=nzlxg", `{}`)
	if status != 400 || !strings.Contains(body, "plain http") || hit.Load() != 0 {
		t.Fatalf("http batch = %d %s (base hit %d)", status, body, hit.Load())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// C8: every ambiguous outcome of a write after the POST left is a 502 (not 409, which --idempotent treats as success)
// "outcome unknown", never a retryable status or a raw error.
func TestTransportWriteAmbiguousOutcomesAre502(t *testing.T) {
	cases := map[string]func(w http.ResponseWriter, r *http.Request, n int32){
		"http 503": func(w http.ResponseWriter, r *http.Request, n int32) { w.WriteHeader(503) },
		"missing frame": func(w http.ResponseWriter, r *http.Request, n int32) {
			w.Write(chunked(t, []any{[]any{"di", 9}}))
		},
		"unparseable": func(w http.ResponseWriter, r *http.Request, n int32) { w.Write([]byte(")]}'\nnot frames")) },
		"null payload without code": func(w http.ResponseWriter, r *http.Request, n int32) {
			w.Write(chunked(t, []any{[]any{"wrb.fr", "jHPbke", nil, nil, nil, nil, "generic"}}))
		},
		"body read error": func(w http.ResponseWriter, r *http.Request, n int32) {
			w.Header().Set("Content-Length", "5000")
			w.WriteHeader(200)
			w.Write([]byte(")]}'\n12\n[["))
		},
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			f := newCustomFlow(t, nil, h)
			_, hc := f.transport()
			status, body := doPost(t, hc, f.srv.URL+BatchPath+"?rpcids=jHPbke", `{"title":"Harbor"}`)
			if status != 502 || !strings.Contains(body, "outcome unknown") || !strings.Contains(body, "projects list") {
				t.Fatalf("%s: %d %s", name, status, body)
			}
			if f.batch.Load() != 1 {
				t.Fatalf("write was sent %d times", f.batch.Load())
			}
		})
	}
	// A definite refusal keeps its own status.
	f := newCustomFlow(t, nil, func(w http.ResponseWriter, r *http.Request, n int32) {
		w.Write(chunked(t, []any{[]any{"wrb.fr", "jHPbke", nil, nil, nil, []any{7}, "generic"}}))
	})
	_, hc := f.transport()
	if status, body := doPost(t, hc, f.srv.URL+BatchPath+"?rpcids=jHPbke", `{"title":"Harbor"}`); status != 403 {
		t.Fatalf("code 7 write = %d %s", status, body)
	}
}

// C9: a read answered 400 re-reads the shell once and retries once.
func TestTransportReadRetriesOnceAfter400(t *testing.T) {
	f := newCustomFlow(t, nil, func(w http.ResponseWriter, r *http.Request, n int32) {
		if n == 1 {
			w.WriteHeader(400)
			return
		}
		w.Write(chunked(t, []any{[]any{"wrb.fr", "nzlxg", mustJSON(t, []any{42, nil, 5, nil, nil, nil, []any{1766400000, 0}}), nil}}))
	})
	_, hc := f.transport()
	status, body := doPost(t, hc, f.srv.URL+BatchPath+"?rpcids=nzlxg", `{}`)
	if status != 200 || !strings.Contains(body, `"balance":42`) || f.shell.Load() != 2 || f.batch.Load() != 2 {
		t.Fatalf("400 retry = %d %s (shell %d, batch %d)", status, body, f.shell.Load(), f.batch.Load())
	}
	// A write is never retried.
	f2 := newCustomFlow(t, nil, func(w http.ResponseWriter, r *http.Request, n int32) { w.WriteHeader(400) })
	_, hc2 := f2.transport()
	if status, _ := doPost(t, hc2, f2.srv.URL+BatchPath+"?rpcids=jHPbke", `{"title":"x"}`); status != 400 || f2.batch.Load() != 1 {
		t.Fatalf("write 400 = %d, batch %d", status, f2.batch.Load())
	}
}

// C9: forget clears only the token the failed call used.
func TestTransportForgetOnlyClearsUsedToken(t *testing.T) {
	tr := NewTransport(nil)
	tr.tokens = &Tokens{At: "new"}
	tr.forget(Tokens{At: "old"})
	if tok, ok := tr.cachedTokens(); !ok || tok.At != "new" {
		t.Fatalf("a stale forget cleared fresh tokens: %+v %v", tok, ok)
	}
	tr.forget(Tokens{At: "new"})
	if _, ok := tr.cachedTokens(); ok {
		t.Fatal("forget(used) must clear the matching token")
	}
}

// C9: t.mu is not held across the shell GET.
func TestTransportShellLoadDoesNotHoldMutex(t *testing.T) {
	release := make(chan struct{})
	f := newCustomFlow(t, func(w http.ResponseWriter, n int32) {
		<-release
		io.WriteString(w, testShell)
	}, func(w http.ResponseWriter, r *http.Request, n int32) {
		w.Write(chunked(t, []any{[]any{"wrb.fr", "nzlxg", mustJSON(t, []any{1, nil, 5, nil, nil, nil, []any{1766400000, 0}}), nil}}))
	})
	tr, hc := f.transport()
	done := make(chan struct{})
	go func() {
		defer close(done)
		doPost(t, hc, f.srv.URL+BatchPath+"?rpcids=nzlxg", `{}`)
	}()
	for f.shell.Load() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	got := make(chan struct{})
	go func() { tr.forget(Tokens{At: "x"}); _, _ = tr.cachedTokens(); close(got) }()
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("t.mu is held while the shell GET is in flight")
	}
	close(release)
	<-done
}

// C10: a shell load whose redirects end on another host is signed out.
func TestTransportShellRedirectToOtherHostIsSignedOut(t *testing.T) {
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, testShell) // even a page with tokens on it
	}))
	defer other.Close()
	f := newCustomFlow(t, func(w http.ResponseWriter, n int32) {
		w.Header().Set("Location", other.URL+"/")
		w.WriteHeader(302)
	}, func(w http.ResponseWriter, r *http.Request, n int32) {
		t.Error("batch must not be called when the shell redirected away")
	})
	tr, hc := f.transport()
	tr.Jar = &nopJar{}
	// Allow the hop in the test (the real policy only allows *.google.com).
	tr.Base = f.srv.Client().Transport
	status, body := doPostRedirectAllowed(t, tr, hc, f.srv.URL+BatchPath+"?rpcids=nzlxg")
	if status != 401 || !strings.Contains(body, "signed-out") {
		t.Fatalf("redirect away = %d %s", status, body)
	}
}

func doPostRedirectAllowed(t *testing.T, tr *Transport, hc *http.Client, url string) (int, string) {
	t.Helper()
	old := shellRedirectPolicy
	shellRedirectPolicy = func(req *http.Request, via []*http.Request) error { return nil }
	defer func() { shellRedirectPolicy = old }()
	return doPost(t, hc, url, `{}`)
}

type nopJar struct{}

func (nopJar) SetCookies(*url.URL, []*http.Cookie) {}

func (nopJar) Cookies(*url.URL) []*http.Cookie { return nil }

// C11: an in-frame code 8 slows the limiter; an HTTP 500 does not count as success.
func TestTransportLimiterFollowsInFrameThrottle(t *testing.T) {
	f := newCustomFlow(t, nil, func(w http.ResponseWriter, r *http.Request, n int32) {
		w.Write(chunked(t, []any{[]any{"wrb.fr", "nzlxg", nil, nil, nil, []any{8}, "generic"}}))
	})
	tr, hc := f.transport()
	before := tr.Limiter.Rate()
	if status, _ := doPost(t, hc, f.srv.URL+BatchPath+"?rpcids=nzlxg", `{}`); status != 429 {
		t.Fatalf("code 8 status = %d", status)
	}
	if tr.Limiter.Rate() >= before {
		t.Fatalf("limiter rate %v not lowered from %v by an in-frame code 8", tr.Limiter.Rate(), before)
	}
}

// L3: a write whose POST never left (dial refused) is a plain error, not an
// "outcome unknown" 502; a connection dropped after the request was written
// stays ambiguous.
func TestTransportWriteNotSentIsPlainError(t *testing.T) {
	f := newCustomFlow(t, nil, func(w http.ResponseWriter, r *http.Request, n int32) {
		t.Fatalf("the POST must not reach the server")
	})
	tr, hc := f.transport()
	real := tr.Base
	tr.Base = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
		}
		return real.RoundTrip(r)
	})
	req, _ := http.NewRequest(http.MethodPost, f.srv.URL+BatchPath+"?rpcids=jHPbke", strings.NewReader(`{"title":"Harbor"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err == nil {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("dial-refused write = %d %s, want a plain error", resp.StatusCode, b)
	}
	if !errors.Is(err, ErrNotSent) || !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatalf("dial-refused write error = %v, want ErrNotSent wrapping ECONNREFUSED", err)
	}

	// Reset after the request was written: ambiguous.
	f2 := newCustomFlow(t, nil, func(w http.ResponseWriter, r *http.Request, n int32) {
		_, _ = io.ReadAll(r.Body)
		c, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		c.Close()
	})
	_, hc2 := f2.transport()
	status, body := doPost(t, hc2, f2.srv.URL+BatchPath+"?rpcids=jHPbke", `{"title":"Harbor"}`)
	if status != 502 || !strings.Contains(body, "outcome unknown") || f2.batch.Load() != 1 {
		t.Fatalf("reset after write = %d %s (batch %d), want ambiguous 502 sent once", status, body, f2.batch.Load())
	}
}

// M2c: a caller that records a reply itself can skip OnResult.
func TestTransportWithoutResultHookSkipsOnResult(t *testing.T) {
	f := newCustomFlow(t, nil, func(w http.ResponseWriter, r *http.Request, n int32) {
		w.Write(chunked(t, []any{[]any{"wrb.fr", "nzlxg", mustJSON(t, []any{42, nil, 5, nil, nil, nil, []any{1766400000, 0}}), nil}}))
	})
	tr, hc := f.transport()
	var calls int
	tr.OnResult = func(string, string, map[string]any, []byte) { calls++ }
	if status, _ := doPost(t, hc, f.srv.URL+BatchPath+"?rpcids=nzlxg", `{}`); status != 200 || calls != 1 {
		t.Fatalf("plain read: status %d, OnResult calls %d", status, calls)
	}
	req, _ := http.NewRequestWithContext(WithoutResultHook(context.Background()), http.MethodPost, f.srv.URL+BatchPath+"?rpcids=nzlxg", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || calls != 1 {
		t.Fatalf("skipped read: status %d, OnResult calls %d", resp.StatusCode, calls)
	}
}
