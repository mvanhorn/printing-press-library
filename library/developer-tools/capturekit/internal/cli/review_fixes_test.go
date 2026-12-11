// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// URLs whose host or path fold to the same slug get separate capture and
// Markdown files, and a batch writes one file per URL.
func TestFileNamesKeepFoldedURLsApart(t *testing.T) {
	a, b := "https://a.b.example/docs", "https://a-b.example/docs"
	if captureFileName(a, map[string]string{}, "png") == captureFileName(b, map[string]string{}, "png") {
		t.Fatalf("capture names collide: %s", captureFileName(a, map[string]string{}, "png"))
	}
	if markdownPath("corpus", a) == markdownPath("corpus", b) {
		t.Fatalf("markdown paths collide: %s", markdownPath("corpus", a))
	}
	if docFileName(a, "content") == docFileName(b, "content") {
		t.Fatalf("document names collide: %s", docFileName(a, "content"))
	}
	m, home := setupCK(t)
	dir := filepath.Join(home, "shots")
	stdout, stderr, err := runCK(t, "batch", "capture", a, b, "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("batch: %v %s", err, stderr)
	}
	var v batchView
	decodeOut(t, stdout, &v)
	if v.Succeeded != 2 || m.count("/v1/capture") != 2 || v.Results[0].File == v.Results[1].File {
		t.Fatalf("batch: %+v", v)
	}
	for _, it := range v.Results {
		if _, err := os.Stat(it.File); err != nil {
			t.Fatalf("missing %s: %v", it.File, err)
		}
	}
}

// A capture made through one proxy is neither reused nor resumed for
// another proxy, and the proxy value is never stored.
func TestProxyIsPartOfCaptureIdentity(t *testing.T) {
	u := "https://capturekit.dev/pricing"
	none := canonicalCaptureOptions(map[string]string{"url": u})
	one := canonicalCaptureOptions(map[string]string{"url": u, "proxy": "http://user:pw1@fr.proxy.example:8080"})
	two := canonicalCaptureOptions(map[string]string{"url": u, "proxy": "http://user:pw1@us.proxy.example:8080"})
	h0, h1, h2 := captureOptionsHash(u, none), captureOptionsHash(u, one), captureOptionsHash(u, two)
	if h0 == h1 || h1 == h2 || h0 == h2 {
		t.Fatalf("proxy must change the capture identity: %s %s %s", h0, h1, h2)
	}
	if strings.Contains(one[proxyIDKey], "proxy") || one["proxy"] != "" {
		t.Fatalf("raw proxy kept in options: %v", one)
	}

	m, home := setupCK(t)
	dir := filepath.Join(home, "shots")
	run := func(proxy string) batchView {
		t.Helper()
		stdout, stderr, err := runCK(t, "batch", "capture", u, "--dir", dir, "--param", "proxy="+proxy, "--json")
		if err != nil {
			t.Fatalf("batch: %v %s", err, stderr)
		}
		var v batchView
		decodeOut(t, stdout, &v)
		return v
	}
	run("http://user:pw1@fr.proxy.example:8080")
	if v := run("http://user:pw1@fr.proxy.example:8080"); v.Resumed != 1 || m.count("/v1/capture") != 1 {
		t.Fatalf("same proxy must resume: %+v", v)
	}
	if v := run("http://user:pw1@us.proxy.example:8080"); v.Credits != 1 || v.Resumed != 0 || v.Reused != 0 || m.count("/v1/capture") != 2 {
		t.Fatalf("another proxy must call the API: %+v (calls %d)", v, m.count("/v1/capture"))
	}
	db := ckStore(context.Background())
	rows, err := db.DB().Query(`SELECT options_json FROM ck_captures UNION ALL SELECT params_json FROM ck_requests`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		if strings.Contains(s, "proxy.example") || strings.Contains(s, "pw1") {
			t.Fatalf("proxy stored locally: %s", s)
		}
	}
	b, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if strings.Contains(string(b), "proxy.example") || strings.Contains(string(b), "pw1") {
		t.Fatalf("proxy written to the manifest:\n%s", b)
	}
}

// local-data purge lists the captures folder as store data with its size and
// deletes it, for a full purge and for --only store.
func TestLocalDataPurgeRemovesCaptures(t *testing.T) {
	for name, only := range map[string][]string{"full": nil, "only-store": {"--only", "store"}} {
		t.Run(name, func(t *testing.T) { purgeCapturesCase(t, only) })
	}
}

func purgeCapturesCase(t *testing.T, only []string) {
	_, home := setupCK(t)
	{
		if _, stderr, err := runCK(t, "shot", "https://capturekit.dev", "-o", filepath.Join(home, "one.png"), "--reuse-within", "0s", "--json"); err != nil {
			t.Fatalf("shot: %v %s", err, stderr)
		}
		dir := blobDir()
		if entries, err := os.ReadDir(dir); err != nil || len(entries) == 0 {
			t.Fatalf("no stored capture in %s (%v)", dir, err)
		}
		stdout, _, err := runCK(t, append([]string{"local-data", "purge", "--json"}, only...)...)
		if err != nil {
			t.Fatal(err)
		}
		var dry struct {
			Targets []localDataTarget `json:"targets"`
		}
		decodeOut(t, stdout, &dry)
		found := false
		for _, tg := range dry.Targets {
			if tg.Path == dir && tg.Kind == localDataKindStore && tg.Bytes > 0 {
				found = true
			}
		}
		if !found {
			t.Fatalf("dry run %v does not list %s with its bytes:\n%s", only, dir, stdout)
		}
		if _, _, err := runCK(t, append([]string{"local-data", "purge", "--yes", "--json"}, only...)...); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("captures folder still present after purge %v: %v", only, err)
		}
	}
}

// A POST capture or content call is recorded like a GET one: the target URL
// in the ledger, the capture or document in the local history (so shot reuses
// it), and the body reaches the API unchanged.
func TestPostResultsAreRecorded(t *testing.T) {
	m, home := setupCK(t)
	body := `{"url":"https://capturekit.dev/pricing","format":"png","full_page":false}`
	if _, stderr, err := runCK(t, "request", "/v1/capture", "--method", "POST", "--body", body, "--output", filepath.Join(home, "p.png")); err != nil {
		t.Fatalf("request: %v %s", err, stderr)
	}
	m.mu.Lock()
	sent := m.bodies[len(m.bodies)-1]
	m.mu.Unlock()
	if !strings.Contains(sent, `"url":"https://capturekit.dev/pricing"`) {
		t.Fatalf("POST body not sent intact: %q", sent)
	}
	db := ckStore(context.Background())
	var target string
	if err := db.DB().QueryRow(`SELECT target_url FROM ck_requests WHERE path = '/v1/capture' ORDER BY id DESC LIMIT 1`).Scan(&target); err != nil || target != "https://capturekit.dev/pricing" {
		t.Fatalf("ledger target_url = %q (%v)", target, err)
	}
	var n int
	_ = db.DB().QueryRow(`SELECT COUNT(*) FROM ck_captures WHERE url = 'https://capturekit.dev/pricing'`).Scan(&n)
	if n != 1 {
		t.Fatalf("POST capture not in history: %d rows", n)
	}
	if _, stderr, err := runCK(t, "shot", "https://capturekit.dev/pricing", "-o", filepath.Join(home, "s.png"), "--json"); err != nil {
		t.Fatalf("shot: %v %s", err, stderr)
	}
	if m.count("/v1/capture") != 1 {
		t.Fatalf("shot did not reuse the POST capture: %d calls", m.count("/v1/capture"))
	}
	if _, stderr, err := runCK(t, "request", "/v1/content", "--method", "POST", "--body", `{"url":"https://capturekit.dev"}`, "--json"); err != nil {
		t.Fatalf("request content: %v %s", err, stderr)
	}
	_ = db.DB().QueryRow(`SELECT COUNT(*) FROM ck_documents WHERE kind = 'content' AND url = 'https://capturekit.dev/'`).Scan(&n)
	if n != 1 {
		t.Fatalf("POST content not in history: %d rows", n)
	}
}
