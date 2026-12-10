// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/commerce/asin/internal/cliutil/testenv"
)

func TestParseProductRef(t *testing.T) {
	cases := []struct {
		in, market, asin, wantMarket string
		short, bad                   bool
	}{
		{in: "b09dfcb66s", market: "com", asin: "B09DFCB66S", wantMarket: "com"},
		{in: "https://www.amazon.de/dp/B08N5WRWNW?th=1", market: "com", asin: "B08N5WRWNW", wantMarket: "de"},
		{in: "amazon.co.uk/Some-Title/dp/B09DFCB66S/ref=sr_1_1", market: "com", asin: "B09DFCB66S", wantMarket: "co.uk"},
		{in: "https://www.amazon.com/gp/product/B09DFCB66S", market: "com", asin: "B09DFCB66S", wantMarket: "com"},
		{in: "https://amzn.to/3xyzAbc", market: "fr", short: true, wantMarket: "fr"},
		{in: "https://www.amazon.nl/dp/B09DFCB66S", market: "com", bad: true},
		{in: "https://example.com/dp/B09DFCB66S", market: "com", bad: true},
		{in: "", market: "com", bad: true},
	}
	for _, c := range cases {
		ref, err := parseProductRef(c.in, c.market)
		if c.bad {
			if err == nil {
				t.Errorf("parseProductRef(%q) = %+v, want an error", c.in, ref)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseProductRef(%q) error %v", c.in, err)
			continue
		}
		if ref.ASIN != c.asin || ref.Marketplace != c.wantMarket || ref.ShortLink != c.short {
			t.Errorf("parseProductRef(%q) = %+v, want asin %q market %q short %v", c.in, ref, c.asin, c.wantMarket, c.short)
		}
	}
}

func pts(prices ...float64) []pricePoint {
	now := time.Now().UTC()
	out := make([]pricePoint, len(prices))
	for i, p := range prices {
		p := p
		out[i] = pricePoint{Price: &p, CheckedAt: now.Add(time.Duration(i-len(prices)) * 24 * time.Hour).Format(time.RFC3339)}
	}
	return out
}

func TestQuantileAndPercentile(t *testing.T) {
	prices := []float64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
	if got := quantile(prices, 0.1); got != 10 {
		t.Errorf("p10 = %v, want 10", got)
	}
	if got := quantile(prices, 0.5); got != 50 {
		t.Errorf("p50 = %v, want 50", got)
	}
	if got := percentileOf(prices, 35); got != 30 {
		t.Errorf("percentileOf(35) = %v, want 30", got)
	}
	if got := quantile(nil, 0.5); got != 0 {
		t.Errorf("empty quantile = %v", got)
	}
}

func TestDecideVerdict(t *testing.T) {
	hist := []float64{100, 100, 100, 100, 100, 80, 100, 100}
	cases := []struct {
		current float64
		want    string
	}{{80, "buy"}, {120, "wait"}, {100, "fair"}}
	for _, c := range cases {
		cur := c.current
		w := statsFor(90, hist, &cur)
		got, why := decideVerdict([]windowStats{w}, &cur)
		if got != c.want {
			t.Errorf("verdict at %v = %s (%s), want %s", c.current, got, why, c.want)
		}
	}
	cur := 50.0
	if got, _ := decideVerdict([]windowStats{statsFor(30, []float64{1, 2}, &cur)}, &cur); got != "unknown" {
		t.Errorf("thin history verdict = %s, want unknown", got)
	}
	if got, _ := decideVerdict(nil, nil); got != "unknown" {
		t.Errorf("no price verdict = %s, want unknown", got)
	}
}

func TestParseDaysList(t *testing.T) {
	got, err := parseDaysList("90, 30d,90,365")
	if err != nil || fmt.Sprint(got) != "[30 90 365]" {
		t.Fatalf("parseDaysList = %v, %v", got, err)
	}
	for _, bad := range []string{"", "0", "abc", "1000"} {
		if _, err := parseDaysList(bad); err == nil {
			t.Errorf("parseDaysList(%q) accepted", bad)
		}
	}
}

func TestTargetRule(t *testing.T) {
	r, err := parseTargetRule("p10:90d")
	if err != nil || r.Percentile != 10 || r.Days != 90 {
		t.Fatalf("parseTargetRule p10:90d = %+v, %v", r, err)
	}
	h := historyDoc{History: pts(10, 20, 30, 40, 50, 60, 70, 80, 90, 100)}
	if got := r.apply(h); got == nil || *got != 10 {
		t.Errorf("p10 target = %v, want 10", got)
	}
	d, err := parseTargetRule("-10%")
	if err != nil || d.DiscountPc != 10 {
		t.Fatalf("parseTargetRule -10%% = %+v, %v", d, err)
	}
	if got := d.apply(h); got == nil || *got != 90 {
		t.Errorf("-10%% target = %v, want 90", got)
	}
	for _, bad := range []string{"p0", "p100", "x10", "-0%", "-150%", "p10:0d"} {
		if _, err := parseTargetRule(bad); err == nil {
			t.Errorf("parseTargetRule(%q) accepted", bad)
		}
	}
	if r, err := parseTargetRule(""); r != nil || err != nil {
		t.Errorf("empty rule = %v, %v", r, err)
	}
}

func TestPlanWatchAdd(t *testing.T) {
	tracked := []productDoc{{ProductID: "p1", ASIN: "B09DFCB66S", Marketplace: "com"}}
	v := planWatchAdd([]string{"B09DFCB66S", "B08N5WRWNW", "b08n5wrwnw", "https://www.amazon.de/dp/B08N5WRWNW", "nope", "https://amzn.to/abc"}, "com", tracked, 1440)
	if v.AlreadyTracked != 1 || v.New != 3 || v.Duplicates != 1 || v.Invalid != 1 {
		t.Fatalf("plan = %+v", v)
	}
	if v.FirstCheckCredits != 3 || v.MonthlyCreditsAdded != round2(3*checksPerMonth(1440)) {
		t.Errorf("credits = %d / %v", v.FirstCheckCredits, v.MonthlyCreditsAdded)
	}
}

func TestPlanChange(t *testing.T) {
	target := 20.0
	p := productDoc{ProductID: "p1", IntervalMinutes: 1440, Status: "active", TargetPrice: &target}
	yes := true
	body, delta := planChange(p, watchSetChange{Pause: &yes})
	if body["paused"] != true || delta != -round2(checksPerMonth(1440)) {
		t.Errorf("pause = %v, %v", body, delta)
	}
	iv := 720
	body, delta = planChange(p, watchSetChange{Interval: &iv})
	if body["interval_minutes"] != 720 || delta != round2(checksPerMonth(720)-checksPerMonth(1440)) {
		t.Errorf("interval = %v, %v", body, delta)
	}
	body, _ = planChange(p, watchSetChange{Target: &target})
	if len(body) != 0 {
		t.Errorf("same target should not be sent: %v", body)
	}
	body, _ = planChange(p, watchSetChange{ClearTarget: true})
	if v, ok := body["target_price"]; !ok || v != nil {
		t.Errorf("clear target = %v", body)
	}
	paused := productDoc{ProductID: "p2", IntervalMinutes: 60, Status: "paused"}
	no := false
	_, delta = planChange(paused, watchSetChange{Pause: &no})
	if delta != round2(checksPerMonth(60)) {
		t.Errorf("resume delta = %v", delta)
	}
}

func TestMatchesWhere(t *testing.T) {
	price, first, target := 8.0, 10.0, 9.0
	out, errStr := false, "blocked"
	p := productDoc{Price: &price, FirstPrice: &first, TargetPrice: &target, InStock: &out, LastError: &errStr, Status: "paused"}
	for _, w := range watchWhereValues {
		if !matchesWhere(p, w) {
			t.Errorf("matchesWhere(%s) = false", w)
		}
	}
	if matchesWhere(productDoc{Status: "active"}, "paused") {
		t.Error("active product matched paused")
	}
}

func TestDiffOffers(t *testing.T) {
	sid := "S1"
	prev := offersDoc{ASIN: "B09DFCB66S", Offers: []offerRecord{
		{Seller: "Amazon.com", Amazon: true, Price: 30},
		{Seller: "Shop A", SellerID: &sid, Price: 25},
		{Seller: "Shop Gone", Price: 26},
	}}
	cur := offersDoc{ASIN: "B09DFCB66S", Offers: []offerRecord{
		{Seller: "Shop A", SellerID: &sid, Price: 22, FulfilledByAmazon: true},
		{Seller: "Shop New", Price: 24},
	}}
	v := diffOffers(cur, &prev)
	kinds := map[string]int{}
	for _, c := range v.Changes {
		kinds[c.Change]++
	}
	if kinds["new seller"] != 1 || kinds["seller gone"] != 2 || kinds["price down"] != 1 {
		t.Errorf("changes = %+v", v.Changes)
	}
	if v.AmazonSellsNow || v.AmazonSoldBefore == nil || !*v.AmazonSoldBefore {
		t.Errorf("amazon flags now=%v before=%v", v.AmazonSellsNow, v.AmazonSoldBefore)
	}
	first := diffOffers(cur, nil)
	if len(first.Changes) != 0 || !strings.Contains(first.Summary, "no earlier snapshot") {
		t.Errorf("first diff = %+v", first)
	}
}

func TestBuildBudget(t *testing.T) {
	a := accountDoc{Credits: 300, MonthlyCredits: 200, Products: 2}
	products := []productDoc{
		{ProductID: "p1", ASIN: "B09DFCB66S", IntervalMinutes: 1440, Status: "active"},
		{ProductID: "p2", ASIN: "B08N5WRWNW", IntervalMinutes: 60, Status: "active"},
		{ProductID: "p3", ASIN: "B07XJ8C8F5", IntervalMinutes: 60, Status: "paused"},
	}
	v := buildBudget(a, products, 1440, []string{"B08N5WRWNW"})
	if v.ActiveProducts != 2 || v.PausedProducts != 1 {
		t.Fatalf("counts = %d active, %d paused", v.ActiveProducts, v.PausedProducts)
	}
	// monthly_credits is the account's own burn at the active intervals.
	if v.DailyBurn != round2(200.0/30) || v.RunwayDays == nil || *v.RunwayDays != 45 {
		t.Fatalf("burn %v runway %v", v.DailyBurn, v.RunwayDays)
	}
	if len(v.ByInterval) != 2 {
		t.Errorf("buckets = %+v", v.ByInterval)
	}
	if len(v.WhatIf) != 2 {
		t.Errorf("what-if = %+v", v.WhatIf)
	}
}

func TestBillablePath(t *testing.T) {
	if !billablePath("POST", "/products/abc/check") || !billablePath("POST", "/offers") || billablePath("GET", "/offers") || billablePath("PATCH", "/products/x") {
		t.Error("billablePath misclassifies")
	}
}

// fakeAsin serves the endpoints the workflow commands call.
type fakeAsin struct {
	mu      sync.Mutex
	posts   int
	patches []string
}

func (f *fakeAsin) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		now := time.Now().UTC()
		switch {
		case r.Method == "GET" && r.URL.Path == "/history":
			var hist []map[string]any
			for i, p := range []float64{40, 42, 45, 41, 39, 44, 43, 45, 38, 39} {
				hist = append(hist, map[string]any{"price": p, "in_stock": true, "checked_at": now.Add(time.Duration(i-10) * 24 * time.Hour).Format(time.RFC3339)})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"asin": r.URL.Query().Get("asin"), "marketplace": r.URL.Query().Get("marketplace"), "currency": "USD", "history_days": 90, "history": hist})
		case r.Method == "GET" && r.URL.Path == "/products":
			_ = json.NewEncoder(w).Encode(map[string]any{"products": []map[string]any{
				{"product_id": "p1", "asin": "B09DFCB66S", "marketplace": "com", "price": 38, "first_price": 45, "interval_minutes": 1440, "status": "active", "created_at": now.Format(time.RFC3339)},
			}})
		case r.Method == "POST" && r.URL.Path == "/products":
			f.posts++
			body, _ := io.ReadAll(r.Body)
			var in map[string]any
			_ = json.Unmarshal(body, &in)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"product_id": fmt.Sprintf("n%d", f.posts), "asin": in["product"], "marketplace": in["marketplace"], "interval_minutes": in["interval_minutes"], "target_price": in["target_price"], "status": "active", "created_at": now.Format(time.RFC3339)})
		case r.Method == "PATCH" && strings.HasPrefix(r.URL.Path, "/products/"):
			body, _ := io.ReadAll(r.Body)
			f.patches = append(f.patches, strings.TrimPrefix(r.URL.Path, "/products/")+" "+string(body))
			_ = json.NewEncoder(w).Encode(map[string]any{"product_id": strings.TrimPrefix(r.URL.Path, "/products/"), "asin": "B09DFCB66S", "marketplace": "com", "status": "paused", "created_at": now.Format(time.RFC3339)})
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"no route"}}`))
		}
	})
}

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	err := cmd.Execute()
	return out.String() + errb.String(), err
}

func TestWorkflowCommandsEndToEnd(t *testing.T) {
	testenv.Isolate(t)
	fake := &fakeAsin{}
	srv := httptest.NewServer(fake.handler(t))
	defer srv.Close()
	t.Setenv("ASIN_BASE_URL", srv.URL)
	t.Setenv("ASIN_API_KEY", "test-key")

	out, err := runCLI(t, "verdict", "B09DFCB66S", "--json", "--days", "30")
	if err != nil {
		t.Fatalf("verdict: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"verdict"`) || !strings.Contains(out, "buy") {
		t.Errorf("verdict output lacks a buy verdict:\n%s", out)
	}

	out, err = runCLI(t, "watch", "add", "B08N5WRWNW", "B07XJ8C8F5", "--json")
	if err != nil || fake.posts != 0 || !strings.Contains(out, `"applied": false`) {
		t.Fatalf("watch add preview: err=%v posts=%d\n%s", err, fake.posts, out)
	}
	out, err = runCLI(t, "watch", "add", "B08N5WRWNW", "B07XJ8C8F5", "--max-credits", "1", "--apply", "--json")
	if err == nil || fake.posts != 0 {
		t.Fatalf("watch add over --max-credits should refuse: err=%v posts=%d\n%s", err, fake.posts, out)
	}
	out, err = runCLI(t, "watch", "add", "B08N5WRWNW", "--target-rule", "p10:90d", "--apply", "--json")
	if err != nil || fake.posts != 1 || !strings.Contains(out, `"added": 1`) {
		t.Fatalf("watch add apply: err=%v posts=%d\n%s", err, fake.posts, out)
	}

	if out, err = runCLI(t, "products", "list", "--json"); err != nil {
		t.Fatalf("products list: %v\n%s", err, out)
	}
	out, err = runCLI(t, "watch", "set", "--where", "drops", "--pause", "--json")
	if err != nil || len(fake.patches) != 0 || !strings.Contains(out, `"p1"`) {
		t.Fatalf("watch set preview: err=%v patches=%v\n%s", err, fake.patches, out)
	}
	out, err = runCLI(t, "watch", "set", "--where", "drops", "--pause", "--apply", "--json")
	if err != nil || len(fake.patches) != 1 || !strings.Contains(fake.patches[0], `"paused":true`) {
		t.Fatalf("watch set apply: err=%v patches=%v\n%s", err, fake.patches, out)
	}

	out, err = runCLI(t, "drops", "--json")
	if err != nil {
		t.Fatalf("drops: %v\n%s", err, out)
	}
	if !strings.Contains(out, "B09DFCB66S") {
		t.Errorf("drops lacks the synced product:\n%s", out)
	}
}

func TestRecordProductClearsNulls(t *testing.T) {
	testenv.Isolate(t)
	ctx := context.Background()
	db := asStore(ctx)
	if db == nil {
		t.Skip("no local store in this environment")
	}
	first := `{"product_id":"p1","asin":"B09DFCB66S","marketplace":"com","price":60,"target_price":70,"last_error":"blocked","interval_minutes":1440,"status":"active","created_at":"2026-12-01T00:00:00Z"}`
	second := `{"product_id":"p1","asin":"B09DFCB66S","marketplace":"com","price":null,"target_price":null,"last_error":null,"interval_minutes":1440,"status":"active","created_at":"2026-12-01T00:00:00Z"}`
	for _, raw := range []string{first, second} {
		if err := recordProduct(ctx, db, json.RawMessage(raw)); err != nil {
			t.Fatal(err)
		}
	}
	ps, err := localProducts(ctx, db)
	if err != nil || len(ps) != 1 {
		t.Fatalf("products = %v, %v", ps, err)
	}
	if ps[0].TargetPrice != nil || ps[0].LastError != nil || ps[0].Price != nil {
		t.Errorf("nulls not stored: target=%v last_error=%v price=%v", ps[0].TargetPrice, ps[0].LastError, ps[0].Price)
	}
}

func TestParseSinceDays(t *testing.T) {
	if d, err := parseSinceDays("7d"); err != nil || d != 7*24*time.Hour {
		t.Errorf("7d = %v, %v", d, err)
	}
	if d, err := parseSinceDays("36h"); err != nil || d != 36*time.Hour {
		t.Errorf("36h = %v, %v", d, err)
	}
	for _, bad := range []string{"7w", "1.5d", "0", "99999999999"} {
		if _, err := parseSinceDays(bad); err == nil {
			t.Errorf("parseSinceDays(%q) accepted", bad)
		}
	}
}

// A newest read with no offer (price null) must not inherit an older price:
// an out-of-stock product gets no buy call, an explicit --price still wins.
func TestVerdictNewestNullPrice(t *testing.T) {
	now := time.Now().UTC()
	var hist []map[string]any
	for i, p := range []float64{40, 42, 45, 41, 39, 44, 43, 45, 38} {
		hist = append(hist, map[string]any{"price": p, "in_stock": true, "checked_at": now.Add(time.Duration(i-10) * 24 * time.Hour).Format(time.RFC3339)})
	}
	hist = append(hist, map[string]any{"price": nil, "in_stock": false, "checked_at": now.Add(-time.Hour).Format(time.RFC3339)})
	raw, _ := json.Marshal(map[string]any{"asin": "B09DFCB66S", "marketplace": "com", "currency": "USD", "history_days": 90, "history": hist})
	ref := productRef{ASIN: "B09DFCB66S", Marketplace: "com"}

	v, err := buildVerdict(ref, raw, []int{30}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.Price != nil || v.Verdict != "unknown" {
		t.Fatalf("newest null price: price=%v verdict=%q, want nil and unknown", v.Price, v.Verdict)
	}
	if v.InStock == nil || *v.InStock {
		t.Errorf("in_stock = %v, want false from the newest read", v.InStock)
	}
	if v.LastKnownPrice == nil || *v.LastKnownPrice != 38 {
		t.Errorf("last_known_price = %v, want 38", v.LastKnownPrice)
	}
	if len(v.Windows) != 1 || v.Windows[0].Points != 9 {
		t.Errorf("older prices should still feed the windows: %+v", v.Windows)
	}

	v, err = buildVerdict(ref, raw, []int{30}, f64(38), nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.PriceSource != "--price" || v.Verdict != "buy" {
		t.Errorf("--price should still be judged: source=%q verdict=%q", v.PriceSource, v.Verdict)
	}

	// Discount target rules keep using the newest known price.
	var h historyDoc
	_ = json.Unmarshal(raw, &h)
	if got := (&targetRule{DiscountPc: 10, Days: 30}).apply(h); got == nil || *got != 34.2 {
		t.Errorf("-10%% rule = %v, want 34.2", got)
	}
}

// watch set --apply on refs that are not in the local watchlist changes
// nothing, so it must exit with an error.
func TestWatchSetApplyUntrackedFails(t *testing.T) {
	testenv.Isolate(t)
	fake := &fakeAsin{}
	srv := httptest.NewServer(fake.handler(t))
	defer srv.Close()
	t.Setenv("ASIN_BASE_URL", srv.URL)
	t.Setenv("ASIN_API_KEY", "test-key")

	out, err := runCLI(t, "watch", "set", "B09DFCB66S", "--pause", "--apply", "--json")
	if err == nil {
		t.Fatalf("watch set --apply with no tracked match should fail\n%s", out)
	}
	if len(fake.patches) != 0 {
		t.Errorf("no PATCH expected, got %v", fake.patches)
	}
	if !strings.Contains(out, "not_tracked") {
		t.Errorf("the untracked ref should still be printed:\n%s", out)
	}
}

// Without a local watchlist the account total includes paused products, so
// --what-if-interval has no known estimate.
func TestBudgetWhatIfIntervalWithoutWatchlist(t *testing.T) {
	a := accountDoc{Credits: 300, MonthlyCredits: 0, Products: 10}
	v := buildBudget(a, nil, 1440, nil)
	if len(v.WhatIf) != 1 {
		t.Fatalf("what-if = %+v", v.WhatIf)
	}
	w := v.WhatIf[0]
	if w.MonthlyCredits != nil || w.Change != nil || w.RunwayDays != nil || !strings.Contains(w.Note, "unknown") {
		t.Errorf("what-if without a watchlist should be unknown, got %+v", w)
	}

	products := []productDoc{
		{ProductID: "p1", ASIN: "B09DFCB66S", IntervalMinutes: 1440, Status: "active"},
		{ProductID: "p2", ASIN: "B08N5WRWNW", IntervalMinutes: 60, Status: "paused"},
	}
	v = buildBudget(a, products, 1440, nil)
	if w := v.WhatIf[0]; w.MonthlyCredits == nil || *w.MonthlyCredits != round2(checksPerMonth(1440)) {
		t.Errorf("with a watchlist only the active product counts: %+v", w)
	}
}
