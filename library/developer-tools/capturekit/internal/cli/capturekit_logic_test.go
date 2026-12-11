// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func solidPNG(t *testing.T, w, h int, fill color.Color, redStripe int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < redStripe {
				img.Set(x, y, color.RGBA{R: 255, A: 255})
			} else {
				img.Set(x, y, fill)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCanonicalURL(t *testing.T) {
	cases := map[string]string{
		"capturekit.dev":                       "https://capturekit.dev/",
		"HTTPS://CaptureKit.dev:443/Pricing#x": "https://capturekit.dev/Pricing",
		"http://user:pw@example.com:80/a?b=1":  "http://example.com/a?b=1",
		"https://example.com:8443":             "https://example.com:8443/",
	}
	for in, want := range cases {
		if got := canonicalURL(in); got != want {
			t.Errorf("canonicalURL(%q) = %q, want %q", in, got, want)
		}
	}
	if h := hostOf("https://www.CaptureKit.dev/x"); h != "capturekit.dev" {
		t.Errorf("hostOf = %q", h)
	}
	if _, err := validTargetURL("not a url"); err == nil {
		t.Error("validTargetURL accepted a bare word")
	}
	if _, err := validTargetURL("ftp://example.com"); err == nil {
		t.Error("validTargetURL accepted ftp")
	}
}

func TestCaptureOptionsHash(t *testing.T) {
	u := "https://capturekit.dev"
	a := canonicalCaptureOptions(map[string]string{"url": u, "format": "png", "cache": "true", "s3_secret_key": "x", "full_page": "false"})
	b := canonicalCaptureOptions(map[string]string{"url": u})
	if len(a) != 0 || captureOptionsHash(u, a) != captureOptionsHash(u+"/", b) {
		t.Fatalf("defaults and noise should not change the hash: %v", a)
	}
	c := canonicalCaptureOptions(map[string]string{"url": u, "format": "jpg", "device": "ipad"})
	if c["format"] != "jpeg" || c["device"] != "ipad" {
		t.Fatalf("jpg should fold to jpeg: %v", c)
	}
	if captureOptionsHash(u, c) == captureOptionsHash(u, b) {
		t.Fatal("device and format must change the hash")
	}
}

func TestCaptureFileName(t *testing.T) {
	cases := []struct {
		url  string
		opts map[string]string
		ext  string
		want string
	}{
		{"https://capturekit.dev", map[string]string{}, "png", "capturekit-dev_home-%s_desktop.png"},
		{"https://www.capturekit.dev/pricing", map[string]string{"device": "iphone_14_pro"}, "png", "capturekit-dev_pricing-%s_iphone-14-pro.png"},
		{"https://capturekit.dev/blog/a", map[string]string{"viewport_width": "1440", "viewport_height": "900", "full_page": "true"}, "pdf", "capturekit-dev_blog-a-%s_1440x900-full.pdf"},
	}
	for _, c := range cases {
		c.want = fmt.Sprintf(c.want, sha256Hex([]byte(canonicalURL(c.url)))[:8])
		if got := captureFileName(c.url, c.opts, c.ext); got != c.want {
			t.Errorf("captureFileName(%s) = %q, want %q", c.url, got, c.want)
		}
	}
}

func TestPixelDiff(t *testing.T) {
	white := color.RGBA{255, 255, 255, 255}
	a := solidPNG(t, 10, 10, white, 0)
	if r, _, _, ok := pixelDiff(a, a, 16); !ok || r != 0 {
		t.Fatalf("identical images: ratio %v ok %v", r, ok)
	}
	b := solidPNG(t, 10, 10, white, 3) // 30% of pixels red
	r, mask, _, ok := pixelDiff(a, b, 16)
	if !ok || r < 0.29 || r > 0.31 || mask == nil {
		t.Fatalf("stripe: ratio %v ok %v", r, ok)
	}
	c := solidPNG(t, 12, 10, white, 0)
	if r, _, note, ok := pixelDiff(a, c, 16); !ok || r != 1 || !strings.Contains(note, "dimensions") {
		t.Fatalf("size change: ratio %v note %q", r, note)
	}
	if _, _, _, ok := pixelDiff([]byte("%PDF-1.4"), a, 16); ok {
		t.Fatal("PDF bytes must not decode")
	}
}

func TestComparePageDocs(t *testing.T) {
	prev := map[string]any{"data": map[string]any{
		"metadata": map[string]any{"title": "Old", "description": "Same"},
		"links":    map[string]any{"internal": []any{"/a", "/b"}, "external": []any{"https://x.dev"}},
	}}
	cur := map[string]any{"data": map[string]any{
		"metadata": map[string]any{"title": "New", "description": "Same"},
		"links":    map[string]any{"internal": []any{"/a"}, "external": []any{"https://x.dev", "https://y.dev"}},
	}}
	changes, added, removed := comparePageDocs(prev, cur)
	if len(changes) != 1 || changes[0].Field != "title" || changes[0].After != "New" {
		t.Fatalf("changes = %+v", changes)
	}
	if len(added["external"]) != 1 || added["external"][0] != "https://y.dev" || len(removed["internal"]) != 1 {
		t.Fatalf("added %v removed %v", added, removed)
	}
	c2, a2, r2 := comparePageDocs(prev, prev)
	if len(c2) != 0 || linkCount(a2)+linkCount(r2) != 0 {
		t.Fatal("identical documents must not report drift")
	}
}

func TestFlattenLeads(t *testing.T) {
	doc := func(url, at, body string) docRow {
		return docRow{URL: canonicalURL(url), Host: hostOf(url), At: at, Body: []byte(body)}
	}
	docs := []docRow{
		doc("https://a.dev", "2026-12-02", `{"data":{"emails":["Sales@A.dev","mailto:sales@a.dev"],"phoneNumbers":["+33 1 23 45 67 89"],"categories":["SaaS"]}}`),
		doc("https://b.dev", "2026-12-01", `{"data":{"emails":["sales@a.dev"],"phoneNumbers":["+33-1-23-45-67-89"]}}`),
		doc("https://a.dev", "2026-11-01", `{"data":{"emails":["old@a.dev"]}}`), // older analysis of a.dev: ignored
	}
	rows := flattenLeads(docs, "")
	if len(rows) != 2 {
		t.Fatalf("want 2 deduplicated rows, got %+v", rows)
	}
	for _, r := range rows {
		if len(r.Domains) != 2 {
			t.Errorf("%s should be seen on both domains: %v", r.Value, r.Domains)
		}
		if r.Value == "old@a.dev" {
			t.Error("an older analysis of the same URL leaked in")
		}
	}
	if got := flattenLeads(docs, "phone"); len(got) != 1 || got[0].Kind != "phone" {
		t.Fatalf("kind filter: %+v", got)
	}
	if got := flattenLeads(nil, ""); got == nil || len(got) != 0 {
		t.Fatal("no documents must give an empty, non-nil list")
	}
}

func TestMarkdownFrontMatterRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := markdownPath(dir, "https://capturekit.dev/docs/start?x=1")
	if !strings.HasPrefix(filepath.Base(p), "docs-start-") || filepath.Base(filepath.Dir(p)) != "capturekit-dev" {
		t.Fatalf("markdownPath = %s", p)
	}
	doc := renderMarkdownDoc("https://capturekit.dev/", `Title "quoted"`, "", "2026-12-05", "abc123", "# Hello\n")
	if err := writeOutputFile(p, doc); err != nil {
		t.Fatal(err)
	}
	if got := existingContentHash(p); got != "abc123" {
		t.Fatalf("existingContentHash = %q", got)
	}
	if !strings.Contains(string(doc), `title: "Title \"quoted\""`) {
		t.Fatalf("front matter not quoted:\n%s", doc)
	}
}

func TestProjectRunway(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	b := &spendBalance{Remaining: 100, RenewalDate: "2026-12-25"}
	projectRunway(b, 30, 10, now) // 3/day: 33 days left, renewal in 20
	if b.BurnPerDay != 3 || b.LastsUntilRenewal == nil || !*b.LastsUntilRenewal {
		t.Fatalf("runway %+v", b)
	}
	b2 := &spendBalance{Remaining: 10, RenewalDate: "2026-12-25"}
	projectRunway(b2, 30, 10, now)
	if b2.LastsUntilRenewal == nil || *b2.LastsUntilRenewal {
		t.Fatalf("10 credits at 3/day cannot last 20 days: %+v", b2)
	}
}

func TestSecretsStayOffRecords(t *testing.T) {
	p := cleanParams(map[string]string{"url": "https://x.dev", "s3_secret_key": "S", "proxy": "http://u:p@h:1", "format": "png"})
	if _, ok := p["s3_secret_key"]; ok {
		t.Fatal("secret kept")
	}
	if _, ok := p["proxy"]; ok {
		t.Fatal("proxy kept")
	}
	if redactURLSecrets("https://u:pw@x.dev/?X-Amz-Signature=abc") != "https://x.dev/?X-Amz-Signature=REDACTED" {
		t.Fatalf("redactURLSecrets = %s", redactURLSecrets("https://u:pw@x.dev/?X-Amz-Signature=abc"))
	}
}

func TestPrepareOutgoingS3(t *testing.T) {
	t.Setenv(s3SecretEnv, "env-secret-value")
	t.Setenv(s3AccessEnv, "")
	req := httptest.NewRequest(http.MethodGet, "https://api.capturekit.dev/v1/capture?url=x&s3_bucket=b&s3_access_key_id=", nil)
	req.Header.Set("Accept", "application/pdf")
	out := prepareOutgoing(req)
	q := out.URL.Query()
	if q.Get("s3_secret_key") != "env-secret-value" || q.Has("s3_access_key_id") {
		t.Fatalf("outgoing query = %s", out.URL.RawQuery)
	}
	if out.Header.Get("Accept") != "*/*" {
		t.Fatalf("Accept = %q", out.Header.Get("Accept"))
	}
	if req.URL.Query().Has("s3_secret_key") {
		t.Fatal("the original request must not be modified")
	}
	plain := httptest.NewRequest(http.MethodGet, "https://api.capturekit.dev/v1/capture?url=x", nil)
	if prepareOutgoing(plain).URL.Query().Has("s3_secret_key") {
		t.Fatal("no S3 upload: the secret must not be sent")
	}
	if s := scrubSecrets("bad key env-secret-value"); strings.Contains(s, "env-secret-value") {
		t.Fatalf("scrubSecrets = %s", s)
	}
}

func TestSetDiffAndSlug(t *testing.T) {
	a, r := setDiff([]string{"x", "y"}, []string{"y", "z"})
	if len(a) != 1 || a[0] != "z" || len(r) != 1 || r[0] != "x" {
		t.Fatalf("setDiff = %v %v", a, r)
	}
	if slugify("Hello, World/Page", 0) != "hello-world-page" {
		t.Fatal(slugify("Hello, World/Page", 0))
	}
	if d, err := normalizeDevice("iPhone 14 Pro"); err != nil || d != "iphone_14_pro" {
		t.Fatalf("normalizeDevice = %q %v", d, err)
	}
	if _, err := normalizeDevice("nokia_3310"); err == nil {
		t.Fatal("unknown device accepted")
	}
	if w, h, err := parseViewport("1440x900"); err != nil || w != 1440 || h != 900 {
		t.Fatalf("parseViewport = %d %d %v", w, h, err)
	}
}

func TestFileNamesDoNotCollide(t *testing.T) {
	names := map[string]bool{}
	for _, u := range []string{
		"https://shop.dev/item?id=1", "https://shop.dev/item?id=2",
		"https://shop.dev/a-b", "https://shop.dev/a/b", "https://shop.dev/Docs", "https://shop.dev/docs",
		"https://shop.dev/", "https://shop.dev/home", "https://shop.dev/pricing/", "https://shop.dev/pricing", "https://shop.dev/a//b",
	} {
		n := captureFileName(u, map[string]string{}, "png")
		if names[n] {
			t.Fatalf("%s reuses file name %s", u, n)
		}
		names[n] = true
	}
	if n := captureFileName("https://x.dev/", map[string]string{"viewport_width": "1/../../tmp/x"}, "png"); strings.Contains(n, "/") {
		t.Fatalf("viewport value escaped the file name: %s", n)
	}
}

func TestStoreURLRedactsSignatures(t *testing.T) {
	got := storeURL("https://bucket.s3.amazonaws.com/a.png?X-Amz-Signature=abc&x=1")
	if strings.Contains(got, "abc") || !strings.Contains(got, "x=1") {
		t.Fatalf("storeURL = %s", got)
	}
}

func TestSanitizeJobBody(t *testing.T) {
	t.Setenv(s3SecretEnv, "env-secret-value")
	body := []byte(`{"id":"j1","status":"Error","args":{"url":"https://x.dev","s3_secret_key":"env-secret-value","proxy":"http://u:p@h:1"},"error":"bad key env-secret-value via http://u:p@h:1"}`)
	out := string(sanitizeBody(body, true))
	for _, leak := range []string{"env-secret-value", "u:p@"} {
		if strings.Contains(out, leak) {
			t.Fatalf("%q leaked: %s", leak, out)
		}
	}
}

func TestS3EnvNotUsedUnderMCP(t *testing.T) {
	t.Setenv(s3SecretEnv, "env-secret-value")
	t.Setenv(s3AccessEnv, "env-access-value")
	t.Setenv("CAPTUREKIT_MCP_CHILD", "1")
	req := httptest.NewRequest(http.MethodGet, "https://api.capturekit.dev/v1/capture?url=x&s3_bucket=b", nil)
	if q := prepareOutgoing(req).URL.Query(); q.Has("s3_secret_key") || q.Has("s3_access_key_id") {
		t.Fatalf("env credentials attached under MCP: %s", q.Encode())
	}
}

func TestBatchManifestNeedsSameRun(t *testing.T) {
	p := filepath.Join(t.TempDir(), "manifest.json")
	raw := []byte(`{"endpoint":"/v1/content","params":{"include_markdown":"true"},"items":[{"url":"https://x.dev/","ok":true}]}`)
	if err := writeOutputFile(p, raw); err != nil {
		t.Fatal(err)
	}
	if items, same := readBatchManifest(p, "/v1/content", map[string]string{"include_markdown": "true"}); !same || len(items) != 1 {
		t.Fatalf("same run not resumed: %v %v", items, same)
	}
	if items, same := readBatchManifest(p, "/v1/analyze", map[string]string{"include_markdown": "true"}); same || len(items) != 0 {
		t.Fatal("another endpoint must not resume")
	}
	if _, same := readBatchManifest(p, "/v1/content", map[string]string{}); same {
		t.Fatal("other --param values must not resume")
	}
}

func TestSanitizeJobKeepsResult(t *testing.T) {
	body := []byte(`{"id":"j1","status":"CompletedJob","args":{"url":"https://x.dev"},"result":{"data":{"links":["ssh://git@github.com/a"],"n":12345678901}}}`)
	if out := sanitizeBody(body, true); string(out) != string(body) {
		t.Fatalf("clean job body was rewritten: %s", out)
	}
}

func TestS3EnvNotUsedInMCPServer(t *testing.T) {
	t.Setenv(s3SecretEnv, "env-secret-value")
	t.Setenv("CAPTUREKIT_LEARN_SURFACE", "mcp")
	req := httptest.NewRequest(http.MethodGet, "https://api.capturekit.dev/v1/capture?url=x&s3_bucket=b", nil)
	if prepareOutgoing(req).URL.Query().Has("s3_secret_key") {
		t.Fatal("env credentials attached in the MCP server process")
	}
}
