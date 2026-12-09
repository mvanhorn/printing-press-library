// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/cliutil/testenv"
)

// mockCQ serves canned ChartQuery answers and records every request.
type mockCQ struct {
	mu      sync.Mutex
	hits    map[string]int
	bodies  map[string][]map[string]any
	queries []url.Values
	paths   []string
	keys    []string
	shareN  int
}

func (m *mockCQ) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	m.mu.Lock()
	key := r.URL.Path
	if strings.HasPrefix(key, "/v1/chart/render/") {
		key = "/v1/chart/render"
	}
	m.hits[key]++
	m.bodies[key] = append(m.bodies[key], body)
	m.queries = append(m.queries, r.URL.Query())
	m.paths = append(m.paths, r.URL.Path)
	m.keys = append(m.keys, r.Header.Get("x-api-key"))
	m.mu.Unlock()
	png := func(seed []byte) {
		sum := sha256.Sum256(seed)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(append([]byte("\x89PNG\r\n\x1a\n"), sum[:]...))
	}
	share := func(prefix string) {
		m.mu.Lock()
		m.shareN++
		id := fmt.Sprintf("%s-share-%d", prefix, m.shareN)
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "view_url": "https://api.chartquery.com/v1/chart/view/" + id,
			"embed_url": "https://api.chartquery.com/v1/chart/view/" + id + "?embed=1", "render_url": "https://api.chartquery.com/v1/chart/render/" + id, "expires_in": "3 days"})
	}
	switch {
	case r.URL.Path == "/v1/chart" || r.URL.Path == "/v1/qrcode" || r.URL.Path == "/v1/barcode":
		if body["share"] == true {
			share(strings.TrimPrefix(r.URL.Path, "/v1/"))
			return
		}
		png(raw)
	case r.URL.Path == "/v1/diagram":
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = fmt.Fprintf(w, "<svg xmlns=\"http://www.w3.org/2000/svg\"><!-- %s --></svg>", anyString(body["diagram_source"]))
	case r.URL.Path == "/v1/label/validate":
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(anyString(body["source"]), "APIERR") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"unsupported language"}`))
			return
		}
		if strings.Contains(anyString(body["source"]), "BAD") {
			_, _ = w.Write([]byte(`{"valid":false,"errors":1,"warnings":1,"infos":0,"issues":[{"level":"error","command":"^FO","message":"field origin outside the label"},{"level":"warning","message":"No ^PW command"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"valid":true,"errors":0,"warnings":0,"infos":0,"issues":[]}`))
	case r.URL.Path == "/v1/label/parse":
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(anyString(body["source"]), "PARSEFAIL") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"cannot parse"}`))
			return
		}
		if strings.Contains(anyString(body["source"]), "NOCREDITS") {
			w.WriteHeader(http.StatusPaymentRequired)
			_, _ = w.Write([]byte(`{"error":"Not enough credits"}`))
			return
		}
		_, _ = w.Write([]byte(`{"dpi":203,"commands":[],"elements":[{"type":"text","x":10,"y":10,"content":"Hello"},{"type":"text","x":10,"y":40,"content":"World"},{"type":"box","x":0,"y":0}],"warnings":[],"widthDots":320,"heightDots":240}`))
	case strings.HasPrefix(r.URL.Path, "/v1/chart/render/"):
		if strings.HasSuffix(r.URL.Path, "/gone") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusGone)
			_, _ = w.Write([]byte(`{"error":"Chart expired"}`))
			return
		}
		png([]byte(r.URL.RawQuery))
	case strings.HasPrefix(r.URL.Path, "/v1/jobs/"):
		id := strings.TrimPrefix(r.URL.Path, "/v1/jobs/")
		w.Header().Set("Content-Type", "application/json")
		if id == "missing-job" {
			_, _ = fmt.Fprintf(w, `{"id":%q,"status":"NotFound","result":"unknown job"}`, id)
			return
		}
		_, _ = fmt.Fprintf(w, `{"id":%q,"status":"CompletedJob","success":true,"progress":100,"endpoint":"/v1/chart","result":{"id":"cq-done"}}`, id)
	case r.URL.Path == "/v1/usage":
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"credits":{"given":1000,"consumed":120,"remaining":880,"percent_used":12},"period":{"start":"2026-12-01","end":"2026-12-31"},"account":{"name":"Test"}}`))
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	}
}

func (m *mockCQ) count(p string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hits[p]
}

func (m *mockCQ) total() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, v := range m.hits {
		n += v
	}
	return n
}

func (m *mockCQ) lastBody(p string) map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.bodies[p]
	if len(b) == 0 {
		return nil
	}
	return b[len(b)-1]
}

func setupCQ(t *testing.T) (*mockCQ, string) {
	t.Helper()
	home := testenv.Isolate(t)
	m := &mockCQ{hits: map[string]int{}, bodies: map[string][]map[string]any{}}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	t.Setenv("CHARTQUERY_BASE_URL", srv.URL)
	t.Setenv("CHARTQUERY_API_KEY", "test-key-not-real")
	t.Setenv("PRINTING_PRESS_VERIFY", "")
	t.Setenv("PRINTING_PRESS_DOGFOOD", "")
	return m, home
}

// runCQ runs the CLI and returns stdout, stderr and the error.
func runCQ(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := RootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetIn(strings.NewReader(""))
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return out.String(), errOut.String(), err
}

func decodeJSON(t *testing.T, s string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), v); err != nil {
		t.Fatalf("decode output: %v\n%s", err, s)
	}
}

func exitCodeOf(err error) int {
	var ce *cliError
	if errors.As(err, &ce) {
		return ce.code
	}
	if err != nil {
		return 1
	}
	return 0
}

func mustRun(t *testing.T, args ...string) string {
	t.Helper()
	out, stderr, err := runCQ(t, args...)
	if err != nil {
		t.Fatalf("%v: %v\nstdout: %s\nstderr: %s", args, err, out, stderr)
	}
	return out
}

func TestPlotCSVTwoDatasetsThenReuse(t *testing.T) {
	m, home := setupCQ(t)
	csvPath := filepath.Join(home, "sales.csv")
	if err := os.WriteFile(csvPath, []byte("month,revenue,cost\nJan,10,4\nFeb,12,5\nMar,9,3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(home, "q1.png")
	var first plotResult
	decodeJSON(t, mustRun(t, "plot", csvPath, "--type", "bar", "-o", outPath, "--json"), &first)

	body := m.lastBody("/v1/chart")
	data, _ := body["data"].(map[string]any)
	if got := fmt.Sprint(data["labels"]); got != "[Jan Feb Mar]" {
		t.Fatalf("labels = %s, want [Jan Feb Mar]; body %v", got, body)
	}
	ds, _ := data["datasets"].([]any)
	if len(ds) != 2 {
		t.Fatalf("datasets = %d, want 2; body %v", len(ds), body)
	}
	d0, d1 := ds[0].(map[string]any), ds[1].(map[string]any)
	if d0["label"] != "revenue" || fmt.Sprint(d0["data"]) != "[10 12 9]" || d1["label"] != "cost" || fmt.Sprint(d1["data"]) != "[4 5 3]" {
		t.Fatalf("datasets = %v", ds)
	}
	if body["type"] != "bar" || body["format"] != "png" {
		t.Fatalf("type/format = %v/%v", body["type"], body["format"])
	}
	t.Logf("POSTed body: %v", body)
	if first.Reused || first.Credits != 5 || first.Bytes == 0 || m.count("/v1/chart") != 1 {
		t.Fatalf("first plot = %+v, calls %d", first, m.count("/v1/chart"))
	}

	callsBefore := m.total()
	var second plotResult
	decodeJSON(t, mustRun(t, "plot", csvPath, "--type", "bar", "-o", outPath, "--json"), &second)
	if m.total() != callsBefore {
		t.Fatalf("second identical plot made %d HTTP calls, want 0", m.total()-callsBefore)
	}
	if !second.Reused || second.Credits != 0 || second.SHA256 != first.SHA256 || second.Hash != first.Hash {
		t.Fatalf("second plot = %+v, want reused=true credits=0 same sha", second)
	}
	t.Logf("second plot: reused=%v credits=%d http_calls=%d", second.Reused, second.Credits, m.total()-callsBefore)

	// --select keeps only the requested fields.
	var sel map[string]any
	decodeJSON(t, mustRun(t, "plot", csvPath, "--type", "bar", "-o", outPath, "--json", "--select", "hash,reused"), &sel)
	if keys := sortedKeys(sel); !reflect.DeepEqual(keys, []string{"hash", "reused"}) {
		t.Fatalf("--select keys = %v", keys)
	}

	// Reuse-only miss exits 3 without a call.
	_, _, err := runCQ(t, "plot", csvPath, "--type", "line", "-o", outPath, "--data-source", "local", "--json")
	if exitCodeOf(err) != 3 || m.total() != callsBefore {
		t.Fatalf("--data-source local miss: exit %d (%v), calls %d", exitCodeOf(err), err, m.total()-callsBefore)
	}
	t.Logf("--data-source local miss: exit %d", exitCodeOf(err))

	// --print-config makes no call.
	out := mustRun(t, "plot", "--labels", "Jan,Feb", "--data", "1,2", "--data", "3,4", "--series", "A,B", "--print-config", "--json")
	if !strings.Contains(out, `"label":"B"`) && !strings.Contains(out, `"label": "B"`) || m.total() != callsBefore {
		t.Fatalf("--print-config output %s, calls %d", out, m.total()-callsBefore)
	}
}

func TestBuildRendersOnlyChangedSources(t *testing.T) {
	m, home := setupCQ(t)
	docs := filepath.Join(home, "docs")
	_ = os.MkdirAll(filepath.Join(docs, "sub"), 0o755)
	write := func(p, s string) {
		if err := os.WriteFile(filepath.Join(docs, p), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("flow.mmd", "graph TD; A-->B")
	write("sub/arch.d2", "a -> b")
	write("notes.txt", "not a diagram")

	var rep buildReport
	decodeJSON(t, mustRun(t, "build", docs, "--json"), &rep)
	if len(rep.Rendered) != 2 || rep.Credits != 10 || m.count("/v1/diagram") != 2 {
		t.Fatalf("first build: %+v, calls %d", rep, m.count("/v1/diagram"))
	}
	for _, p := range []string{"flow.svg", "sub/arch.svg"} {
		b, err := os.ReadFile(filepath.Join(docs, p))
		if err != nil || !bytes.Contains(b, []byte("<svg")) {
			t.Fatalf("output %s: %v %q", p, err, b)
		}
	}
	engines := map[string]string{}
	for _, b := range m.bodies["/v1/diagram"] {
		engines[anyString(b["diagram_source"])] = anyString(b["diagram_type"])
	}
	if engines["graph TD; A-->B"] != "mermaid" || engines["a -> b"] != "d2" {
		t.Fatalf("engines sent = %v", engines)
	}
	t.Logf("build 1: rendered %d of 3 files, credits %d", len(rep.Rendered), rep.Credits)

	decodeJSON(t, mustRun(t, "build", docs, "--json"), &rep)
	if len(rep.Rendered) != 0 || m.count("/v1/diagram") != 2 {
		t.Fatalf("re-run rendered %d, calls %d", len(rep.Rendered), m.count("/v1/diagram"))
	}
	t.Logf("build 2: rendered %d, skipped %d", len(rep.Rendered), len(rep.Skipped))

	write("flow.mmd", "graph TD; A-->B-->C")
	decodeJSON(t, mustRun(t, "build", docs, "--json"), &rep)
	if len(rep.Rendered) != 1 || rep.Rendered[0].Source != "flow.mmd" || m.count("/v1/diagram") != 3 {
		t.Fatalf("after edit: %+v, calls %d", rep.Rendered, m.count("/v1/diagram"))
	}
	t.Logf("build 3 after editing flow.mmd: rendered %v", rep.Rendered[0].Source)

	write("sub/arch.d2", "a -> b -> c")
	out := mustRun(t, "build", docs, "--dry-run", "--json")
	var dry map[string]any
	decodeJSON(t, out, &dry)
	stale, _ := dry["stale"].([]any)
	if dry["dry_run"] != true || len(stale) != 1 || dry["estimated_credits"].(float64) != 5 || m.count("/v1/diagram") != 3 {
		t.Fatalf("dry-run: %s calls %d", out, m.count("/v1/diagram"))
	}
	t.Logf("build --dry-run: stale=%d estimated_credits=%v calls=%d", len(stale), dry["estimated_credits"], m.count("/v1/diagram"))

	// One inline source.
	flowOut := filepath.Join(home, "flow-inline.svg")
	decodeJSON(t, mustRun(t, "build", "--source", "graph TD; Start-->Review-->Done", "--engine", "mermaid", "-o", flowOut, "--json"), &rep)
	if len(rep.Rendered) != 1 || m.lastBody("/v1/diagram")["diagram_source"] != "graph TD; Start-->Review-->Done" {
		t.Fatalf("inline build: %+v", rep)
	}
}

func seedShare(t *testing.T, s shareRow) {
	t.Helper()
	db := cqStore(context.Background())
	if db == nil {
		t.Fatal("no store")
	}
	if err := insertShare(context.Background(), db, s); err != nil {
		t.Fatal(err)
	}
}

func TestRefillLatestSendsOverridesWithoutKey(t *testing.T) {
	m, home := setupCQ(t)
	var shared plotResult
	decodeJSON(t, mustRun(t, "plot", "--labels", "Mon,Tue,Wed", "--data", "1,2,3", "--share", "--json"), &shared)
	if shared.Share == nil || shared.Share.ID == "" {
		t.Fatalf("plot --share: %+v", shared)
	}
	now := time.Now()
	// An older live share and a newer expired one: latest must skip both.
	seedShare(t, shareRow{ID: "cq-older", Kind: "chart", RenderURL: "x", CreatedAt: tsOf(now.Add(-48 * time.Hour)), ExpiresAt: tsOf(now.Add(24 * time.Hour))})
	seedShare(t, shareRow{ID: "cq-expired", Kind: "chart", RenderURL: "x", CreatedAt: tsOf(now.Add(time.Minute)), ExpiresAt: tsOf(now.Add(-time.Minute))})

	outPath := filepath.Join(home, "refill.png")
	var res refillResult
	decodeJSON(t, mustRun(t, "refill", "latest", "--labels", "Mon,Tue,Wed", "--data", "3,5,8", "-o", outPath, "--json"), &res)
	m.mu.Lock()
	lastPath, lastQ, lastKey := m.paths[len(m.paths)-1], m.queries[len(m.queries)-1], m.keys[len(m.keys)-1]
	m.mu.Unlock()
	if lastPath != "/v1/chart/render/"+shared.Share.ID || res.ID != shared.Share.ID {
		t.Fatalf("refill called %s (id %s), want the newest live share %s", lastPath, res.ID, shared.Share.ID)
	}
	if lastQ.Get("labels") != "Mon,Tue,Wed" || lastQ.Get("data1") != "3,5,8" {
		t.Fatalf("query = %v", lastQ)
	}
	if lastKey != "" {
		t.Fatalf("refill sent x-api-key %q; the public link needs none", lastKey)
	}
	if res.Credits != 0 || res.Bytes == 0 {
		t.Fatalf("refill result %+v", res)
	}
	t.Logf("refill: GET %s?%s x-api-key=%q credits=%d", lastPath, lastQ.Encode(), lastKey, res.Credits)

	_, _, err := runCQ(t, "refill", "gone", "-o", filepath.Join(home, "g.png"), "--json")
	if err == nil || exitCodeOf(err) != 3 || !strings.Contains(err.Error(), "expired") || !strings.Contains(err.Error(), "plot") {
		t.Fatalf("410: exit %d err %v", exitCodeOf(err), err)
	}
	t.Logf("refill 410: exit %d: %v", exitCodeOf(err), err)
}

func TestRefillLatestWithoutSharesIsUsageError(t *testing.T) {
	setupCQ(t)
	_, _, err := runCQ(t, "refill", "latest", "--labels", "a,b", "--data", "1,2", "--json")
	if exitCodeOf(err) != 2 {
		t.Fatalf("exit %d (%v), want 2", exitCodeOf(err), err)
	}
}

func TestSharesExpiringAndEmpty(t *testing.T) {
	m, _ := setupCQ(t)
	out, stderr, err := runCQ(t, "shares", "--json")
	if err != nil || strings.TrimSpace(out) != "[]" || stderr == "" {
		t.Fatalf("empty shares: out %q stderr %q err %v", out, stderr, err)
	}
	t.Logf("empty store: stdout=%s stderr=%q", strings.TrimSpace(out), strings.TrimSpace(stderr))
	now := time.Now()
	seedShare(t, shareRow{ID: "soon", Kind: "chart", RenderURL: "https://r/soon", ViewURL: "https://v/soon", CreatedAt: tsOf(now.Add(-70 * time.Hour)), ExpiresAt: tsOf(now.Add(2 * time.Hour))})
	seedShare(t, shareRow{ID: "later", Kind: "qrcode", RenderURL: "https://r/later", CreatedAt: tsOf(now), ExpiresAt: tsOf(now.Add(48 * time.Hour))})
	seedShare(t, shareRow{ID: "old", Kind: "chart", RenderURL: "https://r/old", CreatedAt: tsOf(now.Add(-100 * time.Hour)), ExpiresAt: tsOf(now.Add(-28 * time.Hour))})
	ids := func(args ...string) []string {
		var v []shareView
		decodeJSON(t, mustRun(t, append([]string{"shares", "--json"}, args...)...), &v)
		out := make([]string, 0)
		for _, s := range v {
			out = append(out, s.ID)
		}
		sort.Strings(out)
		return out
	}
	if got := ids("--expiring", "24h"); !reflect.DeepEqual(got, []string{"soon"}) {
		t.Fatalf("--expiring 24h = %v", got)
	}
	if got := ids(); !reflect.DeepEqual(got, []string{"later", "soon"}) {
		t.Fatalf("default = %v", got)
	}
	if got := ids("--all"); !reflect.DeepEqual(got, []string{"later", "old", "soon"}) {
		t.Fatalf("--all = %v", got)
	}
	if got := ids("--kind", "qrcode"); !reflect.DeepEqual(got, []string{"later"}) {
		t.Fatalf("--kind qrcode = %v", got)
	}
	md := mustRun(t, "shares", "--kind", "chart", "--markdown")
	if !strings.Contains(md, "[![chart soon](https://r/soon)](https://v/soon)") {
		t.Fatalf("--markdown = %q", md)
	}
	t.Logf("--expiring 24h=%v default=%v --all=%v", ids("--expiring", "24h"), ids(), ids("--all"))
	if m.total() != 0 {
		t.Fatalf("shares made %d HTTP calls", m.total())
	}
}

func TestSpendGroupsPaidAndReused(t *testing.T) {
	m, _ := setupCQ(t)
	var empty spendReport
	decodeJSON(t, mustRun(t, "spend", "--data-source", "local", "--json"), &empty)
	if len(empty.Rows) != 0 || m.total() != 0 {
		t.Fatalf("empty ledger: %+v calls %d", empty, m.total())
	}
	ctx := context.Background()
	db := cqStore(ctx)
	for _, r := range []ledgerRow{
		{Endpoint: "/v1/chart", Method: "POST", Credits: 5, Command: "plot", Status: 200},
		{Endpoint: "/v1/chart", Method: "POST", Credits: 5, Command: "chart create", Status: 200},
		{Endpoint: "/v1/chart", Method: "POST", Reused: true, Command: "plot", Status: 200},
		{Endpoint: "/v1/qrcode", Method: "POST", Credits: 3, Command: "batch", Status: 200},
		{Endpoint: "/v1/chart", Method: "POST", Credits: 0, Command: "plot", Status: 402},
	} {
		insertLedger(ctx, db, r)
	}
	var rep spendReport
	decodeJSON(t, mustRun(t, "spend", "--by", "endpoint", "--data-source", "local", "--json"), &rep)
	if m.total() != 0 {
		t.Fatalf("--data-source local made %d HTTP calls", m.total())
	}
	got := map[string]spendRow{}
	for _, r := range rep.Rows {
		got[r.Key] = r
	}
	c := got["/v1/chart"]
	if c.PaidCalls != 2 || c.Credits != 10 || c.ReusedCalls != 1 || c.CreditsSaved != 5 || got["/v1/qrcode"].Credits != 3 || rep.Totals.Credits != 13 || rep.Usage != nil {
		t.Fatalf("spend rows = %+v totals %+v", rep.Rows, rep.Totals)
	}
	t.Logf("spend by endpoint: /v1/chart paid=%d credits=%d reused=%d saved=%d; /v1/qrcode credits=%d; total=%d; http_calls=%d",
		c.PaidCalls, c.Credits, c.ReusedCalls, c.CreditsSaved, got["/v1/qrcode"].Credits, rep.Totals.Credits, m.total())

	decodeJSON(t, mustRun(t, "spend", "--by", "command", "--json"), &rep)
	if rep.Usage == nil || rep.Usage.Remaining != 880 || rep.Usage.PeriodEnd != "2026-12-31" || m.count("/v1/usage") != 1 {
		t.Fatalf("spend with usage: %+v", rep.Usage)
	}
	byCmd := map[string]int{}
	for _, r := range rep.Rows {
		byCmd[r.Key] = r.Credits
	}
	if byCmd["plot"] != 5 || byCmd["chart create"] != 5 || byCmd["batch"] != 3 {
		t.Fatalf("by command = %v", byCmd)
	}
}

func TestLabelLintExitCodesAndElementTypes(t *testing.T) {
	_, home := setupCQ(t)
	good := filepath.Join(home, "good.zpl")
	bad := filepath.Join(home, "bad.zpl")
	_ = os.WriteFile(good, []byte("^XA^FO10,10^A0N,20,20^FDHello^FS^XZ"), 0o600)
	_ = os.WriteFile(bad, []byte("^XA^FO9999,10^FDBAD^FS^XZ"), 0o600)

	var rep lintReport
	out, _, err := runCQ(t, "label", "lint", good, "--json")
	if err != nil {
		t.Fatalf("all valid: %v", err)
	}
	decodeJSON(t, out, &rep)
	r := rep.Results[0]
	if !r.Valid || r.Language != "zpl" || r.ElementsCount != 3 || !reflect.DeepEqual(r.ElementTypes, map[string]int{"text": 2, "box": 1}) || rep.Credits != 2 {
		t.Fatalf("lint good = %+v", rep)
	}
	t.Logf("lint good.zpl: exit 0 valid=%v elements=%d types=%v credits=%d", r.Valid, r.ElementsCount, r.ElementTypes, rep.Credits)

	out, _, err = runCQ(t, "label", "lint", good, bad, "--json")
	if exitCodeOf(err) != 6 {
		t.Fatalf("invalid file: exit %d (%v), want 6", exitCodeOf(err), err)
	}
	decodeJSON(t, out, &rep)
	if rep.Invalid != 1 || rep.Valid != 1 || rep.Results[1].Errors != 1 || len(rep.Results[1].Issues) != 2 || rep.Results[1].Issues[0].Command != "^FO" {
		t.Fatalf("lint bad = %+v", rep)
	}
	t.Logf("lint good+bad: exit %d invalid=%d issues=%v", exitCodeOf(err), rep.Invalid, rep.Results[1].Issues)

	_, _, err = runCQ(t, "label", "lint", "--source", "^XA^FDHello^FS^XZ", "--language", "zpl", "--max-credits", "1", "--json")
	if err != nil {
		t.Fatalf("budget: %v", err)
	}
	_, _, err = runCQ(t, "label", "lint", filepath.Join(home, "x.prn"), "--json")
	if exitCodeOf(err) != 2 {
		t.Fatalf("unknown extension: exit %d", exitCodeOf(err))
	}
}

func TestBatchBudgetThenResume(t *testing.T) {
	m, home := setupCQ(t)
	outDir := filepath.Join(home, "qr")
	var rep batchReport
	out, _, err := runCQ(t, "batch", "qrcode", "https://a.example", "https://b.example", "https://c.example", "--max-credits", "6", "--out-dir", outDir, "--format", "png", "--json")
	if err != nil {
		t.Fatalf("batch: %v\n%s", err, out)
	}
	decodeJSON(t, out, &rep)
	if rep.Rendered != 2 || rep.Skipped != 1 || rep.Credits != 6 || m.count("/v1/qrcode") != 2 {
		t.Fatalf("budgeted batch = %+v, calls %d", rep, m.count("/v1/qrcode"))
	}
	if b := m.lastBody("/v1/qrcode"); b["format"] != "png" || !strings.HasPrefix(anyString(b["data"]), "https://") {
		t.Fatalf("qrcode body = %v", b)
	}
	t.Logf("batch 1 (--max-credits 6): rendered=%d skipped=%d credits=%d calls=%d", rep.Rendered, rep.Skipped, rep.Credits, m.count("/v1/qrcode"))

	decodeJSON(t, mustRun(t, "batch", "qrcode", "https://a.example", "https://b.example", "https://c.example", "--out-dir", outDir, "--format", "png", "--json"), &rep)
	if rep.Resumed != 2 || rep.Rendered != 1 || rep.Credits != 3 || m.count("/v1/qrcode") != 3 {
		t.Fatalf("resume = %+v, calls %d", rep, m.count("/v1/qrcode"))
	}
	if _, err := os.Stat(filepath.Join(outDir, "manifest.json")); err != nil {
		t.Fatal(err)
	}
	t.Logf("batch 2 (resume): resumed=%d rendered=%d credits=%d calls=%d", rep.Resumed, rep.Rendered, rep.Credits, m.count("/v1/qrcode"))
}

func TestGeneratedShareLandsInShares(t *testing.T) {
	_, _ = setupCQ(t)
	out := mustRun(t, "qrcode", "--data", "https://www.chartquery.com", "--share")
	if !strings.Contains(out, "view_url") {
		t.Fatalf("qrcode --share printed %q", out)
	}
	shares, err := listShares(context.Background(), cqStore(context.Background()), "")
	if err != nil || len(shares) != 1 || shares[0].Kind != "qrcode" || !strings.HasPrefix(shares[0].ID, "qrcode-share-") {
		t.Fatalf("shares = %+v err %v", shares, err)
	}
	exp, _ := parseTS(shares[0].ExpiresAt)
	cre, _ := parseTS(shares[0].CreatedAt)
	if d := exp.Sub(cre); d < 71*time.Hour || d > 73*time.Hour {
		t.Fatalf("expiry window = %s, want 72h", d)
	}
	var n, credits int
	var command string
	_ = cqStore(context.Background()).DB().QueryRow(`SELECT COUNT(*), COALESCE(SUM(credits),0), COALESCE(MAX(command),'') FROM cq_ledger WHERE endpoint='/v1/qrcode'`).Scan(&n, &credits, &command)
	if n != 1 || credits != 3 || command != "qrcode" {
		t.Fatalf("ledger rows=%d credits=%d command=%q", n, credits, command)
	}
	t.Logf("generated qrcode --share: share %s kind=%s expires in %s; ledger credits=%d command=%q", shares[0].ID, shares[0].Kind, exp.Sub(cre), credits, command)
}

func TestNewCommandsHelpDryRunJSON(t *testing.T) {
	setupCQ(t)
	cmds := [][]string{{"plot"}, {"build"}, {"refill"}, {"shares"}, {"spend"}, {"label", "lint"}, {"wait"}, {"request"}, {"batch"}}
	for _, path := range cmds {
		out := mustRun(t, append(append([]string{}, path...), "--help")...)
		leaf := path[len(path)-1]
		usage := ""
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "chartquery-pp-cli "+strings.Join(path, " ")) && strings.HasSuffix(l, "[flags]") {
				usage = strings.TrimSpace(l)
			}
		}
		if usage == "" || strings.Contains(usage, "[command]") {
			t.Fatalf("%v --help usage line missing:\n%s", path, out)
		}
		dry := mustRun(t, append(append([]string{}, path...), "--dry-run", "--json")...)
		var env map[string]any
		decodeJSON(t, dry, &env)
		if env["dry_run"] != true || env["success"] != true {
			t.Fatalf("%v --dry-run --json = %s", path, dry)
		}
		t.Logf("%-10s usage %q; dry-run envelope action=%v", leaf, usage, env["action"])
	}
}

func TestWaitAndRequest(t *testing.T) {
	m, home := setupCQ(t)
	var job cqJob
	decodeJSON(t, mustRun(t, "wait", "job-123", "--json"), &job)
	if job.Status != "CompletedJob" || job.Progress != 100 || m.count("/v1/jobs/job-123") != 1 {
		t.Fatalf("wait = %+v", job)
	}
	_, _, waitErr := runCQ(t, "wait", "missing-job", "--json")
	if exitCodeOf(waitErr) != 3 {
		t.Fatalf("wait NotFound exit %d (%v), want 3", exitCodeOf(waitErr), waitErr)
	}
	var usage map[string]any
	decodeJSON(t, mustRun(t, "request", "/v1/usage", "--json"), &usage)
	if jsonPath(usage, "credits.remaining") != 880.0 {
		t.Fatalf("request /v1/usage = %v", usage)
	}
	out := filepath.Join(home, "qr.png")
	var rec requestReceipt
	decodeJSON(t, mustRun(t, "request", "/v1/qrcode", "--method", "POST", "--body", `{"data":"https://www.chartquery.com","format":"png"}`, "-o", out, "--json"), &rec)
	b, err := os.ReadFile(out)
	if err != nil || !bytes.HasPrefix(b, []byte("\x89PNG")) || rec.Bytes != len(b) {
		t.Fatalf("request image: %+v %v", rec, err)
	}
	t.Logf("wait: status=%s; wait NotFound exit %d; request /v1/qrcode wrote %d bytes", job.Status, exitCodeOf(waitErr), rec.Bytes)
}

func TestReviewFixes(t *testing.T) {
	m, home := setupCQ(t)

	// Non-finite inline values are usage errors, never a broken JSON body.
	for _, v := range []string{"1,NaN", "Inf,2"} {
		_, _, err := runCQ(t, "plot", "--labels", "a,b", "--data", v, "--print-config", "--json")
		if exitCodeOf(err) != 2 {
			t.Fatalf("--data %s: exit %d (%v), want 2", v, exitCodeOf(err), err)
		}
	}
	if _, ok := parseNumber("NaN"); ok {
		t.Fatal("parseNumber accepted NaN")
	}

	// Two sources that map to one output: one renders, the other fails
	// without a call; the run exits 5.
	docs := filepath.Join(home, "dup")
	_ = os.MkdirAll(docs, 0o755)
	_ = os.WriteFile(filepath.Join(docs, "a.mmd"), []byte("graph TD; A-->B"), 0o600)
	_ = os.WriteFile(filepath.Join(docs, "a.mermaid"), []byte("graph TD; C-->D"), 0o600)
	_ = os.WriteFile(filepath.Join(docs, "notes.txt"), []byte("not a diagram"), 0o600)
	out, _, err := runCQ(t, "build", docs, "--json")
	var rep buildReport
	decodeJSON(t, out, &rep)
	if exitCodeOf(err) != 5 || len(rep.Rendered) != 1 || len(rep.Failed) != 1 || m.count("/v1/diagram") != 1 || rep.Credits != 5 {
		t.Fatalf("collision build: exit %d rep %+v calls %d", exitCodeOf(err), rep, m.count("/v1/diagram"))
	}
	// One file with an unknown extension and no --engine is a usage error.
	if _, _, err := runCQ(t, "build", filepath.Join(docs, "notes.txt"), "--json"); exitCodeOf(err) != 2 {
		t.Fatalf("unknown extension: exit %d (%v)", exitCodeOf(err), err)
	}
	if _, _, err := runCQ(t, "build", docs, "--source", "graph TD; A-->B", "--engine", "mermaid"); exitCodeOf(err) != 2 {
		t.Fatalf("--source with a folder: exit %d (%v)", exitCodeOf(err), err)
	}

	// batch refuses share/is_async bodies (JSON answers, billed, no image).
	before := m.count("/v1/qrcode")
	if _, _, err := runCQ(t, "batch", "qrcode", "https://a.example", "--param", "share=true", "--out-dir", filepath.Join(home, "b")); exitCodeOf(err) != 2 || m.count("/v1/qrcode") != before {
		t.Fatalf("batch share: exit %d (%v)", exitCodeOf(err), err)
	}

	// An API error is a failed check (exit 5), not invalid printer code (6).
	var lr lintReport
	out, _, err = runCQ(t, "label", "lint", "--source", "^XA APIERR ^XZ", "--language", "zpl", "--json")
	if exitCodeOf(err) != 5 {
		t.Fatalf("lint API error: exit %d (%v), want 5", exitCodeOf(err), err)
	}
	good := filepath.Join(home, "ok.zpl")
	broken := filepath.Join(home, "apierr.zpl")
	_ = os.WriteFile(good, []byte("^XA^FDHello^FS^XZ"), 0o600)
	_ = os.WriteFile(broken, []byte("^XA APIERR ^XZ"), 0o600)
	out, _, err = runCQ(t, "label", "lint", good, broken, "--json")
	decodeJSON(t, out, &lr)
	if exitCodeOf(err) != 5 || lr.Failed != 1 || lr.Invalid != 0 || lr.Valid != 1 {
		t.Fatalf("lint good+apierr: exit %d rep %+v", exitCodeOf(err), lr)
	}

	// refill latest skips a stored share whose id is not well formed.
	db := cqStore(context.Background())
	if err := insertShare(context.Background(), db, shareRow{ID: "../../evil", Kind: "chart", RenderURL: "x", CreatedAt: nowTS(), ExpiresAt: tsOf(time.Now().Add(time.Hour))}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCQ(t, "refill", "latest", "--data", "1,2"); exitCodeOf(err) != 2 || m.count("/v1/chart/render") != 0 {
		t.Fatalf("refill malformed stored id: exit %d (%v), calls %d", exitCodeOf(err), err, m.count("/v1/chart/render"))
	}
}

func TestWriteBlobConcurrentSameContent(t *testing.T) {
	_, _ = setupCQ(t)
	body := []byte("\x89PNG same bytes")
	sum := sha256Hex(body)
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := writeBlob(sum, "png", body); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent writeBlob: %v", err)
	}
}
