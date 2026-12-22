package parser

import (
	"strings"
	"testing"
	"time"
)

func TestParseOrderListExtractsPlaceholderOrderIDsInOrder(t *testing.T) {
	html := `<html><body>
<div class="order-card js-order-card" data-csa-c-type="widget" data-csa-c-content-id="amzn1.yourorders.order-card" data-csa-c-slot-id="amzn1.yourorders.order-card.111-1111111-1111111">
  <div class="a-box-group a-spacing-base">
    <div class="js-deferred-order-card"></div>
  </div>
</div>
<div class="order-card js-order-card" data-csa-c-slot-id="amzn1.yourorders.order-card.112-2222222-2222222">
  <div class="a-box-group a-spacing-base">
    <div class="js-deferred-order-card"></div>
  </div>
</div>
<div class="order-card js-order-card" data-csa-c-slot-id="amzn1.yourorders.order-card.111-1111111-1111111">
  <div class="js-deferred-order-card"></div>
</div>
<div class="order-card js-order-card" data-csa-c-slot-id="amzn1.yourorders.order-card.D01-3333333-3333333">
  <div class="js-deferred-order-card"></div>
</div>
<ul class="a-pagination">
  <li class="a-last"><a href="/your-orders/orders?timeFilter=months-3&amp;startIndex=10">Next</a></li>
</ul>
</body></html>`

	page, err := ParseOrderList([]byte(html))
	if err != nil {
		t.Fatalf("ParseOrderList: %v", err)
	}
	if len(page.Orders) != 0 {
		t.Fatalf("Orders = %d, want 0 for placeholder cards", len(page.Orders))
	}
	wantIDs := []string{
		"111-1111111-1111111",
		"112-2222222-2222222",
		"D01-3333333-3333333",
	}
	if len(page.PlaceholderOrderIDs) != len(wantIDs) {
		t.Fatalf("PlaceholderOrderIDs = %v, want %v", page.PlaceholderOrderIDs, wantIDs)
	}
	for i, want := range wantIDs {
		if page.PlaceholderOrderIDs[i] != want {
			t.Errorf("PlaceholderOrderIDs[%d] = %q, want %q", i, page.PlaceholderOrderIDs[i], want)
		}
	}
	if !page.HasNext {
		t.Errorf("HasNext = false, want true")
	}
	if page.NextStart != 10 {
		t.Errorf("NextStart = %d, want 10", page.NextStart)
	}
}

func TestParseOrderDetailIndentedHTMLAndToOrderSummary(t *testing.T) {
	origNow := nowFunc
	nowFunc = func() time.Time { return time.Date(2026, 12, 21, 15, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { nowFunc = origNow })

	pad := strings.Repeat(" \n\t ", 30) // >100 chars of whitespace indentation
	html := `<html><body>
<div><span>Order placed</span>` + pad + `<span>December 19, 2026</span></div>
<div><span>Order #</span>` + pad + `<span>111-4444444-4444444</span></div>
<div><span>Ship to</span>` + pad + `<span>Alex Example</span><span>Payment method</span><span>Prime Visa ending in 4321</span></div>
<div>
  <span>Order Summary</span>
  <span>Item(s) Subtotal:</span>` + pad + `<span>$39.99</span>
  <span>Shipping &amp; Handling:</span>` + pad + `<span>$0.00</span>
  <span>Estimated tax to be collected:</span>` + pad + `<span>$3.00</span>
  <span>Grand Total:</span>` + pad + `<span>$42.99</span>
</div>
<h4 class="a-color-base od-status-message"><span>Delivered today</span></h4>
<a href="/dp/B0EXAMPLE9/ref=ppx_od_dt_b_asin_title">Mechanical Keycap Puller</a>
</body></html>`

	detail, err := ParseOrderDetail([]byte(html))
	if err != nil {
		t.Fatalf("ParseOrderDetail: %v", err)
	}
	if detail.OrderID != "111-4444444-4444444" {
		t.Errorf("OrderID = %q", detail.OrderID)
	}
	if detail.PlacedDate != "2026-12-19" {
		t.Errorf("PlacedDate = %q, want 2026-12-19", detail.PlacedDate)
	}
	if detail.GrandTotal != 42.99 {
		t.Errorf("GrandTotal = %v, want 42.99", detail.GrandTotal)
	}
	if len(detail.Shipments) != 1 || detail.Shipments[0].Status != "Delivered" || detail.Shipments[0].DeliveredOn != "2026-12-21" {
		t.Fatalf("Shipments = %+v, want Delivered on 2026-12-21", detail.Shipments)
	}

	summary := detail.ToOrderSummary()
	if summary.OrderID != "111-4444444-4444444" {
		t.Errorf("summary.OrderID = %q", summary.OrderID)
	}
	if summary.PlacedDate != "2026-12-19" {
		t.Errorf("summary.PlacedDate = %q, want 2026-12-19", summary.PlacedDate)
	}
	if summary.Total != 42.99 {
		t.Errorf("summary.Total = %v, want 42.99", summary.Total)
	}
	if summary.Status != "Delivered" || summary.DeliveredOn != "2026-12-21" {
		t.Errorf("summary status/delivered = (%q, %q), want (Delivered, 2026-12-21)", summary.Status, summary.DeliveredOn)
	}
	if len(summary.ASINs) != 1 || summary.ASINs[0] != "B0EXAMPLE9" {
		t.Errorf("summary.ASINs = %v, want [B0EXAMPLE9]", summary.ASINs)
	}
	if len(summary.ItemTitles) != 1 || summary.ItemTitles[0] != "Mechanical Keycap Puller" {
		t.Errorf("summary.ItemTitles = %v", summary.ItemTitles)
	}
	if !strings.Contains(summary.DetailURL, "orderID=111-4444444-4444444") {
		t.Errorf("summary.DetailURL = %q", summary.DetailURL)
	}
}
