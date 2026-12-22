package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/commerce/amazon-orders/internal/parser"
	"github.com/mvanhorn/printing-press-library/library/commerce/amazon-orders/internal/store"
)

func placeholderOrderListHTML(orderIDs []string, hasNext bool) string {
	var sb strings.Builder
	sb.WriteString(`<html><head><title>Your Orders</title></head><body>`)
	for _, id := range orderIDs {
		fmt.Fprintf(&sb, `
<div class="order-card js-order-card" data-csa-c-type="widget" data-csa-c-content-id="amzn1.yourorders.order-card" data-csa-c-slot-id="amzn1.yourorders.order-card.%s">
  <div class="a-box-group a-spacing-base">
    <div class="js-deferred-order-card"></div>
  </div>
</div>`, id)
	}
	if hasNext {
		sb.WriteString(`<ul class="a-pagination"><li class="a-last"><a href="/your-orders/orders?timeFilter=months-3&amp;startIndex=10">Next</a></li></ul>`)
	} else {
		sb.WriteString(`<ul class="a-pagination"><li class="a-disabled a-last">Next</li></ul>`)
	}
	sb.WriteString(`</body></html>`)
	return sb.String()
}

func fakeOrderDetailHTML(orderID, placedDate, total, statusText, asin, title string) string {
	return fmt.Sprintf(`<html><head><title>Order Details</title></head><body>
<div><span>Order placed</span>   <span>%s</span></div>
<div><span>Order #</span>   <span>%s</span></div>
<div><span>Ship to</span> <span>Test Buyer</span> <span>Payment method</span> <span>Visa ending in 1234</span></div>
<div><span>Order Summary</span> <span>Item(s) Subtotal:</span> <span>%s</span> <span>Grand Total:</span> <span>%s</span></div>
<h4 class="a-color-base od-status-message"><span>%s</span></h4>
<a href="/dp/%s/ref=ppx_od_dt_b_asin_title">%s</a>
</body></html>`, placedDate, orderID, total, total, statusText, asin, title)
}

func TestOrdersListHydratesPlaceholderCards(t *testing.T) {
	ids := []string{
		"111-1000001-1000001",
		"111-1000002-1000002",
		"111-1000003-1000003",
	}
	var detailCalls atomic.Int32
	setupAuthGuardCommandEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/your-orders/orders":
			_, _ = w.Write([]byte(placeholderOrderListHTML(ids, false)))
		case "/your-orders/order-details":
			detailCalls.Add(1)
			oid := r.URL.Query().Get("orderID")
			switch oid {
			case ids[0]:
				_, _ = w.Write([]byte(fakeOrderDetailHTML(oid, "December 20, 2026", "$29.50", "Delivered December 21, 2026", "B0TEST0001", "USB-C Cable")))
			case ids[1]:
				_, _ = w.Write([]byte(fakeOrderDetailHTML(oid, "December 15, 2026", "$14.00", "Arriving December 24, 2026", "B0TEST0002", "Desk Lamp")))
			case ids[2]:
				_, _ = w.Write([]byte(fakeOrderDetailHTML(oid, "December 10, 2026", "$99.99", "Delivered December 12, 2026", "B0TEST0003", "Keyboard Stand")))
			default:
				http.NotFound(w, r)
			}
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	})

	out, _, err := runRootForTest(t, "--json", "--no-input", "--yes", "--data-source", "live", "--rate-limit", "0", "orders", "list")
	if err != nil {
		t.Fatalf("orders list failed: %v (out=%q)", err, out)
	}
	if got := detailCalls.Load(); got != 3 {
		t.Fatalf("detailCalls = %d, want 3", got)
	}

	var env struct {
		Results []parser.OrderSummary `json:"results"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("unmarshal output: %v (out=%q)", err, out)
	}
	if len(env.Results) != 3 {
		t.Fatalf("len(results) = %d, want 3", len(env.Results))
	}
	// Verify exact page order and hydrated fields.
	for i, wantID := range ids {
		if env.Results[i].OrderID != wantID {
			t.Errorf("results[%d].OrderID = %q, want %q", i, env.Results[i].OrderID, wantID)
		}
		if env.Results[i].PlacedDate == "" {
			t.Errorf("results[%d].PlacedDate is empty", i)
		}
		if env.Results[i].Total <= 0 {
			t.Errorf("results[%d].Total = %v, want > 0", i, env.Results[i].Total)
		}
		if len(env.Results[i].ItemTitles) != 1 || len(env.Results[i].ASINs) != 1 {
			t.Errorf("results[%d] items/asins = (%v, %v), want 1 each", i, env.Results[i].ItemTitles, env.Results[i].ASINs)
		}
	}
	if env.Results[0].Total != 29.50 || env.Results[0].PlacedDate != "2026-12-20" || env.Results[0].Status != "Delivered" {
		t.Errorf("results[0] = %+v", env.Results[0])
	}
	if env.Results[1].Status != "Arriving" || env.Results[1].ETADate != "2026-12-24" {
		t.Errorf("results[1] = %+v", env.Results[1])
	}
}

func TestOrdersListLimitCapsDetailHydrationRequests(t *testing.T) {
	ids := []string{
		"111-2000001-2000001",
		"111-2000002-2000002",
		"111-2000003-2000003",
		"111-2000004-2000004",
		"111-2000005-2000005",
	}
	var detailCalls atomic.Int32
	setupAuthGuardCommandEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/your-orders/orders":
			_, _ = w.Write([]byte(placeholderOrderListHTML(ids, true)))
		case "/your-orders/order-details":
			detailCalls.Add(1)
			oid := r.URL.Query().Get("orderID")
			_, _ = w.Write([]byte(fakeOrderDetailHTML(oid, "December 18, 2026", "$12.34", "Delivered December 19, 2026", "B0LIMIT001", "Item "+oid)))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	})

	out, _, err := runRootForTest(t, "--json", "--no-input", "--yes", "--data-source", "live", "--rate-limit", "0", "orders", "list", "--limit", "2")
	if err != nil {
		t.Fatalf("orders list --limit 2 failed: %v", err)
	}
	if got := detailCalls.Load(); got != 2 {
		t.Fatalf("detailCalls = %d, want exactly 2 (must not over-fetch beyond --limit)", got)
	}

	var env struct {
		Results []parser.OrderSummary `json:"results"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("unmarshal output: %v", err)
	}
	if len(env.Results) != 2 || env.Results[0].OrderID != ids[0] || env.Results[1].OrderID != ids[1] {
		t.Fatalf("results = %+v, want first 2 IDs in order", env.Results)
	}
}

func TestOrdersListServerRenderedMakesZeroDetailCalls(t *testing.T) {
	serverRenderedHTML := `<html><head><title>Your Orders</title></head><body>
<div class="order-card js-order-card">
  <span>ORDER PLACED</span><span>May 5, 2026</span>
  <span>TOTAL</span><span>$51.46</span>
  <span>SHIP TO</span><span>Test User</span>
  <span>ORDER # 111-3000001-3000001</span>
  <a href="/dp/B0LEGACY01">Legacy Product One</a>
  <span>Delivered May 7, 2026</span>
</div>
<div class="order-card js-order-card">
  <span>ORDER PLACED</span><span>May 3, 2026</span>
  <span>TOTAL</span><span>$19.99</span>
  <span>SHIP TO</span><span>Test User</span>
  <span>ORDER # 111-3000002-3000002</span>
  <a href="/dp/B0LEGACY02">Legacy Product Two</a>
  <span>Delivered May 5, 2026</span>
</div>
</body></html>`

	var detailCalls atomic.Int32
	setupAuthGuardCommandEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/your-orders/orders":
			_, _ = w.Write([]byte(serverRenderedHTML))
		case "/your-orders/order-details":
			detailCalls.Add(1)
			http.Error(w, "should not be called for server-rendered HTML", http.StatusInternalServerError)
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	})

	out, _, err := runRootForTest(t, "--json", "--no-input", "--yes", "--data-source", "live", "--rate-limit", "0", "orders", "list")
	if err != nil {
		t.Fatalf("orders list failed: %v", err)
	}
	if got := detailCalls.Load(); got != 0 {
		t.Fatalf("detailCalls = %d, want 0 for server-rendered list HTML", got)
	}

	var env struct {
		Results []parser.OrderSummary `json:"results"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("unmarshal output: %v", err)
	}
	if len(env.Results) != 2 || env.Results[0].OrderID != "111-3000001-3000001" {
		t.Fatalf("results = %+v, want 2 server-rendered orders", env.Results)
	}
}

func TestOrdersListHydrationAuthInterstitialFails(t *testing.T) {
	ids := []string{"111-4000001-4000001", "111-4000002-4000002"}
	setupAuthGuardCommandEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/your-orders/orders":
			_, _ = w.Write([]byte(placeholderOrderListHTML(ids, false)))
		case "/your-orders/order-details":
			_, _ = w.Write([]byte(signInInterstitialHTML))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	})

	_, _, err := runRootForTest(t, "--json", "--no-input", "--yes", "--data-source", "live", "--rate-limit", "0", "orders", "list")
	if err == nil {
		t.Fatal("expected auth interstitial error during order-details hydration")
	}
	if !parser.IsAuthInterstitialError(err) {
		t.Fatalf("error = %v, want auth interstitial error", err)
	}
}

func TestSyncOrdersHydratesPlaceholderHTML(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sync-placeholder.db")
	ids := []string{"111-5000001-5000001", "111-5000002-5000002"}
	setupAuthGuardCommandEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/your-orders/orders":
			_, _ = w.Write([]byte(placeholderOrderListHTML(ids, false)))
		case "/your-orders/order-details":
			oid := r.URL.Query().Get("orderID")
			_, _ = w.Write([]byte(fakeOrderDetailHTML(oid, "December 20, 2026", "$21.00", "Delivered December 21, 2026", "B0SYNC0001", "Synced Item")))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	})

	_, _, err := runRootForTest(t, "--json", "--no-input", "--yes", "--rate-limit", "0", "sync", "--resources", "orders", "--max-pages", "1", "--db", dbPath)
	if err != nil {
		t.Fatalf("sync --resources orders failed: %v", err)
	}

	db, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer db.Close()
	storedIDs, err := db.ListIDs("orders")
	if err != nil {
		t.Fatalf("ListIDs: %v", err)
	}
	if len(storedIDs) != 2 {
		t.Fatalf("stored order IDs = %v, want 2 hydrated orders", storedIDs)
	}
}

func TestOrdersListPartialHydrationFailureReturnsError(t *testing.T) {
	ids := []string{"111-6000001-6000001", "111-6000002-6000002"}
	setupAuthGuardCommandEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/your-orders/orders":
			_, _ = w.Write([]byte(placeholderOrderListHTML(ids, false)))
		case "/your-orders/order-details":
			oid := r.URL.Query().Get("orderID")
			if oid == ids[1] {
				http.Error(w, "upstream failure", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(fakeOrderDetailHTML(oid, "December 20, 2026", "$21.00", "Delivered December 21, 2026", "B0PART0001", "Good Item")))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	})

	_, _, err := runRootForTest(t, "--json", "--no-input", "--yes", "--data-source", "live", "--rate-limit", "0", "orders", "list")
	if err == nil {
		t.Fatal("expected error when 1 of 2 placeholder orders fails to hydrate")
	}
	if !strings.Contains(err.Error(), "failed to hydrate 1 of 2") {
		t.Fatalf("unexpected error = %v, want partial hydration failure details", err)
	}
}

func TestSyncOrdersPartialFailureDoesNotAdvanceCheckpoint(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sync-partial-fail.db")
	ids := []string{"111-6100001-6100001", "111-6100002-6100002"}
	setupAuthGuardCommandEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/your-orders/orders":
			_, _ = w.Write([]byte(placeholderOrderListHTML(ids, true)))
		case "/your-orders/order-details":
			oid := r.URL.Query().Get("orderID")
			if oid == ids[1] {
				http.Error(w, "permanent client failure", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(fakeOrderDetailHTML(oid, "December 20, 2026", "$21.00", "Delivered December 21, 2026", "B0PART0002", "Good Item")))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	})

	_, _, err := runRootForTest(t, "--json", "--no-input", "--yes", "--rate-limit", "0", "sync", "--resources", "orders", "--max-pages", "1", "--db", dbPath)
	if err == nil {
		t.Fatal("expected sync --resources orders to fail on partial page hydration failure")
	}

	db, openErr := store.OpenWithContext(context.Background(), dbPath)
	if openErr != nil {
		t.Fatalf("open store: %v", openErr)
	}
	defer db.Close()
	cursor, lastSynced, count, _ := db.GetSyncState("orders")
	if cursor != "" || !lastSynced.IsZero() || count != 0 {
		t.Fatalf("sync state advanced on failed page: cursor=%q lastSynced=%v count=%d", cursor, lastSynced, count)
	}
}

func TestOrdersListMixedRenderedAndPlaceholderMergesInOrderWithLimit(t *testing.T) {
	mixedHTML := `<html><head><title>Your Orders</title></head><body>
<div class="order-card js-order-card">
  <span>ORDER PLACED</span><span>May 10, 2026</span>
  <span>TOTAL</span><span>$10.00</span>
  <span>SHIP TO</span><span>Test User</span>
  <span>ORDER # 111-7000001-7000001</span>
  <a href="/dp/B0MIXED001">Rendered First</a>
  <span>Delivered May 11, 2026</span>
</div>
<div class="order-card js-order-card" data-csa-c-slot-id="amzn1.yourorders.order-card.111-7000002-7000002">
  <div class="js-deferred-order-card"></div>
</div>
<div class="order-card js-order-card">
  <span>ORDER PLACED</span><span>May 8, 2026</span>
  <span>TOTAL</span><span>$30.00</span>
  <span>SHIP TO</span><span>Test User</span>
  <span>ORDER # 111-7000003-7000003</span>
  <a href="/dp/B0MIXED003">Rendered Third</a>
  <span>Delivered May 9, 2026</span>
</div>
<div class="order-card js-order-card" data-csa-c-slot-id="amzn1.yourorders.order-card.111-7000004-7000004">
  <div class="js-deferred-order-card"></div>
</div>
</body></html>`

	var fetchedIDs []string
	var mu sync.Mutex
	setupAuthGuardCommandEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/your-orders/orders":
			_, _ = w.Write([]byte(mixedHTML))
		case "/your-orders/order-details":
			oid := r.URL.Query().Get("orderID")
			mu.Lock()
			fetchedIDs = append(fetchedIDs, oid)
			mu.Unlock()
			_, _ = w.Write([]byte(fakeOrderDetailHTML(oid, "May 9, 2026", "$20.00", "Delivered May 10, 2026", "B0MIXED002", "Hydrated Second")))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	})

	out, _, err := runRootForTest(t, "--json", "--no-input", "--yes", "--data-source", "live", "--rate-limit", "0", "orders", "list", "--limit", "3")
	if err != nil {
		t.Fatalf("orders list mixed page failed: %v", err)
	}
	if len(fetchedIDs) != 1 || fetchedIDs[0] != "111-7000002-7000002" {
		t.Fatalf("fetched detail IDs = %v, want only [111-7000002-7000002] (4th slot is beyond --limit 3)", fetchedIDs)
	}

	var env struct {
		Results []parser.OrderSummary `json:"results"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("unmarshal output: %v", err)
	}
	wantOrder := []string{"111-7000001-7000001", "111-7000002-7000002", "111-7000003-7000003"}
	if len(env.Results) != len(wantOrder) {
		t.Fatalf("len(results) = %d, want 3", len(env.Results))
	}
	for i, want := range wantOrder {
		if env.Results[i].OrderID != want {
			t.Errorf("results[%d].OrderID = %q, want %q", i, env.Results[i].OrderID, want)
		}
	}
	if env.Results[1].Total != 20.00 {
		t.Errorf("hydrated middle order Total = %v, want 20.00", env.Results[1].Total)
	}
}

func TestOrdersListHydrationRespectsRateLimitUnderConcurrentWorkers(t *testing.T) {
	ids := []string{
		"111-8000001-8000001",
		"111-8000002-8000002",
		"111-8000003-8000003",
	}
	var mu sync.Mutex
	var detailTimes []time.Time
	setupAuthGuardCommandEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/your-orders/orders":
			_, _ = w.Write([]byte(placeholderOrderListHTML(ids, false)))
		case "/your-orders/order-details":
			mu.Lock()
			detailTimes = append(detailTimes, time.Now())
			mu.Unlock()
			oid := r.URL.Query().Get("orderID")
			_, _ = w.Write([]byte(fakeOrderDetailHTML(oid, "December 20, 2026", "$15.00", "Delivered December 21, 2026", "B0RATE0001", "Paced Item")))
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	})

	// 10 req/s => 100ms minimum spacing between requests. Across 3 detail requests,
	// first-to-last start span must be >= ~170ms (not 0ms simultaneous burst).
	_, _, err := runRootForTest(t, "--json", "--no-input", "--yes", "--data-source", "live", "--rate-limit", "10", "orders", "list")
	if err != nil {
		t.Fatalf("orders list failed: %v", err)
	}
	if len(detailTimes) != 3 {
		t.Fatalf("detail request count = %d, want 3", len(detailTimes))
	}
	span := detailTimes[len(detailTimes)-1].Sub(detailTimes[0])
	if span < 150*time.Millisecond {
		t.Fatalf("3 concurrent detail requests completed within %v at --rate-limit 10, want >= 150ms (serialized slot pacing)", span)
	}
}
