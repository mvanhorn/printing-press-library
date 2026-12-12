// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/cliutil/testenv"
)

// mockCK serves canned CaptureKit answers and counts hits per path.
type mockCK struct {
	mu       sync.Mutex
	hits     map[string]int
	queries  []string
	bodies   []string
	png      []byte
	title    string
	external []any
}

func (m *mockCK) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	m.hits[r.URL.Path]++
	m.queries = append(m.queries, r.URL.RawQuery)
	if r.Body != nil {
		b, _ := io.ReadAll(r.Body)
		m.bodies = append(m.bodies, string(b))
	}
	png, title, ext := m.png, m.title, m.external
	m.mu.Unlock()
	switch r.URL.Path {
	case "/v1/capture":
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	case "/v1/content":
		body := map[string]any{"success": true, "data": map[string]any{
			"metadata": map[string]any{"title": title, "description": "Screenshot API"},
			"links":    map[string]any{"internal": []any{"/pricing"}, "external": ext, "social": []any{}},
			"markdown": "# " + title + "\n\nBody text.",
		}}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	case "/v1/analyze":
		host := hostOf(r.URL.Query().Get("url"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{
			"summary": "A tool on " + host, "categories": []any{"Developer tools"},
			"emails": []any{"hello@" + host, "shared@capturekit.dev"}, "phoneNumbers": []any{},
		}})
	case "/v1/usage":
		w.Header().Set("Content-Type", "application/json")
		renew := time.Now().UTC().AddDate(0, 0, 20).Format("2006-01-02")
		_, _ = w.Write([]byte(`{"remaining": 500, "total_used": 10, "renewal_date": "` + renew + `"}`))
	default:
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	}
}

func (m *mockCK) count(p string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hits[p]
}

func (m *mockCK) set(f func(m *mockCK)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f(m)
}

func setupCK(t *testing.T) (*mockCK, string) {
	t.Helper()
	home := testenv.Isolate(t)
	m := &mockCK{hits: map[string]int{}, png: solidPNG(t, 20, 10, color.RGBA{255, 255, 255, 255}, 0), title: "CaptureKit",
		external: []any{"https://github.com/capturekit"}}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	t.Setenv("CAPTUREKIT_BASE_URL", srv.URL)
	t.Setenv("CAPTUREKIT_API_KEY", "test-key-not-real")
	t.Setenv(s3SecretEnv, "")
	t.Setenv(s3AccessEnv, "")
	return m, home
}

// runCK runs the CLI and returns stdout, stderr and the error.
func runCK(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := RootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return out.String(), errOut.String(), err
}

// decodeOut parses JSON output, unwrapping a {meta, data|results} envelope.
func decodeOut(t *testing.T, s string, v any) {
	t.Helper()
	var env map[string]json.RawMessage
	if json.Unmarshal([]byte(s), &env) == nil {
		_, hasMeta := env["meta"]
		for _, k := range []string{"data", "results"} {
			if inner, ok := env[k]; ok && hasMeta {
				if err := json.Unmarshal(inner, v); err != nil {
					t.Fatalf("decode %s: %v\n%s", k, err, s)
				}
				return
			}
		}
	}
	if err := json.Unmarshal([]byte(s), v); err != nil {
		t.Fatalf("decode output: %v\n%s", err, s)
	}
}

func exitCode(err error) int {
	var ce *cliError
	if errors.As(err, &ce) {
		return ce.code
	}
	if err != nil {
		return 1
	}
	return 0
}

func TestShotReusesIdenticalCapture(t *testing.T) {
	m, home := setupCK(t)
	out1 := filepath.Join(home, "one.png")
	stdout, stderr, err := runCK(t, "shot", "https://capturekit.dev", "-o", out1, "--json")
	if err != nil {
		t.Fatalf("shot: %v\n%s", err, stderr)
	}
	var r1 shotResult
	decodeOut(t, stdout, &r1)
	if r1.Reused || r1.Credits != 1 || r1.Width != 20 || m.count("/v1/capture") != 1 {
		t.Fatalf("first shot: %+v hits %d", r1, m.count("/v1/capture"))
	}
	out2 := filepath.Join(home, "two.png")
	stdout, _, err = runCK(t, "shot", "capturekit.dev/", "--format", "png", "-o", out2, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var r2 shotResult
	decodeOut(t, stdout, &r2)
	if !r2.Reused || r2.Credits != 0 || m.count("/v1/capture") != 1 || r2.SHA256 != r1.SHA256 {
		t.Fatalf("second shot should reuse: %+v hits %d", r2, m.count("/v1/capture"))
	}
	b, err := os.ReadFile(out2)
	if err != nil || sha256Hex(b) != r1.SHA256 {
		t.Fatal("reused file differs from the capture")
	}
	// A different device is a different capture.
	if _, _, err := runCK(t, "shot", "https://capturekit.dev", "--device", "ipad", "-o", filepath.Join(home, "ipad.png"), "--json"); err != nil {
		t.Fatal(err)
	}
	if m.count("/v1/capture") != 2 {
		t.Fatalf("device change must capture again, hits %d", m.count("/v1/capture"))
	}
	// --data-source local with nothing stored exits 3.
	_, _, err = runCK(t, "shot", "https://capturekit.dev/none", "--data-source", "local", "-o", filepath.Join(home, "x.png"))
	if exitCode(err) != 3 {
		t.Fatalf("local miss exit = %d (%v)", exitCode(err), err)
	}
}

func TestDiffDetectsVisualChange(t *testing.T) {
	m, home := setupCK(t)
	stdout, _, err := runCK(t, "diff", "https://capturekit.dev", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var d0 diffResult
	decodeOut(t, stdout, &d0)
	if !d0.Baseline || d0.Changed {
		t.Fatalf("first diff must be a baseline: %+v", d0)
	}
	stdout, _, err = runCK(t, "diff", "https://capturekit.dev", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var d1 diffResult
	decodeOut(t, stdout, &d1)
	if d1.Baseline || d1.Changed || d1.Method != "sha256" {
		t.Fatalf("same image: %+v", d1)
	}
	m.set(func(m *mockCK) { m.png = solidPNG(t, 20, 10, color.RGBA{255, 255, 255, 255}, 10) })
	diffPNG := filepath.Join(home, "d.png")
	stdout, _, err = runCK(t, "diff", "https://capturekit.dev", "--json", "--fail-on-change", "--diff-out", diffPNG)
	if exitCode(err) != 6 {
		t.Fatalf("--fail-on-change exit = %d (%v)", exitCode(err), err)
	}
	var d2 diffResult
	decodeOut(t, stdout, &d2)
	if !d2.Changed || d2.Method != "pixels" || d2.ChangedRatio < 0.49 || d2.ChangedRatio > 0.51 {
		t.Fatalf("half the pixels changed: %+v", d2)
	}
	if _, err := os.Stat(diffPNG); err != nil {
		t.Fatal("diff image not written")
	}
	// Local mode compares the last two captures without calling the API.
	before := m.count("/v1/capture")
	stdout, _, err = runCK(t, "diff", "https://capturekit.dev", "--data-source", "local", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var d3 diffResult
	decodeOut(t, stdout, &d3)
	if !d3.Changed || m.count("/v1/capture") != before {
		t.Fatalf("local diff: %+v hits %d->%d", d3, before, m.count("/v1/capture"))
	}
	// The change shows in history.
	stdout, _, err = runCK(t, "history", "capturekit.dev", "--kind", "change", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var h []historyRow
	decodeOut(t, stdout, &h)
	if len(h) != 1 || h[0].Kind != "change:visual" {
		t.Fatalf("history changes: %+v", h)
	}
}

func TestPageDiffAndHistory(t *testing.T) {
	m, _ := setupCK(t)
	stdout, _, err := runCK(t, "page-diff", "https://capturekit.dev", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var p0 pageDiffResult
	decodeOut(t, stdout, &p0)
	if !p0.Baseline || p0.Changed || p0.MetadataChanges == nil {
		t.Fatalf("baseline: %+v", p0)
	}
	stdout, _, _ = runCK(t, "page-diff", "https://capturekit.dev", "--json")
	var p1 pageDiffResult
	decodeOut(t, stdout, &p1)
	if p1.Changed || p1.Baseline {
		t.Fatalf("no change expected: %+v", p1)
	}
	m.set(func(m *mockCK) {
		m.title = "CaptureKit 2"
		m.external = []any{"https://github.com/capturekit", "https://x.com/capturekit"}
	})
	stdout, _, err = runCK(t, "page-diff", "https://capturekit.dev", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var p2 pageDiffResult
	decodeOut(t, stdout, &p2)
	if !p2.Changed || len(p2.MetadataChanges) != 1 || p2.MetadataChanges[0].After != "CaptureKit 2" ||
		len(p2.LinksAdded["external"]) != 1 || p2.LinksAdded["external"][0] != "https://x.com/capturekit" {
		t.Fatalf("drift: %+v", p2)
	}
	// Typed content calls are recorded too and show in history.
	if _, _, err := runCK(t, "content", "--url", "https://capturekit.dev/pricing", "--json"); err != nil {
		t.Fatal(err)
	}
	stdout, _, err = runCK(t, "history", "capturekit.dev", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var h []historyRow
	decodeOut(t, stdout, &h)
	kinds := map[string]int{}
	for _, r := range h {
		kinds[r.Kind]++
	}
	if kinds["content"] != 4 || kinds["change:content"] != 1 {
		t.Fatalf("history kinds: %v", kinds)
	}
	stdout, _, _ = runCK(t, "history", "--grep", "pricing", "--json")
	var g []historyRow
	decodeOut(t, stdout, &g)
	if len(g) != 1 || !strings.HasSuffix(g[0].URL, "/pricing") {
		t.Fatalf("grep: %+v", g)
	}
	stdout, _, _ = runCK(t, "history", "nothing-here.dev", "--json")
	if strings.TrimSpace(stdout) == "" || strings.Contains(stdout, "null") {
		t.Fatalf("empty history must be [] not %q", stdout)
	}
}

func TestLeadsSpendAndBatch(t *testing.T) {
	m, home := setupCK(t)
	list := filepath.Join(home, "urls.txt")
	if err := os.WriteFile(list, []byte("https://a.dev\n# comment\nhttps://b.dev\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "out")
	stdout, stderr, err := runCK(t, "batch", "analyze", "--file", list, "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("batch: %v %s", err, stderr)
	}
	var b1 batchView
	decodeOut(t, stdout, &b1)
	if b1.Succeeded != 2 || b1.Credits != 2 || m.count("/v1/analyze") != 2 {
		t.Fatalf("batch: %+v", b1)
	}
	stdout, _, _ = runCK(t, "batch", "analyze", "--file", list, "--dir", dir, "--json")
	var b2 batchView
	decodeOut(t, stdout, &b2)
	if b2.Credits != 0 || b2.Resumed != 2 || m.count("/v1/analyze") != 2 {
		t.Fatalf("rerun must resume: %+v", b2)
	}
	stdout, _, err = runCK(t, "leads", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var leads []leadRow
	decodeOut(t, stdout, &leads)
	if len(leads) != 3 { // hello@a.dev, hello@b.dev, shared@capturekit.dev once
		t.Fatalf("leads: %+v", leads)
	}
	missing := filepath.Join(home, "prospects.txt")
	_ = os.WriteFile(missing, []byte("a.dev\nhttps://c.dev/about\n"), 0o600)
	stdout, _, _ = runCK(t, "leads", "--missing", missing, "--json")
	var miss []missingRow
	decodeOut(t, stdout, &miss)
	if len(miss) != 1 || miss[0].Host != "c.dev" {
		t.Fatalf("missing: %+v", miss)
	}
	stdout, _, err = runCK(t, "spend", "--by", "endpoint", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var s spendView
	decodeOut(t, stdout, &s)
	if s.Credits != 2 || s.Reused != 0 || s.Balance == nil || s.Balance.Remaining != 500 ||
		s.Balance.LastsUntilRenewal == nil || !*s.Balance.LastsUntilRenewal {
		t.Fatalf("spend: %+v balance %+v", s, s.Balance)
	}
	usageBefore := m.count("/v1/usage")
	stdout, _, _ = runCK(t, "spend", "--data-source", "local", "--json")
	var sl spendView
	decodeOut(t, stdout, &sl)
	if sl.Balance != nil || m.count("/v1/usage") != usageBefore {
		t.Fatal("local spend must not call usage")
	}
}

func TestMarkdownAndMatrix(t *testing.T) {
	m, home := setupCK(t)
	corpus := filepath.Join(home, "corpus")
	stdout, _, err := runCK(t, "markdown", "https://capturekit.dev", "--dir", corpus, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var v1 markdownView
	decodeOut(t, stdout, &v1)
	if v1.Written != 1 || v1.Files[0].File == "" {
		t.Fatalf("markdown: %+v", v1)
	}
	body, _ := os.ReadFile(v1.Files[0].File)
	if !strings.HasPrefix(string(body), "---\nurl: \"https://capturekit.dev/\"") || !strings.Contains(string(body), "# CaptureKit") {
		t.Fatalf("markdown file:\n%s", body)
	}
	stdout, _, _ = runCK(t, "markdown", "https://capturekit.dev", "--dir", corpus, "--json")
	var v2 markdownView
	decodeOut(t, stdout, &v2)
	if v2.Unchanged != 1 || v2.Written != 0 {
		t.Fatalf("unchanged page must not be rewritten: %+v", v2)
	}
	stdout, _, err = runCK(t, "matrix", "https://capturekit.dev", "--devices", "iphone_14_pro,ipad", "--viewports", "1440x900", "--dir", filepath.Join(home, "qa"), "--json")
	if err != nil {
		t.Fatal(err)
	}
	var mx matrixView
	decodeOut(t, stdout, &mx)
	if mx.Captured != 3 || mx.Credits != 3 || m.count("/v1/capture") != 3 {
		t.Fatalf("matrix: %+v", mx)
	}
	if _, err := os.Stat(mx.Manifest); err != nil {
		t.Fatal("manifest missing")
	}
	stdout, _, _ = runCK(t, "matrix", "https://capturekit.dev", "--devices", "ipad", "--dir", filepath.Join(home, "qa"), "--json")
	var mx2 matrixView
	decodeOut(t, stdout, &mx2)
	if mx2.Reused != 1 || mx2.Credits != 0 || m.count("/v1/capture") != 3 {
		t.Fatalf("matrix reuse: %+v", mx2)
	}
}

func TestCaptureS3SecretOnlyOnTheWire(t *testing.T) {
	m, home := setupCK(t)
	t.Cleanup(func() { stashSecretParam("s3_secret_key", ""); stashSecretParam("s3_access_key_id", "") })
	_, stderr, err := runCK(t, "capture", "--url", "https://capturekit.dev", "--s3-bucket", "shots",
		"--s3-secret-key", "flag-secret-123", "--s3-access-key-id", "AKIDEXAMPLE", "--deliver", "file:"+filepath.Join(home, "c.png"))
	if err != nil {
		t.Fatalf("capture: %v %s", err, stderr)
	}
	m.mu.Lock()
	q := m.queries[len(m.queries)-1]
	m.mu.Unlock()
	if !strings.Contains(q, "s3_secret_key=flag-secret-123") {
		t.Fatalf("server did not get the secret: %s", q)
	}
	db := ckStore(context.Background())
	var params string
	if err := db.DB().QueryRow(`SELECT params_json FROM ck_requests ORDER BY id DESC LIMIT 1`).Scan(&params); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(params, "flag-secret") || strings.Contains(params, "AKIDEXAMPLE") {
		t.Fatalf("secret stored in ledger: %s", params)
	}
}
