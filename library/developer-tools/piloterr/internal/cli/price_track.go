// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/store"
)

var (
	asinRe        = regexp.MustCompile(`^[A-Z0-9]{10}$`)
	asinInURLRe   = regexp.MustCompile(`(?i)/(?:dp|gp/product|product)/([A-Z0-9]{10})(?:[/?#]|$)`)
	allDigitsRe   = regexp.MustCompile(`^\d+$`)
	retailerPaths = map[string]string{
		"amazon":  "/v2/amazon/product",
		"walmart": "/v2/walmart/product",
		"ebay":    "/v2/ebay/product",
	}
)

// detectRetailer picks the retailer from a URL host or an id shape.
// An Amazon ASIN is 10 letters/digits; numeric ids are ambiguous between
// Walmart and eBay and need --retailer.
func detectRetailer(input string) (string, error) {
	s := strings.TrimSpace(input)
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		host := strings.ToLower(u.Hostname())
		switch {
		case strings.Contains(host, "amazon."):
			return "amazon", nil
		case strings.Contains(host, "walmart."):
			return "walmart", nil
		case strings.Contains(host, "ebay."):
			return "ebay", nil
		}
		return "", fmt.Errorf("cannot tell the retailer of %s; pass --retailer amazon, walmart or ebay", host)
	}
	if asinRe.MatchString(strings.ToUpper(s)) && !allDigitsRe.MatchString(s) {
		return "amazon", nil
	}
	return "", fmt.Errorf("cannot tell the retailer of %q; pass --retailer amazon, walmart or ebay", s)
}

// productID returns the stable id part of the input, for the snapshot key.
func productID(retailer, input string) string {
	s := strings.TrimSpace(input)
	if retailer == "amazon" {
		if m := asinInURLRe.FindStringSubmatch(s); len(m) == 2 {
			return strings.ToUpper(m[1])
		}
		if asinRe.MatchString(strings.ToUpper(s)) {
			return strings.ToUpper(s)
		}
	}
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		return strings.ToLower(u.Hostname()) + strings.TrimSuffix(u.EscapedPath(), "/")
	}
	return s
}

type priceSnapshot struct {
	TakenAt      string   `json:"taken_at"`
	Title        string   `json:"title,omitempty"`
	Price        *float64 `json:"price"`
	Currency     string   `json:"currency,omitempty"`
	Seller       string   `json:"seller,omitempty"`
	Availability string   `json:"availability,omitempty"`
	Rating       *float64 `json:"rating,omitempty"`
	Reviews      *int64   `json:"reviews,omitempty"`
	Offers       *int64   `json:"offers,omitempty"`
	LowestOffer  *float64 `json:"lowest_offer,omitempty"`
}

type priceChange struct {
	Field string `json:"field"`
	From  any    `json:"from"`
	To    any    `json:"to"`
}

type priceTrackView struct {
	Retailer       string         `json:"retailer"`
	Product        string         `json:"product"`
	Domain         string         `json:"domain,omitempty"`
	Credits        int            `json:"credits"`
	FirstSnapshot  bool           `json:"first_snapshot"`
	Current        priceSnapshot  `json:"current"`
	Previous       *priceSnapshot `json:"previous"`
	Changes        []priceChange  `json:"changes"`
	PriceChange    *float64       `json:"price_change,omitempty"`
	PriceChangePct *float64       `json:"price_change_pct,omitempty"`
	FetchFailures  []fetchFailure `json:"fetch_failures,omitempty"`
	Saved          bool           `json:"saved"`
}

func fptr(v float64, ok bool) *float64 {
	if !ok {
		return nil
	}
	return &v
}

func iptr(v float64, ok bool) *int64 {
	if !ok {
		return nil
	}
	n := int64(v)
	return &n
}

// firstNumber returns the first numeric value among slash-separated paths.
func firstNumber(m map[string]any, paths ...string) (float64, bool) {
	for _, p := range paths {
		if v, ok := numberAt(m, p); ok {
			return v, true
		}
	}
	return 0, false
}

func firstString(m map[string]any, paths ...string) string {
	for _, p := range paths {
		if s := strings.TrimSpace(stringAt(m, p)); s != "" {
			return s
		}
	}
	return ""
}

// snapshotFromProduct reads the fields price track follows from a product answer.
func snapshotFromProduct(retailer string, m map[string]any) priceSnapshot {
	s := priceSnapshot{TakenAt: nowTS()}
	switch retailer {
	case "amazon":
		s.Title = firstString(m, "title")
		s.Price = fptr(firstNumber(m, "price", "price/value", "price/amount", "pricing/price"))
		s.Currency = firstString(m, "currency", "price/currency")
		s.Seller = firstString(m, "merchant_information/name", "merchant_information/seller_name", "merchant_information/sold_by", "seller")
		s.Availability = firstString(m, "stock", "availability")
		s.Rating = fptr(firstNumber(m, "rating", "product_information/rated", "average_rating"))
		s.Reviews = iptr(firstNumber(m, "reviews_count", "ratings_count", "reviews"))
	case "walmart":
		s.Title = firstString(m, "name", "title")
		s.Price = fptr(firstNumber(m, "price_info/current_price/price", "price"))
		s.Currency = firstString(m, "price_info/current_price/currency_unit", "currency")
		s.Seller = firstString(m, "seller_display_name", "seller_name")
		s.Availability = firstString(m, "availability_status", "item_page_availability_status")
		s.Rating = fptr(firstNumber(m, "average_rating"))
		s.Reviews = iptr(firstNumber(m, "number_of_reviews"))
		s.Offers = iptr(firstNumber(m, "transactable_offer_count"))
	case "ebay":
		s.Title = firstString(m, "title")
		s.Price = fptr(firstNumber(m, "price"))
		s.Currency = firstString(m, "currency")
		s.Seller = firstString(m, "seller/name")
		s.Availability = firstString(m, "availability", "condition")
		s.Rating = fptr(firstNumber(m, "seller/positive_feedback_percent"))
	}
	return s
}

// applyOffers adds the offer count and lowest offer from /v2/amazon/product/offer.
func applyOffers(s *priceSnapshot, m map[string]any) {
	offers := jsonSlice(m, "results")
	n := int64(len(offers))
	s.Offers = &n
	lowest, found := math.MaxFloat64, false
	for _, o := range offers {
		if om, ok := o.(map[string]any); ok {
			if p, ok := numberAt(om, "price"); ok && p > 0 && p < lowest {
				lowest, found = p, true
			}
		}
	}
	if found {
		s.LowestOffer = &lowest
	}
}

func derefF(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func derefI(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// diffPrice lists the followed fields that changed between two snapshots.
func diffPrice(prev, cur priceSnapshot) []priceChange {
	out := make([]priceChange, 0)
	fl := func(name string, a, b *float64) {
		if (a == nil) != (b == nil) || (a != nil && b != nil && math.Abs(*a-*b) > 0.0001) {
			out = append(out, priceChange{Field: name, From: derefF(a), To: derefF(b)})
		}
	}
	in := func(name string, a, b *int64) {
		if (a == nil) != (b == nil) || (a != nil && b != nil && *a != *b) {
			out = append(out, priceChange{Field: name, From: derefI(a), To: derefI(b)})
		}
	}
	st := func(name, a, b string) {
		if !strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) {
			out = append(out, priceChange{Field: name, From: a, To: b})
		}
	}
	fl("price", prev.Price, cur.Price)
	st("currency", prev.Currency, cur.Currency)
	st("seller", prev.Seller, cur.Seller)
	st("availability", prev.Availability, cur.Availability)
	fl("rating", prev.Rating, cur.Rating)
	in("reviews", prev.Reviews, cur.Reviews)
	if prev.Offers != nil && cur.Offers != nil {
		// Only when both snapshots were taken with --offers.
		in("offers", prev.Offers, cur.Offers)
		fl("lowest_offer", prev.LowestOffer, cur.LowestOffer)
	}
	return out
}

func insertPriceSnapshot(ctx context.Context, db *store.Store, key, retailer, input string, s priceSnapshot) error {
	if db == nil {
		return nil
	}
	_, err := db.DB().ExecContext(ctx, `INSERT INTO piloterr_price_snapshots
		(product_key, retailer, input, taken_at, title, price, currency, seller, availability, rating, reviews, offers, lowest_offer)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		key, retailer, input, s.TakenAt, s.Title, derefF(s.Price), s.Currency, s.Seller, s.Availability,
		derefF(s.Rating), derefI(s.Reviews), derefI(s.Offers), derefF(s.LowestOffer))
	if err != nil {
		return fmt.Errorf("saving price snapshot: %w", err)
	}
	return nil
}

// priceSnapshots returns stored snapshots for a product, newest first.
func priceSnapshots(ctx context.Context, db *store.Store, key string, limit int) ([]priceSnapshot, error) {
	out := make([]priceSnapshot, 0)
	if db == nil {
		return out, nil
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT taken_at, title, price, currency, seller, availability, rating, reviews, offers, lowest_offer
		FROM piloterr_price_snapshots WHERE product_key = ? ORDER BY taken_at DESC LIMIT ?`, key, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s priceSnapshot
		var price, rating, lowest sql.NullFloat64
		var reviews, offers sql.NullInt64
		if err := rows.Scan(&s.TakenAt, &s.Title, &price, &s.Currency, &s.Seller, &s.Availability, &rating, &reviews, &offers, &lowest); err != nil {
			return nil, err
		}
		if price.Valid {
			s.Price = &price.Float64
		}
		if rating.Valid {
			s.Rating = &rating.Float64
		}
		if lowest.Valid {
			s.LowestOffer = &lowest.Float64
		}
		if reviews.Valid {
			s.Reviews = &reviews.Int64
		}
		if offers.Valid {
			s.Offers = &offers.Int64
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func newNovelPriceTrackCmd(flags *rootFlags) *cobra.Command {
	var flagRetailer, flagDomain string
	var flagOffers, flagHistory bool
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "track <product>",
		Short: "Watch Amazon, Walmart or eBay products and see price, seller and stock changes since the last run.",
		Long: `Read one product from Amazon (100 credits, ASIN or URL), Walmart (200 credits) or
eBay (300 credits), store the price, seller, availability, rating and review
count as a dated snapshot, and list what changed since the previous snapshot.
--offers adds the Amazon offer list (100 more credits): offer count and lowest
offer price. --history prints the stored series without calling the API.
The first run records the baseline.`,
		Example: strings.Trim(`
  piloterr-pp-cli price track B09DFCB66S --domain com --agent
  piloterr-pp-cli price track B09DFCB66S --domain fr --offers --json --select current.price,changes
  piloterr-pp-cli price track https://www.walmart.com/ip/5113183757 --json
  piloterr-pp-cli price track B09DFCB66S --history`, "\n"),
		Annotations: map[string]string{
			// No pp:data-source: --history reads the local store, every other
			// run calls the API, so RunE checks --data-source per mode.
			"mcp:read-only": "true",
			"pp:happy-args": "product=B09DFCB66S;--domain=com",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "price track")
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("price track takes exactly one product (ASIN, product URL or id)"))
			}
			input := strings.TrimSpace(args[0])
			retailer := strings.ToLower(flagRetailer)
			if retailer == "" {
				r, err := detectRetailer(input)
				if err != nil {
					return usageErr(err)
				}
				retailer = r
			}
			path, ok := retailerPaths[retailer]
			if !ok {
				return usageErr(fmt.Errorf("invalid --retailer %q: use amazon, walmart or ebay", flagRetailer))
			}
			if flagOffers && retailer != "amazon" {
				return usageErr(fmt.Errorf("--offers works with Amazon products only"))
			}
			if flagHistory && flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be 1 or more"))
			}
			domain := ""
			if retailer == "amazon" {
				domain = strings.TrimPrefix(strings.ToLower(firstNonEmpty(flagDomain, "com")), ".")
				if d := amazonMarketplace(input); d != "" && !cmd.Flags().Changed("domain") {
					domain = d
				}
			}
			id := productID(retailer, input)
			key := retailer + "|" + domain + "|" + id
			view := priceTrackView{Retailer: retailer, Product: id, Domain: domain, Changes: make([]priceChange, 0)}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			if flagHistory {
				if flags.dataSource == "live" {
					return usageErr(fmt.Errorf("price track --history reads stored snapshots and has no live equivalent; drop --data-source live"))
				}
				flags.agentSource = "local"
				snaps, err := priceSnapshots(ctx, piloterrStoreIfPresent(ctx), key, flagLimit)
				if err != nil {
					return err
				}
				rows := make([]map[string]any, 0, len(snaps))
				for _, s := range snaps {
					rows = append(rows, map[string]any{"taken_at": s.TakenAt, "price": derefF(s.Price), "currency": s.Currency,
						"seller": s.Seller, "availability": s.Availability, "lowest_offer": derefF(s.LowestOffer)})
				}
				return emitResult(cmd, flags, map[string]any{"retailer": retailer, "product": id, "domain": domain, "history": snaps},
					rows, "no snapshots stored for this product yet; run price track without --history first")
			}
			if flags.dataSource == "local" {
				return usageErr(fmt.Errorf("price track calls the API to take a new snapshot; use --history to read stored snapshots with --data-source local"))
			}
			flags.agentSource = "live"
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			params := map[string]string{"query": input}
			if retailer == "amazon" {
				params = map[string]string{"query": id, "domain": domain}
			}
			call, err := callPiloterr(ctx, c, path, params, 0, "price track")
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			m, err := decodeObject(call.Data)
			if err != nil {
				return apiErr(err)
			}
			view.Credits = call.Credits
			view.Current = snapshotFromProduct(retailer, m)
			if flagOffers {
				oc, oerr := callPiloterr(ctx, c, "/v2/amazon/product/offer", params, 0, "price track")
				view.Credits += oc.Credits
				if oerr != nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Input: "amazon offers", Error: apiErrorText(oerr)})
					warnf(cmd.ErrOrStderr(), "offer list unavailable: %s; snapshot saved without offers", apiErrorText(oerr))
				} else if om, perr := decodeObject(oc.Data); perr == nil {
					applyOffers(&view.Current, om)
				}
			}
			db := piloterrStore(ctx)
			prev, err := priceSnapshots(ctx, db, key, 1)
			if err != nil {
				warnf(cmd.ErrOrStderr(), "%v", err)
			}
			if len(prev) == 1 {
				p := prev[0]
				view.Previous = &p
				view.Changes = diffPrice(p, view.Current)
				if p.Price != nil && view.Current.Price != nil {
					d := *view.Current.Price - *p.Price
					view.PriceChange = &d
					if *p.Price != 0 {
						pct := math.Round(d / *p.Price * 10000) / 100
						view.PriceChangePct = &pct
					}
				}
			} else {
				view.FirstSnapshot = true
			}
			if err := insertPriceSnapshot(ctx, db, key, retailer, input, view.Current); err != nil {
				warnf(cmd.ErrOrStderr(), "%v", err)
			} else {
				view.Saved = db != nil
			}
			if view.Current.Price == nil {
				warnf(cmd.ErrOrStderr(), "the %s answer has no price for %s (out of stock or not shown)", retailer, id)
			}
			rows := []map[string]any{{"title": truncate(view.Current.Title, 50), "price": derefF(view.Current.Price),
				"currency": view.Current.Currency, "seller": view.Current.Seller, "availability": view.Current.Availability,
				"changes": len(view.Changes), "credits": view.Credits}}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				if view.FirstSnapshot {
					fmt.Fprintln(cmd.ErrOrStderr(), "first snapshot for this product: baseline recorded")
				}
				for _, ch := range view.Changes {
					fmt.Fprintf(cmd.ErrOrStderr(), "%s: %v -> %v\n", ch.Field, ch.From, ch.To)
				}
			}
			return emitResult(cmd, flags, view, rows, "")
		},
	}
	cmd.Flags().StringVar(&flagRetailer, "retailer", "", "amazon, walmart or ebay (detected from a URL or an ASIN)")
	cmd.Flags().StringVar(&flagDomain, "domain", "com", "Amazon marketplace: com, fr, co.uk, de, ...")
	cmd.Flags().BoolVar(&flagOffers, "offers", false, "Also read the Amazon offer list (100 more credits)")
	cmd.Flags().BoolVar(&flagHistory, "history", false, "Print the stored snapshots for this product; no API call")
	cmd.Flags().IntVar(&flagLimit, "limit", 30, "Snapshots to show with --history")
	return cmd
}

// amazonMarketplace returns the marketplace of an Amazon product URL
// ("amazon.fr" gives fr, "amazon.co.uk" gives co.uk), or "".
func amazonMarketplace(input string) string {
	u, err := url.Parse(strings.TrimSpace(input))
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if i := strings.Index(host, "amazon."); i >= 0 && (i == 0 || host[i-1] == '.') {
		return host[i+len("amazon."):]
	}
	return ""
}
