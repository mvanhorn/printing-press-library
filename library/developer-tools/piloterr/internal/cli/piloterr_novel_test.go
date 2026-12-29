// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/store"
)

func TestNormEndpointNameAndFind(t *testing.T) {
	cases := map[string]string{
		"google search":                           "/v2/google/search",
		"/v2/google/search":                       "/v2/google/search",
		"get-google-search":                       "/v2/google/search",
		"linkedin company-info":                   "/v2/linkedin/company/info",
		"website email_phone_extractor":           "/v2/website/email_phone_extractor",
		"https://api.piloterr.com/v2/fnac/search": "/v2/fnac/search",
		"jobs":             "/v1/jobs/{id}",
		"/v1/jobs/abc-123": "/v1/jobs/{id}",
	}
	for in, want := range cases {
		ep, ok := findEndpoint(nil, in)
		if !ok || ep.Path != want {
			t.Errorf("findEndpoint(%q) = %q, %v; want %q", in, ep.Path, ok, want)
		}
	}
	if _, ok := findEndpoint(nil, "google"); ok {
		t.Errorf("findEndpoint(google) matched; a bare brand must not pick an endpoint")
	}
	if _, ok := findEndpoint(nil, "definitely not an endpoint"); ok {
		t.Errorf("nonsense input matched an endpoint")
	}
	s := suggestEndpoints("google", 50)
	if len(s) == 0 {
		t.Fatalf("no suggestions for google")
	}
	for _, p := range s {
		if !strings.Contains(p, "google") {
			t.Errorf("suggestion %q does not contain google", p)
		}
	}
}

func TestFindEndpointThroughTypedCommands(t *testing.T) {
	root := RootCmd()
	for in, want := range map[string]string{
		"trustpilot":    "/v2/trustpilot/company/info",
		"piloterr-jobs": "/v1/jobs/{id}",
		"domain":        "/v2/domain/whois",
	} {
		ep, ok := findEndpoint(root, in)
		if !ok || ep.Path != want {
			t.Errorf("findEndpoint(root, %q) = %q, %v; want %q", in, ep.Path, ok, want)
		}
	}
}

func TestCreditsForPath(t *testing.T) {
	for p, want := range map[string]int{
		"/v2/google/search":       100,
		"/v2/website/rendering":   200,
		"/v2/website/webunlocker": 300,
		"/v2/google/maps":         300,
		"/v2/usage":               0,
		"/v1/jobs/xyz":            0,
		"/v2/not/in/catalog":      0,
	} {
		if got := creditsForPath(p); got != want {
			t.Errorf("creditsForPath(%s) = %d, want %d", p, got, want)
		}
	}
	priced := 0
	for _, e := range piloterrCatalog {
		if e.Credits > 0 {
			priced++
		}
	}
	if len(piloterrCatalog) < 380 || priced < 370 {
		t.Errorf("catalog has %d entries, %d priced; expected the full API", len(piloterrCatalog), priced)
	}
}

func TestRequestKeyIsOrderIndependentAndSkipsEmpty(t *testing.T) {
	a := requestKey("/v2/google/search", map[string]string{"query": "a b", "gl": "us", "hl": ""})
	b := requestKey("/v2/google/search", map[string]string{"gl": "us", "query": "a b"})
	if a != b {
		t.Fatalf("keys differ: %q vs %q", a, b)
	}
	if a != "/v2/google/search?gl=us&query=a+b" {
		t.Fatalf("unexpected key %q", a)
	}
	if requestKey("/v2/usage", nil) != "/v2/usage" {
		t.Fatalf("empty params should give the bare path")
	}
}

func TestParamsJSONDropsSecrets(t *testing.T) {
	got := paramsJSON(map[string]string{"query": "x", "api_key": "secret", "s3_secret_key": "s", "empty": ""})
	if strings.Contains(got, "secret") || strings.Contains(got, "empty") || !strings.Contains(got, `"query":"x"`) {
		t.Fatalf("paramsJSON = %s", got)
	}
}

func TestAssessHTML(t *testing.T) {
	long := "<html><head><title>Example</title></head><body><p>" + strings.Repeat("Real article text. ", 60) + "</p></body></html>"
	cases := []struct {
		name, html, want string
	}{
		{"ok", long, "ok"},
		{"empty", "   ", "empty"},
		{"too short", "<html><body><p>Hello there, a short but real page.</p></body></html>", "too-short"},
		{"cloudflare", `<html><head><title>Just a moment...</title></head><body><div id="cf-browser-verification"></div>` + strings.Repeat(" ", 600) + `</body></html>`, "challenge"},
		{"weak captcha on tiny page", `<html><body><h1>Are you a robot?</h1><p>Please complete the captcha.</p>` + strings.Repeat("<!-- -->", 100) + `</body></html>`, "challenge"},
		{"small static page", `<!doctype html><html><head><title>Example</title><script>window.x=1</script><meta name="viewport" content="width=device-width, initial-scale=1"><style>body{background:#eee;width:60vw;margin:15vh auto;font-family:system-ui,sans-serif}h1{font-size:1.5em}div{opacity:0.8}a:link,a:visited{color:#348}</style></head><body><div><h1>Example Domain</h1><p>This domain is for use in documentation examples without needing permission. Avoid use in operations.</p><p><a href="https://example.org/">Learn more</a></p></div></body></html>`, "ok"},
		{"js shell", `<html><head><script src="/app.js"></script></head><body><div id="root"></div>` + strings.Repeat("<script>var x=1;</script>", 40) + `</body></html>`, "js-shell"},
		{"captcha word on a long real page is fine", strings.Replace(long, "Real article", "We use reCAPTCHA on forms. Real article", 1), "ok"},
	}
	for _, c := range cases {
		if got := assessHTML(c.html, 512); got != c.want {
			t.Errorf("%s: assessHTML = %s, want %s", c.name, got, c.want)
		}
	}
	if htmlTitle(long) != "Example" {
		t.Errorf("htmlTitle = %q", htmlTitle(long))
	}
}

func TestDecodeHTMLBody(t *testing.T) {
	if got := decodeHTMLBody(json.RawMessage(`"<html>hi</html>"`)); got != "<html>hi</html>" {
		t.Errorf("string body: %q", got)
	}
	if got := decodeHTMLBody(json.RawMessage(`{"html":"<p>x</p>"}`)); got != "<p>x</p>" {
		t.Errorf("object body: %q", got)
	}
}

func TestNormalizeFetchURL(t *testing.T) {
	if u, err := normalizeFetchURL("example.com/a"); err != nil || u != "https://example.com/a" {
		t.Errorf("bare host: %q %v", u, err)
	}
	for _, bad := range []string{"", "ftp://example.com", "notaurl"} {
		if _, err := normalizeFetchURL(bad); err == nil {
			t.Errorf("normalizeFetchURL(%q) accepted", bad)
		}
	}
}

func TestValidateFetchFlags(t *testing.T) {
	if err := validateFetchFlags("auto", "webunlocker", 512); err != nil {
		t.Errorf("valid flags rejected: %v", err)
	}
	if validateFetchFlags("browser", "", 0) == nil || validateFetchFlags("", "turbo", 0) == nil ||
		validateFetchFlags("webunlocker", "crawler", 0) == nil || validateFetchFlags("", "", -1) == nil {
		t.Errorf("invalid ladder flags accepted")
	}
}

func TestParsePrice(t *testing.T) {
	for in, want := range map[string]float64{"$19.99": 19.99, "1,299.00": 1299, "19,99 €": 19.99, "1.299,50 €": 1299.5, "EUR 12": 12} {
		got, ok := parsePrice(in)
		if !ok || got != want {
			t.Errorf("parsePrice(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	if _, ok := parsePrice("Currently unavailable"); ok {
		t.Errorf("parsePrice accepted text without digits")
	}
}

func TestParseOrganic(t *testing.T) {
	data := json.RawMessage(`{"organic_results":[
		{"position":1,"title":"A","link":"https://www.a.com/x","domain":"a.com"},
		{"title":"B","link":"https://b.io/"},
		{"title":"no link"}]}`)
	got, err := parseOrganic(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Position != 1 || got[1].Position != 2 || got[1].Domain != "b.io" {
		t.Fatalf("parseOrganic = %+v", got)
	}
	empty, err := parseOrganic(json.RawMessage(`{"organic_results":[]}`))
	if err != nil || len(empty) != 0 || empty == nil {
		t.Fatalf("empty answer should give an empty, non-nil slice: %v %v", empty, err)
	}
}

func TestDiffSerp(t *testing.T) {
	prev := []serpResult{
		{Position: 1, URL: "https://a.com/", Domain: "a.com"},
		{Position: 2, URL: "https://www.piloterr.com/", Domain: "piloterr.com"},
		{Position: 3, URL: "https://gone.com", Domain: "gone.com"},
	}
	cur := []serpResult{
		{Position: 1, URL: "https://piloterr.com", Domain: "piloterr.com"},
		{Position: 2, URL: "http://a.com", Domain: "a.com"},
		{Position: 3, URL: "https://new.com", Domain: "new.com"},
	}
	res, dropped := diffSerp(cur, prev, "piloterr.com")
	want := []string{"up", "down", "new"}
	for i, w := range want {
		if res[i].Status != w {
			t.Errorf("result %d status = %s, want %s", i, res[i].Status, w)
		}
	}
	if res[0].Change != 1 || !res[0].Match || res[1].Match {
		t.Errorf("change/match wrong: %+v", res[:2])
	}
	if len(dropped) != 1 || dropped[0].URL != "https://gone.com" {
		t.Errorf("dropped = %+v", dropped)
	}
	// Same ranking twice: nothing moves, nothing dropped.
	same, none := diffSerp(prev, prev, "")
	for _, r := range same {
		if r.Status != "same" {
			t.Errorf("unchanged ranking reported %s", r.Status)
		}
	}
	if len(none) != 0 {
		t.Errorf("unchanged ranking dropped %d", len(none))
	}
	// First snapshot: everything new, nothing dropped.
	first, d0 := diffSerp(cur, nil, "")
	if first[0].Status != "new" || len(d0) != 0 {
		t.Errorf("first snapshot diff wrong")
	}
	if bestRank(cur, "piloterr.com") != 1 || bestRank(cur, "nothere.com") != 0 {
		t.Errorf("bestRank wrong")
	}
	if !domainMatches("blog.piloterr.com", "piloterr.com") || domainMatches("notpiloterr.com", "piloterr.com") {
		t.Errorf("domainMatches wrong")
	}
}

func TestDetectRetailerAndProductID(t *testing.T) {
	cases := []struct{ in, retailer, id string }{
		{"B09DFCB66S", "amazon", "B09DFCB66S"},
		{"https://www.amazon.fr/dp/B09DFCB66S?ref=x", "amazon", "B09DFCB66S"},
		{"https://www.walmart.com/ip/5113183757", "walmart", "www.walmart.com/ip/5113183757"},
		{"https://www.ebay.com/itm/266000000000", "ebay", "www.ebay.com/itm/266000000000"},
	}
	for _, c := range cases {
		r, err := detectRetailer(c.in)
		if err != nil || r != c.retailer {
			t.Errorf("detectRetailer(%q) = %q, %v", c.in, r, err)
			continue
		}
		if id := productID(r, c.in); id != c.id {
			t.Errorf("productID(%q) = %q, want %q", c.in, id, c.id)
		}
	}
	for _, amb := range []string{"5113183757", "https://shop.example.com/p/1"} {
		if _, err := detectRetailer(amb); err == nil {
			t.Errorf("detectRetailer(%q) should ask for --retailer", amb)
		}
	}
}

func TestSnapshotAndDiffPrice(t *testing.T) {
	var walmart map[string]any
	_ = json.Unmarshal([]byte(`{"name":"TV","price_info":{"current_price":{"price":199.0,"currency_unit":"USD"}},
		"seller_display_name":"Walmart.com","availability_status":"IN_STOCK","average_rating":4.5,"number_of_reviews":120}`), &walmart)
	s := snapshotFromProduct("walmart", walmart)
	if s.Price == nil || *s.Price != 199 || s.Currency != "USD" || s.Seller != "Walmart.com" || s.Reviews == nil || *s.Reviews != 120 {
		t.Fatalf("walmart snapshot = %+v", s)
	}
	var amazon map[string]any
	_ = json.Unmarshal([]byte(`{"title":"Echo","price":"$49.99","currency":"USD","stock":"In Stock"}`), &amazon)
	a := snapshotFromProduct("amazon", amazon)
	if a.Price == nil || *a.Price != 49.99 || a.Availability != "In Stock" {
		t.Fatalf("amazon snapshot = %+v", a)
	}
	var offers map[string]any
	_ = json.Unmarshal([]byte(`{"results":[{"price":51.0,"seller_name":"X"},{"price":47.5,"seller_name":"Y"}]}`), &offers)
	applyOffers(&a, offers)
	if a.Offers == nil || *a.Offers != 2 || a.LowestOffer == nil || *a.LowestOffer != 47.5 {
		t.Fatalf("offers = %+v", a)
	}
	if len(diffPrice(s, s)) != 0 {
		t.Errorf("identical snapshots must not report changes")
	}
	cheaper := s
	p := 179.0
	cheaper.Price = &p
	cheaper.Availability = "OUT_OF_STOCK"
	ch := diffPrice(s, cheaper)
	if len(ch) != 2 || ch[0].Field != "price" || ch[1].Field != "availability" {
		t.Errorf("diffPrice = %+v", ch)
	}
}

func TestNormalizeDomainAndSources(t *testing.T) {
	for in, want := range map[string]string{"guideflow.com": "guideflow.com", "https://www.Guideflow.com/pricing": "guideflow.com"} {
		if got, err := normalizeDomain(in); err != nil || got != want {
			t.Errorf("normalizeDomain(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := normalizeDomain("localhost"); err == nil {
		t.Errorf("normalizeDomain accepted a host without a dot")
	}
	got, err := parseEnrichSources("company, linkedin,company")
	if err != nil || len(got) != 2 {
		t.Errorf("parseEnrichSources dedupe: %v %v", got, err)
	}
	if _, err := parseEnrichSources("company,facebook"); err == nil {
		t.Errorf("unknown source accepted")
	}
}

func TestMergeProfilePriorityAndPartial(t *testing.T) {
	p := enrichProfile{Domain: "guideflow.com", Sources: map[string]enrichSourceResult{
		"company":    {OK: true, Data: map[string]any{"name": "Guideflow", "staff_range": "11-50", "technologies": []any{"HubSpot", "React"}}},
		"linkedin":   {OK: true, Data: map[string]any{"company_name": "Guideflow Inc", "industry": "Software", "follower_count": 5000.0}},
		"trustpilot": {OK: false, Error: "HTTP 404"},
		"technology": {OK: true, Data: map[string]any{"cms": "Webflow", "technologies": []any{"react", "Webflow"}}},
	}}
	mergeProfile(&p, []string{"company", "linkedin", "trustpilot", "technology"})
	if p.Name != "Guideflow" {
		t.Errorf("company source should win the name, got %q", p.Name)
	}
	if p.Industry != "Software" || p.LinkedInFollowers != 5000 || p.CMS != "Webflow" {
		t.Errorf("merge missed fields: %+v", p)
	}
	if len(p.Technologies) != 3 {
		t.Errorf("technologies should be deduped case-insensitively: %v", p.Technologies)
	}
	if p.TrustScore != 0 {
		t.Errorf("a failed source must not add values")
	}
}

func TestParamFlagsAndEndpointParams(t *testing.T) {
	params, err := parseParamFlags([]string{"query=a=b", "page=2"})
	if err != nil || params["query"] != "a=b" || params["page"] != "2" {
		t.Fatalf("parseParamFlags = %v %v", params, err)
	}
	if _, err := parseParamFlags([]string{"novalue"}); err == nil {
		t.Errorf("param without = accepted")
	}
	ep, _ := findEndpoint(nil, "google search")
	missing, unknown := checkEndpointParams(ep, map[string]string{"gl": "us", "bogus": "1", "fields": "x"})
	if len(missing) != 1 || missing[0] != "query" || len(unknown) != 1 || unknown[0] != "bogus" {
		t.Errorf("checkEndpointParams = %v %v", missing, unknown)
	}
	if p, err := batchInputParam(ep, ""); err != nil || p != "query" {
		t.Errorf("batchInputParam = %q %v", p, err)
	}
	jobs, _ := findEndpoint(nil, "linkedin job-search")
	if _, err := batchInputParam(jobs, ""); err == nil {
		t.Errorf("endpoint without query and several optional params should need --input-param")
	}
}

func TestParseSinceAndReuse(t *testing.T) {
	if s, err := parseSinceFlag(""); err != nil || s != "" {
		t.Errorf("empty since: %q %v", s, err)
	}
	s, err := parseSinceFlag("7d")
	if err != nil || s >= nowTS() {
		t.Errorf("7d since = %q %v", s, err)
	}
	if _, err := parseSinceFlag("lastweek"); err == nil {
		t.Errorf("bad since accepted")
	}
	if d, err := parseMaxAge("0"); err != nil || d != 0 {
		t.Errorf("reuse 0: %v %v", d, err)
	}
	if d, err := parseMaxAge("7d"); err != nil || d != 7*24*time.Hour {
		t.Errorf("reuse 7d: %v %v", d, err)
	}
}

func TestRequestLogCacheAndSpend(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, filepath.Join(t.TempDir(), "piloterr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	params := map[string]string{"query": "https://example.com"}
	key := requestKey("/v2/website/crawler", params)
	if _, _, hit := cachedBody(ctx, db, key, time.Hour); hit {
		t.Fatalf("empty store reported a cache hit")
	}
	old := requestRow{At: time.Now().Add(-48 * time.Hour).UTC().Format(tsLayout), Path: "/v2/website/crawler", Params: params, Status: 200, Credits: 100}
	if err := insertRequest(ctx, db, old, key, `"<html>old</html>"`); err != nil {
		t.Fatal(err)
	}
	if _, _, hit := cachedBody(ctx, db, key, 24*time.Hour); hit {
		t.Fatalf("a 48h-old answer must not be reused inside a 24h window")
	}
	fresh := requestRow{Path: "/v2/website/crawler", Params: params, Status: 200, Credits: 100, Command: "fetch"}
	if err := insertRequest(ctx, db, fresh, key, `"<html>new</html>"`); err != nil {
		t.Fatal(err)
	}
	failed := requestRow{Path: "/v2/website/crawler", Params: params, Status: 500, Error: "boom"}
	if err := insertRequest(ctx, db, failed, key, ""); err != nil {
		t.Fatal(err)
	}
	body, _, hit := cachedBody(ctx, db, key, 24*time.Hour)
	if !hit || body != `"<html>new</html>"` {
		t.Fatalf("cachedBody = %q %v", body, hit)
	}
	if err := insertRequest(ctx, db, requestRow{Path: "/v2/google/search", Status: 200, CacheHit: true}, "k2", ""); err != nil {
		t.Fatal(err)
	}
	spend, err := spendByPath(ctx, db, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(spend) != 2 || spend[0].Path != "/v2/website/crawler" || spend[0].Credits != 200 || spend[0].Errors != 1 || spend[1].CacheHits != 1 || spend[1].Credits != 0 {
		t.Fatalf("spendByPath = %+v", spend)
	}
	recent, err := spendByPath(ctx, db, tsBefore(time.Hour), "/v2/website/crawler")
	if err != nil || len(recent) != 1 || recent[0].Calls != 2 || recent[0].Credits != 100 {
		t.Fatalf("windowed spend = %+v %v", recent, err)
	}
	list, err := listRequests(ctx, db, historyFilter{Since: "", Limit: 10, Errors: true})
	if err != nil || len(list) != 1 || list[0].Status != 500 {
		t.Fatalf("error filter = %+v %v", list, err)
	}
}

func TestSerpAndPriceSnapshotsRoundTrip(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, filepath.Join(t.TempDir(), "piloterr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key := serpSnapshotKey(" Web  Scraping API ", "US", "en", "", 0)
	if key != serpSnapshotKey("web scraping api", "us", "EN", "", 0) {
		t.Fatalf("snapshot key should fold case and spaces")
	}
	if _, _, found, err := latestSerpSnapshot(ctx, db, key); err != nil || found {
		t.Fatalf("empty store: found=%v err=%v", found, err)
	}
	res := []serpResult{{Position: 1, URL: "https://a.com", Domain: "a.com"}}
	if err := insertSerpSnapshot(ctx, db, key, "web scraping api", "us", "en", "", nowTS(), res); err != nil {
		t.Fatal(err)
	}
	got, _, found, err := latestSerpSnapshot(ctx, db, key)
	if err != nil || !found || len(got) != 1 || got[0].URL != "https://a.com" {
		t.Fatalf("latestSerpSnapshot = %+v %v %v", got, found, err)
	}
	p := 10.5
	if err := insertPriceSnapshot(ctx, db, "amazon|com|B0", "amazon", "B0", priceSnapshot{TakenAt: nowTS(), Price: &p}); err != nil {
		t.Fatal(err)
	}
	snaps, err := priceSnapshots(ctx, db, "amazon|com|B0", 5)
	if err != nil || len(snaps) != 1 || snaps[0].Price == nil || *snaps[0].Price != 10.5 || snaps[0].Rating != nil {
		t.Fatalf("priceSnapshots = %+v %v", snaps, err)
	}
	none, err := priceSnapshots(ctx, db, "nothing", 5)
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("missing product should give an empty slice")
	}
}

func TestJobFromAPI(t *testing.T) {
	j, err := jobFromAPI(json.RawMessage(`{"id":"j1","status":"CompletedJob","success":true,"progress":100,"result":{"a":1}}`))
	if err != nil || j.Status != "CompletedJob" || j.Progress != 100 || string(j.Result) != `{"a":1}` || jobOutcomeErr(j) != nil {
		t.Fatalf("completed job = %+v %v", j, err)
	}
	bad, _ := jobFromAPI(json.RawMessage(`{"id":"j2","status":"NotFound","result":"page missing"}`))
	if bad.Error != "page missing" || ExitCode(jobOutcomeErr(bad)) != 3 {
		t.Fatalf("not found job = %+v", bad)
	}
	if _, err := jobFromAPI(json.RawMessage(`{"status":"Queued"}`)); err == nil {
		t.Fatalf("job without id accepted")
	}
}
