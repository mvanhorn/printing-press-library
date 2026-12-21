package flowrpc

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// fakeFlowServer plays flow.google.com: "/" is the app shell, BatchPath
// answers with whatever reply the test set, everything else echoes.
type fakeFlowServer struct {
	srv      *httptest.Server
	shell    string
	reply    func(t *testing.T, rpcid string) []byte
	shellHit atomic.Int32
	mu       sync.Mutex
	lastForm url.Values
	lastReq  *http.Request
}

func newFakeFlowServer(t *testing.T) *fakeFlowServer {
	f := &fakeFlowServer{shell: `<html><script>window.WIZ_global_data = {"SNlM0e":"tok","FdrFJe":"sid-1","cfb2h":"boq_label"};</script></html>`}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/" && r.Method == http.MethodGet:
			f.shellHit.Add(1)
			io.WriteString(w, f.shell)
		case r.URL.Path == BatchPath && r.Method == http.MethodPost:
			_ = r.ParseForm()
			f.mu.Lock()
			f.lastForm = r.PostForm
			f.lastReq = r.Clone(r.Context())
			f.mu.Unlock()
			w.Write(f.reply(t, r.URL.Query().Get("rpcids")))
		default:
			w.Header().Set("X-Passthrough", "1")
			io.WriteString(w, "plain:"+r.Method+":"+r.URL.Path)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeFlowServer) transport() (*Transport, *http.Client) {
	tr := NewTransport(f.srv.Client().Transport)
	tr.Host = strings.TrimPrefix(f.srv.URL, "https://")
	return tr, &http.Client{Transport: tr}
}

func (f *fakeFlowServer) post(t *testing.T, hc *http.Client, rpc, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, f.srv.URL+BatchPath+"?rpcids="+rpc, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", "SID=fake")
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func readAll(t *testing.T, r io.Reader) string {
	t.Helper()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTransportEndToEnd(t *testing.T) {
	f := newFakeFlowServer(t)
	f.reply = func(t *testing.T, rpcid string) []byte {
		payload := mustJSON(t, []any{250, nil, 5, nil, nil, nil, []any{1766400000, 0}})
		return chunked(t, []any{[]any{"wrb.fr", rpcid, payload, nil, nil, nil, "generic"}, []any{"di", 9}})
	}
	tr, hc := f.transport()
	var recorded []string
	tr.OnResult = func(rpcid, op string, in map[string]any, out []byte) {
		recorded = append(recorded, rpcid+"="+string(out))
	}

	resp := f.post(t, hc, "nzlxg", `{}`)
	body := readAll(t, resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("status %d ct %q body %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	var c Credits
	if err := json.Unmarshal([]byte(body), &c); err != nil || c.Balance != 250 || c.RefreshAt == "" {
		t.Fatalf("reply is not normalized credits: %s", body)
	}
	f.mu.Lock()
	form, req := f.lastForm, f.lastReq
	f.mu.Unlock()
	if form.Get("at") != "tok" {
		t.Fatalf("at = %q, want the scraped token", form.Get("at"))
	}
	if form.Get("f.req") != `[[["nzlxg","[]",null,"generic"]]]` {
		t.Fatalf("f.req = %s", form.Get("f.req"))
	}
	q := req.URL.Query()
	if q.Get("rpcids") != "nzlxg" || q.Get("rt") != "c" || q.Get("f.sid") != "sid-1" || q.Get("bl") != "boq_label" || q.Get("source-path") != "/" {
		t.Fatalf("query = %v", q)
	}
	if !strings.HasPrefix(req.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || req.Header.Get("X-Same-Domain") != "1" || req.Header.Get("Cookie") != "SID=fake" {
		t.Fatalf("headers = %v", req.Header)
	}
	if len(recorded) != 1 || !strings.HasPrefix(recorded[0], "nzlxg=") {
		t.Fatalf("OnResult = %v", recorded)
	}

	// Named inputs from the JSON body and the query string both reach BuildArgs.
	f.reply = func(t *testing.T, rpcid string) []byte {
		return chunked(t, []any{[]any{"wrb.fr", rpcid, mustJSON(t, []any{fakeProject, []any{"Harbor"}}), nil}})
	}
	req2, _ := http.NewRequest(http.MethodPost, f.srv.URL+BatchPath+"?rpcids=ngNC2&project_id="+fakeProject, strings.NewReader(""))
	resp2, err := hc.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if b := readAll(t, resp2.Body); resp2.StatusCode != 200 || !strings.Contains(b, `"title":"Harbor"`) {
		t.Fatalf("ngNC2: %d %s", resp2.StatusCode, b)
	}
	f.mu.Lock()
	freq := f.lastForm.Get("f.req")
	f.mu.Unlock()
	if !strings.Contains(freq, `tools/PINHOLE/projects/`+fakeProject) {
		t.Fatalf("ngNC2 f.req = %s", freq)
	}
	if f.shellHit.Load() != 1 {
		t.Fatalf("shell loaded %d times; tokens must be cached", f.shellHit.Load())
	}
}

func TestTransportSignedOutShell(t *testing.T) {
	f := newFakeFlowServer(t)
	f.shell = `<html>Sign in to continue</html>`
	f.reply = func(t *testing.T, rpcid string) []byte {
		t.Fatal("batchexecute must not be called when signed out")
		return nil
	}
	_, hc := f.transport()
	resp := f.post(t, hc, "nzlxg", `{}`)
	body := readAll(t, resp.Body)
	if resp.StatusCode != 401 || !strings.Contains(body, `"code":16`) || !strings.Contains(body, "UNAUTHENTICATED") {
		t.Fatalf("signed out = %d %s", resp.StatusCode, body)
	}
}

func TestTransportRPCErrors(t *testing.T) {
	f := newFakeFlowServer(t)
	f.reply = func(t *testing.T, rpcid string) []byte {
		return chunked(t, []any{[]any{"wrb.fr", rpcid, nil, nil, nil, []any{8}, "generic"}})
	}
	_, hc := f.transport()
	resp := f.post(t, hc, "nzlxg", `{}`)
	body := readAll(t, resp.Body)
	if resp.StatusCode != 429 || !strings.Contains(body, "RESOURCE_EXHAUSTED") || !strings.Contains(body, "throttling") {
		t.Fatalf("code 8 = %d %s", resp.StatusCode, body)
	}

	// as29s for an unknown id answers the status-4 stub: 404.
	f.reply = func(t *testing.T, rpcid string) []byte {
		stub := []any{[]any{fakeWF, nil, nil, nil, nil, []any{nil, nil, nil, nil, nil, nil, nil, nil, []any{4}}}}
		return chunked(t, []any{[]any{"wrb.fr", rpcid, mustJSON(t, stub), nil}})
	}
	resp = f.post(t, hc, "as29s", `{"workflow_id":"`+fakeWF+`"}`)
	if body := readAll(t, resp.Body); resp.StatusCode != 404 {
		t.Fatalf("stub = %d %s", resp.StatusCode, body)
	}

	// Bad input never reaches the network.
	before := f.shellHit.Load()
	resp = f.post(t, hc, "ngNC2", `{"project_id":"nope"}`)
	if body := readAll(t, resp.Body); resp.StatusCode != 400 || !strings.Contains(body, "not a Flow id") {
		t.Fatalf("bad input = %d %s", resp.StatusCode, body)
	}
	resp = f.post(t, hc, "nzlxg", `[1,2]`)
	if resp.StatusCode != 400 {
		t.Fatalf("non-object body = %d", resp.StatusCode)
	}
	if f.shellHit.Load() != before {
		t.Fatal("invalid input loaded the shell")
	}
}

func TestTransportPassThrough(t *testing.T) {
	f := newFakeFlowServer(t)
	f.reply = func(t *testing.T, rpcid string) []byte { return []byte("raw-batch") }
	_, hc := f.transport()
	// Other path.
	resp, err := hc.Get(f.srv.URL + "/media/clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if b := readAll(t, resp.Body); b != "plain:GET:/media/clip.mp4" || resp.Header.Get("X-Passthrough") != "1" {
		t.Fatalf("GET passthrough = %s", b)
	}
	// A form-encoded body is already a raw batchexecute call.
	req, _ := http.NewRequest(http.MethodPost, f.srv.URL+BatchPath+"?rpcids=nzlxg", strings.NewReader("f.req=x&at=y"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if b := readAll(t, resp.Body); b != "raw-batch" {
		t.Fatalf("raw batch passthrough = %s", b)
	}
	// No rpcids.
	resp, err = hc.Post(f.srv.URL+BatchPath, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if b := readAll(t, resp.Body); b != "raw-batch" {
		t.Fatalf("no-rpcids passthrough = %s", b)
	}
	if f.shellHit.Load() != 0 {
		t.Fatal("pass-through requests must not load the shell")
	}
}

func TestScrapeTokens(t *testing.T) {
	tok, err := ScrapeTokens(`{"cfb2h":"bl","SNlM0e":"at-token","FdrFJe":"-42"}`)
	if err != nil || tok.At != "at-token" || tok.SID != "-42" || tok.BL != "bl" {
		t.Fatalf("tokens = %+v %v", tok, err)
	}
	if _, err := ScrapeTokens(`<html></html>`); err != ErrSignedOut {
		t.Fatalf("signed out err = %v", err)
	}
}
