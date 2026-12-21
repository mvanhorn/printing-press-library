// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// mockPiloterr serves canned answers by path and counts hits per path+query.
type mockPiloterr struct {
	mu    sync.Mutex
	hits  map[string]int
	order []string
	reply func(r *http.Request) (int, string)
}

func (m *mockPiloterr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	m.hits[r.URL.Path+"?"+r.URL.Query().Get("query")]++
	m.order = append(m.order, r.URL.Path)
	m.mu.Unlock()
	status, body := m.reply(r)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func (m *mockPiloterr) count(key string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hits[key]
}

// runPiloterr points the CLI at srv with a throwaway home and runs args.
func runPiloterr(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := RootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return out.String() + errOut.String(), err
}

func setupMock(t *testing.T, reply func(r *http.Request) (int, string)) (*mockPiloterr, *httptest.Server) {
	t.Helper()
	m := &mockPiloterr{hits: map[string]int{}, reply: reply}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	t.Setenv("PILOTERR_HOME", t.TempDir())
	t.Setenv("PILOTERR_BASE_URL", srv.URL)
	t.Setenv("PILOTERR_API_KEY", "test-key-not-real")
	t.Setenv("PILOTERR_CONFIG", t.TempDir()+"/config.toml")
	return m, srv
}

type storedRow struct {
	key, errText string
	credits      int
	cacheHit     bool
}

func storedRows(t *testing.T) []storedRow {
	t.Helper()
	db := piloterrStore(context.Background())
	if db == nil {
		t.Fatal("no local store")
	}
	rows, err := db.DB().Query(`SELECT request_key, error, credits, cache_hit FROM piloterr_requests ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []storedRow
	for rows.Next() {
		var r storedRow
		if err := rows.Scan(&r.key, &r.errText, &r.credits, &r.cacheHit); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func TestBatchSoftFailNotChargedOrReused(t *testing.T) {
	m, _ := setupMock(t, func(r *http.Request) (int, string) {
		if r.URL.Query().Get("query") == "bad" {
			return 200, `{"error":"no answer for this query"}`
		}
		return 200, `{"organic_results":[{"position":1,"title":"A","link":"https://a.example/","domain":"a.example"}]}`
	})
	out, _ := runPiloterr(t, "batch", "google search", "good", "bad", "--json", "--reuse", "24h")
	if !strings.Contains(out, `"failed": 1`) && !strings.Contains(out, `"failed":1`) {
		t.Fatalf("expected one failed input, got:\n%s", out)
	}
	var charged, softFail int
	for _, r := range storedRows(t) {
		if strings.Contains(r.key, "query=bad") {
			softFail++
			if r.credits != 0 || r.errText == "" {
				t.Errorf("soft-fail row: credits=%d error=%q, want 0 and an error", r.credits, r.errText)
			}
		} else {
			charged += r.credits
		}
	}
	if softFail != 1 || charged != 100 {
		t.Fatalf("softFail rows=%d charged=%d, want 1 and 100", softFail, charged)
	}
	// Second run: the good answer is reused, the soft-fail is asked again.
	_, _ = runPiloterr(t, "batch", "google search", "good", "bad", "--json", "--reuse", "24h")
	if n := m.count("/v2/google/search?good"); n != 1 {
		t.Errorf("good query hit the API %d times, want 1 (reused)", n)
	}
	if n := m.count("/v2/google/search?bad"); n != 2 {
		t.Errorf("soft-failed query hit the API %d times, want 2 (not reused)", n)
	}
}

func TestRequestKeyKeepsNoSecrets(t *testing.T) {
	setupMock(t, func(r *http.Request) (int, string) { return 200, `{"ok":true}` })
	_, err := runPiloterr(t, "request", "/v2/website/crawler", "--param", "query=https://example.com",
		"--param", "token=SUPERSECRET", "--param", "proxy=http://user:pw@proxy.example:8080", "--json")
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	rows := storedRows(t)
	if len(rows) == 0 {
		t.Fatal("no request recorded")
	}
	for _, r := range rows {
		if strings.Contains(r.key, "SUPERSECRET") || strings.Contains(r.key, "pw@") {
			t.Fatalf("secret stored in request_key: %s", r.key)
		}
	}
	if k := requestKey("/p", map[string]string{"token": "a"}); strings.Contains(k, "token=a") {
		t.Errorf("secret kept in key: %s", k)
	}
	if carriesSecret(map[string]string{"query": "x"}) || !carriesSecret(map[string]string{"token": "t"}) {
		t.Error("carriesSecret misclassifies")
	}
	if got := scrubSecretValues(`bad "s3_secret_key": "S3X"`, map[string]string{"s3_secret_key": "S3X"}); strings.Contains(got, "S3X") {
		t.Errorf("secret echoed in error kept: %s", got)
	}
}

// A captcha page skips rendering: only WebUnlocker gets past it.
func TestFetchEscalatesPastBlockPage(t *testing.T) {
	good := `"<html><head><title>Shop</title></head><body>` + strings.Repeat("<p>real product text</p>", 80) + `</body></html>"`
	m, _ := setupMock(t, func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/v2/website/crawler":
			return 200, `"<html><body>Please verify you are a human. captcha</body></html>"`
		case "/v2/website/webunlocker":
			return 200, good
		}
		return 404, `{"error":"unexpected path"}`
	})
	out, err := runPiloterr(t, "fetch", "https://shop.example/item", "--json", "--reuse", "0")
	if err != nil {
		t.Fatalf("fetch: %v\n%s", err, out)
	}
	if got := strings.Join(m.order, ","); got != "/v2/website/crawler,/v2/website/webunlocker" {
		t.Fatalf("rungs called: %s", got)
	}
	if !strings.Contains(out, "webunlocker") || !strings.Contains(out, "real product text") {
		t.Fatalf("expected the WebUnlocker answer with its HTML, got:\n%.400s", out)
	}
}

func TestWorkflowCostsMatchEndpointPrices(t *testing.T) {
	p := creditsForPath
	fetchMax := p("/v2/website/crawler") + p("/v2/website/rendering") + p("/v2/website/webunlocker")
	if got := workflowCosts["fetch"]; got.Min != p("/v2/website/crawler") || got.Max != fetchMax+p("/v2/website/antibot") {
		t.Errorf("fetch costs %d-%d, endpoints give %d-%d", got.Min, got.Max, p("/v2/website/crawler"), fetchMax+p("/v2/website/antibot"))
	}
	enrichMax, enrichMin := 0, 0
	for _, s := range enrichSources {
		enrichMax += p(s.Path)
		if enrichMin == 0 || p(s.Path) < enrichMin {
			enrichMin = p(s.Path)
		}
	}
	if got := workflowCosts["enrich"]; got.Max != enrichMax || got.Min != enrichMin {
		t.Errorf("enrich costs %d-%d, endpoints give %d-%d", got.Min, got.Max, enrichMin, enrichMax)
	}
	search := p("/v2/google/search")
	if got := workflowCosts["serp-pages"]; got.Min != search+3*p("/v2/website/crawler") || got.Max != search+3*(fetchMax+p("/v2/website/antibot")) {
		t.Errorf("serp-pages costs %d-%d disagree with endpoint prices", got.Min, got.Max)
	}
	priceMax := 0
	for _, path := range retailerPaths {
		priceMax = max(priceMax, p(path))
	}
	priceMax = max(priceMax, p("/v2/amazon/product")+p("/v2/amazon/product/offer"))
	if got := workflowCosts["price-track"]; got.Min != p("/v2/amazon/product") || got.Max != priceMax {
		t.Errorf("price-track costs %d-%d, endpoints give %d-%d", got.Min, got.Max, p("/v2/amazon/product"), priceMax)
	}
	if got := workflowCosts["serp-track"]; got.Min != search || got.Max != search {
		t.Errorf("serp-track costs %d-%d, search costs %d", got.Min, got.Max, search)
	}
}

func TestRedactionHelpers(t *testing.T) {
	if got := redactURLSecrets("http://u:p@proxy.example:8080"); strings.Contains(got, "u:p") {
		t.Errorf("userinfo kept: %s", got)
	}
	if got := redactURLSecrets("https://b.s3.amazonaws.com/k?X-Amz-Signature=abc&x=1"); strings.Contains(got, "abc") {
		t.Errorf("signature kept: %s", got)
	}
	for _, in := range []string{" https://bob:PW1@ex.com", "//carol:PW2@ex.com", "https://ex.com/?access_token=PW3", "https://ex.com/?X-Goog-Signature=PW4"} {
		if got := redactURLSecrets(in); strings.Contains(got, "PW") {
			t.Errorf("redactURLSecrets(%q) = %q", in, got)
		}
	}
	if got := redactURLSecrets("https://example.com/page?q=1"); got != "https://example.com/page?q=1" {
		t.Errorf("plain URL changed: %s", got)
	}
	if got := redactErrorURLs(`Get "http://h/v2/x?api_key=K&q=1": dial tcp`); strings.Contains(got, "api_key=K") {
		t.Errorf("error URL query kept: %s", got)
	}
	args := redactArgs(map[string]any{"s3_secret_key": "S", "url": "https://a.example"})
	if args["s3_secret_key"] != "REDACTED" || args["url"] != "https://a.example" {
		t.Errorf("redactArgs: %v", args)
	}
}

func TestAmazonMarketplace(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.amazon.fr/dp/B09DFCB66S":        "fr",
		"https://amazon.co.uk/gp/product/B09DFCB66S": "co.uk",
		"B09DFCB66S":                          "",
		"https://notamazon.com/dp/B09DFCB66S": "",
	} {
		if got := amazonMarketplace(in); got != want {
			t.Errorf("amazonMarketplace(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDiffPriceIgnoresOffersWhenOneSideHasNone(t *testing.T) {
	price := 20.0
	offers := int64(7)
	low := 18.5
	prev := priceSnapshot{Price: &price, Offers: &offers, LowestOffer: &low}
	cur := priceSnapshot{Price: &price}
	if ch := diffPrice(prev, cur); len(ch) != 0 {
		t.Errorf("expected no change, got %v", ch)
	}
}

func TestAPIBodyErrorOnlyText(t *testing.T) {
	for body, want := range map[string]string{
		`{"error":false,"x":1}`:     "",
		`{"error":0}`:               "",
		`{"error":"  no credits "}`: "no credits",
		`[1,2]`:                     "",
	} {
		if got := apiBodyError([]byte(body)); got != want {
			t.Errorf("apiBodyError(%s) = %q, want %q", body, got, want)
		}
	}
}

func TestBatchCapCountsStoredAnswersAsFree(t *testing.T) {
	m, _ := setupMock(t, func(r *http.Request) (int, string) {
		return 200, `{"organic_results":[]}`
	})
	_, _ = runPiloterr(t, "google", "search", "--query", "c", "--json")
	out, err := runPiloterr(t, "batch", "google search", "a", "b", "c", "--max-credits", "200", "--concurrency", "3", "--json", "--reuse", "24h")
	if err != nil {
		t.Fatalf("batch: %v\n%s", err, out)
	}
	if strings.Contains(out, "max-credits reached") {
		t.Fatalf("an input was skipped although the cap allowed it:\n%s", out)
	}
	if m.count("/v2/google/search?c") != 1 {
		t.Errorf("stored answer for c was not reused")
	}
}

func TestHistoryErrorsIncludeSoftFails(t *testing.T) {
	setupMock(t, func(r *http.Request) (int, string) { return 200, `{"error":"no answer"}` })
	_, _ = runPiloterr(t, "batch", "google search", "x", "--json")
	out, err := runPiloterr(t, "history", "--errors", "--json")
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if !strings.Contains(out, "no answer") {
		t.Fatalf("soft-fail missing from history --errors:\n%s", out)
	}
}

func TestSecretCallErrorsWithheld(t *testing.T) {
	setupMock(t, func(r *http.Request) (int, string) {
		return 400, `{"error":"Invalid parameters: ` + r.URL.RawQuery + `"}`
	})
	out, _ := runPiloterr(t, "request", "/v2/website/crawler", "--param", "query=https://example.com",
		"--param", "token=tok+en/SECRET=", "--json")
	for _, r := range storedRows(t) {
		if strings.Contains(r.errText, "SECRET") || strings.Contains(r.errText, "SECRET%3D") {
			t.Fatalf("secret echoed into the stored error: %s", r.errText)
		}
	}
	if strings.Contains(out, "SECRET") {
		t.Fatalf("secret echoed to the user:\n%s", out)
	}
}

func TestEnrichTechnologyReadsObjectsAndAsksSimpleMode(t *testing.T) {
	simple := 0
	setupMock(t, func(r *http.Request) (int, string) {
		if r.URL.Query().Get("mode") == "simple" {
			simple++
		}
		if r.URL.Query().Get("mode") != "simple" {
			return 200, `{"cms":"Webflow","technologies":[{"name":"Webflow","confidence":100},{"name":"HubSpot"}]}`
		}
		return 200, `{"cms":"Webflow","technologies":["Webflow","HubSpot"]}`
	})
	out, err := runPiloterr(t, "enrich", "example.com", "--sources", "technology", "--json")
	if err != nil {
		t.Fatalf("enrich: %v\n%s", err, out)
	}
	if !strings.Contains(out, "HubSpot") {
		t.Fatalf("technologies missing from the profile:\n%s", out)
	}
	if simple != 1 {
		t.Errorf("technology call did not ask for mode=simple")
	}
	if got := stringList([]any{map[string]any{"name": "Nginx"}, "Go", map[string]any{"version": "1"}}); strings.Join(got, ",") != "Nginx,Go" {
		t.Errorf("stringList = %v", got)
	}
}

func TestNoCacheSkipsStoredAnswers(t *testing.T) {
	m, _ := setupMock(t, func(r *http.Request) (int, string) {
		return 200, `{"organic_results":[]}`
	})
	_, _ = runPiloterr(t, "request", "/v2/google/search", "--param", "query=n", "--json")
	if _, err := runPiloterr(t, "request", "/v2/google/search", "--param", "query=n", "--reuse", "24h", "--json"); err != nil {
		t.Fatal(err)
	}
	if got := m.count("/v2/google/search?n"); got != 1 {
		t.Fatalf("--reuse should answer from the store, got %d calls", got)
	}
	if _, err := runPiloterr(t, "request", "/v2/google/search", "--param", "query=n", "--reuse", "24h", "--no-cache", "--json"); err != nil {
		t.Fatal(err)
	}
	if _, err := runPiloterr(t, "batch", "google search", "n", "--reuse", "24h", "--no-cache", "--json"); err != nil {
		t.Fatal(err)
	}
	if got := m.count("/v2/google/search?n"); got != 3 {
		t.Fatalf("--no-cache must call the API every time, got %d calls", got)
	}
}

func TestPriceTrackDataSourcePerMode(t *testing.T) {
	setupMock(t, func(r *http.Request) (int, string) { return 200, `{"price":10}` })
	out, err := runPiloterr(t, "price", "track", "B09DFCB66S", "--history", "--data-source", "local", "--json")
	if err != nil && strings.Contains(err.Error()+out, "data-source") {
		t.Fatalf("--history --data-source local rejected: %v\n%s", err, out)
	}
	if _, err := runPiloterr(t, "price", "track", "B09DFCB66S", "--history", "--data-source", "live", "--json"); err == nil {
		t.Errorf("--history --data-source live should fail")
	}
	if _, err := runPiloterr(t, "price", "track", "B09DFCB66S", "--data-source", "local", "--json"); err == nil {
		t.Errorf("a live snapshot with --data-source local should fail")
	}
}
