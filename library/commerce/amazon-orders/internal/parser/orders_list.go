package parser

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// nowFunc returns the current time; overridable in tests for deterministic
// resolution of relative delivery phrasing.
var nowFunc = time.Now

var weekdayNames = map[string]time.Weekday{
	"sunday": time.Sunday, "monday": time.Monday, "tuesday": time.Tuesday,
	"wednesday": time.Wednesday, "thursday": time.Thursday,
	"friday": time.Friday, "saturday": time.Saturday,
}

// resolveDeliveryDate converts Amazon's delivery phrasing into an ISO
// YYYY-MM-DD date. It handles relative forms used by international marketplaces
// ("today", "tomorrow", and weekday names like "Friday") as well as absolute
// calendar dates ("16 June", "June 16, 2026"). Returns "" when nothing resolves.
func resolveDeliveryDate(window string) string {
	now := nowFunc()
	head := strings.ToLower(window)
	if len(head) > 40 {
		head = head[:40]
	}
	switch {
	case strings.Contains(head, "today"):
		return now.Format("2006-01-02")
	case strings.Contains(head, "tomorrow"):
		return now.AddDate(0, 0, 1).Format("2006-01-02")
	}
	for name, wd := range weekdayNames {
		if strings.Contains(head, name) {
			delta := (int(wd) - int(now.Weekday()) + 7) % 7
			if delta == 0 {
				// "arriving Wednesday" on a Wednesday means next Wednesday;
				// same-day deliveries say "today", handled above.
				delta = 7
			}
			return now.AddDate(0, 0, delta).Format("2006-01-02")
		}
	}
	if d := FirstDateLike(window); d != "" {
		if t := ParseDate(d); !t.IsZero() {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// MarketplaceBaseURL is the origin used to absolutize relative order/track/invoice
// links found in the order-history HTML. It defaults to the US marketplace and is
// overridden at startup from the configured base_url (e.g. https://www.amazon.in)
// so links point at the user's actual marketplace rather than amazon.com.
var MarketplaceBaseURL = "https://www.amazon.com"

// MarketplaceCurrency is the fallback ISO currency assigned to an order when no
// currency-marked amount is found in its card. It defaults to USD and is set from
// the configured marketplace at startup (e.g. INR for amazon.in).
var MarketplaceCurrency = "USD"

// OrderSummary is the per-order data extracted from the order-history listing
// page. Detail-only fields (item.unit_price, payment_method, full ship_to
// address) are populated by ParseOrderDetail, not here.
type OrderSummary struct {
	OrderID     string   `json:"orderId"`
	PlacedDate  string   `json:"placedDate"` // ISO YYYY-MM-DD when parseable; raw string otherwise
	PlacedRaw   string   `json:"placedDateRaw,omitempty"`
	Total       float64  `json:"total"`
	Currency    string   `json:"currency,omitempty"` // "USD" for .com
	ShipTo      string   `json:"shipTo,omitempty"`
	Status      string   `json:"status,omitempty"`      // e.g. "Delivered", "Arriving May 20", "Out for delivery"
	ETADate     string   `json:"etaDate,omitempty"`     // ISO YYYY-MM-DD when status implies a future date
	DeliveredOn string   `json:"deliveredOn,omitempty"` // ISO YYYY-MM-DD
	ItemTitles  []string `json:"itemTitles,omitempty"`
	ASINs       []string `json:"asins,omitempty"`
	DetailURL   string   `json:"detailUrl,omitempty"`
	InvoiceURL  string   `json:"invoiceUrl,omitempty"`
	TrackURL    string   `json:"trackUrl,omitempty"`
}

// OrderListPage is the parsed result of a single /your-orders/orders page.
type OrderListPage struct {
	Orders              []OrderSummary `json:"orders"`
	PlaceholderOrderIDs []string       `json:"placeholderOrderIds,omitempty"`
	// CardOrder records every discovered order ID (rendered or placeholder) in
	// original page order so mixed pages merge hydrated placeholders into their
	// exact slots.
	CardOrder  []string `json:"-"`
	HasNext    bool     `json:"hasNext"`
	NextStart  int      `json:"nextStartIndex,omitempty"`
	TimeFilter string   `json:"timeFilter,omitempty"`
}

// ParseOrderList walks an order-history HTML page and returns one summary per
// .order-card container. When Amazon serves client-rendered placeholder cards
// whose text body is deferred to browser JS, any order IDs exposed on the card
// wrapper attributes (e.g. data-csa-c-slot-id) are collected in
// PlaceholderOrderIDs in page order for detail-page fallback hydration.
func ParseOrderList(htmlBytes []byte) (*OrderListPage, error) {
	doc, err := Parse(htmlBytes)
	if err != nil {
		return nil, err
	}
	page := &OrderListPage{}

	cards := FindAll(doc, func(n *html.Node) bool {
		// Match Amazon's order-card containers across A/B variants.
		if n.Type != html.ElementNode || n.Data != "div" {
			return false
		}
		return HasClass(n, "order-card") || HasClass(n, "js-order-card") || HasClassContaining(n, "order-card")
	})

	seen := map[string]bool{}
	placeholderSeen := map[string]bool{}
	for _, c := range cards {
		s := parseOrderCard(c)
		if s.OrderID != "" {
			if seen[s.OrderID] {
				continue
			}
			seen[s.OrderID] = true
			page.Orders = append(page.Orders, s)
			if placeholderSeen[s.OrderID] {
				// Earlier placeholder card for the same ID now has a rendered card;
				// remove it from PlaceholderOrderIDs while keeping its slot in CardOrder.
				delete(placeholderSeen, s.OrderID)
				filtered := page.PlaceholderOrderIDs[:0]
				for _, pid := range page.PlaceholderOrderIDs {
					if pid != s.OrderID {
						filtered = append(filtered, pid)
					}
				}
				page.PlaceholderOrderIDs = filtered
			} else {
				page.CardOrder = append(page.CardOrder, s.OrderID)
			}
			continue
		}
		if oid := extractPlaceholderCardOrderID(c); oid != "" && !seen[oid] && !placeholderSeen[oid] {
			placeholderSeen[oid] = true
			page.PlaceholderOrderIDs = append(page.PlaceholderOrderIDs, oid)
			page.CardOrder = append(page.CardOrder, oid)
		}
	}

	// Detect "Next" link presence to set HasNext (and NextStart if present).
	FindAll(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return false
		}
		if HasClassContaining(n, "a-last") {
			// .a-disabled means we are at the last page.
			if HasClassContaining(n, "a-disabled") {
				page.HasNext = false
			} else {
				page.HasNext = true
				if a := FirstByTag(n, "a"); a != nil {
					if href := Attr(a, "href"); href != "" {
						if u, perr := url.Parse(href); perr == nil {
							if rawStart := u.Query().Get("startIndex"); rawStart != "" {
								if startIdx, cerr := strconv.Atoi(rawStart); cerr == nil && startIdx > 0 {
									page.NextStart = startIdx
								}
							}
						}
					}
				}
			}
		}
		return true
	})

	return page, nil
}

// extractPlaceholderCardOrderID extracts an order ID from a client-rendered
// order-card placeholder whose body text is not yet populated in the initial
// HTML response. Amazon exposes the card's order ID in data-csa-c-slot-id
// (and in some variants data-csa-c-content-id or data-order-id) as
// "amzn1.yourorders.order-card.<ID>".
func extractPlaceholderCardOrderID(card *html.Node) string {
	attrKeys := []string{"data-csa-c-slot-id", "data-csa-c-content-id", "data-order-id"}
	var found string
	Walk(card, func(n *html.Node) bool {
		if found != "" || n.Type != html.ElementNode {
			return false
		}
		for _, key := range attrKeys {
			val := Attr(n, key)
			if val == "" {
				continue
			}
			if key != "data-order-id" && !strings.Contains(val, "amzn1.yourorders.order-card.") {
				continue
			}
			if oid := ExtractOrderID(val); oid != "" {
				found = oid
				return false
			}
		}
		return true
	})
	return found
}

func parseOrderCard(card *html.Node) OrderSummary {
	s := OrderSummary{Currency: MarketplaceCurrency}
	cardText := Text(card)

	// Order ID — most reliable signal.
	s.OrderID = ExtractOrderID(cardText)

	// Placed date: look for "ORDER PLACED <date>" pair.
	if i := strings.Index(strings.ToUpper(cardText), "ORDER PLACED"); i >= 0 {
		// Take the next 60 chars and find a date-shaped substring.
		window := cardText[i:min(i+80, len(cardText))]
		raw := FirstDateLike(window)
		if raw != "" {
			s.PlacedRaw = raw
			if t := ParseDate(raw); !t.IsZero() {
				s.PlacedDate = t.Format("2006-01-02")
			}
		}
	}

	// Total: first money string after "TOTAL" label, fall back to first currency-marked amount in card.
	foundTotal := false
	if i := strings.Index(strings.ToUpper(cardText), "TOTAL"); i >= 0 {
		window := cardText[i:min(i+60, len(cardText))]
		if total, currency, ok := ExtractMoneyWithCurrency(window); ok {
			s.Total = total
			foundTotal = true
			if currency != "" {
				s.Currency = currency
			}
		}
	}
	if !foundTotal {
		if total, currency, ok := ExtractMoneyWithCurrency(cardText); ok {
			s.Total = total
			if currency != "" {
				s.Currency = currency
			}
		}
	}

	// Recipient: SHIP TO label.
	if i := strings.Index(strings.ToUpper(cardText), "SHIP TO"); i >= 0 {
		window := cardText[i:min(i+80, len(cardText))]
		// Skip "SHIP TO" label, take everything until the ORDER # marker.
		window = strings.TrimSpace(strings.TrimPrefix(window, "SHIP TO"))
		window = strings.TrimSpace(strings.TrimPrefix(window, "Ship To"))
		window = strings.TrimSpace(strings.TrimPrefix(window, "Ship to"))
		if j := strings.Index(strings.ToUpper(window), "ORDER #"); j >= 0 {
			window = window[:j]
		}
		s.ShipTo = strings.TrimSpace(window)
	}

	// Status / delivery info: look for status keywords anywhere in the card.
	s.Status, s.ETADate, s.DeliveredOn = extractStatus(cardText)

	// Detail URL, invoice URL, track URL, ASINs/titles.
	s.DetailURL, s.InvoiceURL, s.TrackURL, s.ASINs, s.ItemTitles = extractCardLinks(card)

	return s
}

// extractStatus searches a card's text for status keywords and resolves a
// best-effort ETA or delivery date.
func extractStatus(cardText string) (status, eta, delivered string) {
	lower := strings.ToLower(cardText)

	// Hierarchy: Cancelled > Delivered > Out for delivery > Arriving > Shipped > Preparing
	switch {
	case strings.Contains(lower, "cancelled") || strings.Contains(lower, "canceled"):
		return "Cancelled", "", ""
	case strings.Contains(lower, "out for delivery"):
		status = "Out for delivery"
		if i := strings.Index(lower, "out for delivery"); i >= 0 {
			eta = resolveDeliveryDate(cardText[i+len("out for delivery"):min(i+len("out for delivery")+80, len(cardText))])
		}
		return
	case strings.Contains(lower, "delivered"):
		status = "Delivered"
		if i := strings.Index(lower, "delivered"); i >= 0 {
			window := cardText[i+len("delivered"):min(i+len("delivered")+80, len(cardText))]
			head := strings.ToLower(window)
			if len(head) > 30 {
				head = head[:30]
			}
			switch {
			case strings.Contains(head, "today"):
				delivered = nowFunc().Format("2006-01-02")
			case strings.Contains(head, "yesterday"):
				delivered = nowFunc().AddDate(0, 0, -1).Format("2006-01-02")
			default:
				if d := FirstDateLike(window); d != "" {
					if t := ParseDate(d); !t.IsZero() {
						delivered = t.Format("2006-01-02")
					}
				}
			}
		}
		return
	case strings.Contains(lower, "arriving"):
		status = "Arriving"
		if i := strings.Index(lower, "arriving"); i >= 0 {
			// Window starts after the word "arriving" so relative terms
			// ("today"/"tomorrow"/weekday) aren't shadowed by the label itself.
			eta = resolveDeliveryDate(cardText[i+len("arriving"):min(i+len("arriving")+80, len(cardText))])
		}
		return
	case strings.Contains(lower, "shipped"):
		status = "Shipped"
	case strings.Contains(lower, "preparing for shipment") || strings.Contains(lower, "not yet shipped"):
		status = "Preparing"
	case strings.Contains(lower, "returned"):
		status = "Returned"
	case strings.Contains(lower, "refunded"):
		status = "Refunded"
	}
	return
}

func extractCardLinks(card *html.Node) (detailURL, invoiceURL, trackURL string, asins, titles []string) {
	asinSeen := map[string]bool{}
	titleSeen := map[string]bool{}

	FindAll(card, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" {
			return true
		}
		href := Attr(n, "href")
		if href == "" {
			return true
		}
		switch {
		case strings.Contains(href, "order-details") && detailURL == "":
			detailURL = abs(href)
		case strings.Contains(href, "/gp/css/summary/print.html") && invoiceURL == "":
			invoiceURL = abs(href)
		case strings.Contains(href, "ship-track") && trackURL == "":
			trackURL = abs(href)
		case strings.Contains(href, "/dp/") || strings.Contains(href, "/gp/product/"):
			a := ExtractASIN(href)
			if a != "" && !asinSeen[a] {
				asinSeen[a] = true
				asins = append(asins, a)
			}
			t := strings.TrimSpace(Text(n))
			if t != "" && !titleSeen[t] {
				titleSeen[t] = true
				titles = append(titles, t)
			}
		}
		return true
	})
	return
}

// abs prepends the configured marketplace origin (MarketplaceBaseURL) to a
// relative URL when needed, so links resolve to the user's marketplace (e.g.
// amazon.in) rather than always amazon.com.
func abs(href string) string {
	if href == "" {
		return ""
	}
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		return href
	}
	base := strings.TrimRight(MarketplaceBaseURL, "/")
	if strings.HasPrefix(href, "//") {
		return "https:" + href
	}
	if strings.HasPrefix(href, "/") {
		return base + href
	}
	return base + "/" + href
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
