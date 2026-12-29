// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Shared layer for the hand-written Asin commands: the local store and its
// extra tables, ASIN and Amazon link parsing, the recording transport that
// files every product, price point and offers answer locally, the credit
// model, Asin's error codes, and small output helpers.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/commerce/asin/internal/client"
	"github.com/mvanhorn/printing-press-library/library/commerce/asin/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/commerce/asin/internal/store"
)

const asStoreName = "asin-pp-cli"

// ---------------------------------------------------------------------------
// Marketplaces, ASINs and Amazon links

// amazonStores are the Amazon stores Asin supports, keyed by store domain, in
// the API's order, with each store's currency (used when an answer carries
// none). The marketplace code is the domain after "amazon.".
var amazonStores = []struct{ Domain, Currency string }{
	{"amazon.com", "USD"}, {"amazon.co.uk", "GBP"}, {"amazon.de", "EUR"}, {"amazon.fr", "EUR"},
	{"amazon.it", "EUR"}, {"amazon.es", "EUR"}, {"amazon.ca", "CAD"}, {"amazon.co.jp", "JPY"},
	{"amazon.com.br", "BRL"}, {"amazon.com.mx", "MXN"}, {"amazon.in", "INR"},
}

// asMarketplaces are the marketplace codes the API takes ("com", "co.uk"...).
var asMarketplaces, asMarketplaceCurrency = func() ([]string, map[string]string) {
	codes := make([]string, 0, len(amazonStores))
	cur := map[string]string{}
	for _, st := range amazonStores {
		code := strings.TrimPrefix(st.Domain, "amazon.")
		codes = append(codes, code)
		cur[code] = st.Currency
	}
	return codes, cur
}()

var (
	asinPattern     = regexp.MustCompile(`^[A-Za-z0-9]{10}$`)
	asinPathPattern = regexp.MustCompile(`(?i)/(?:dp|gp/product|gp/aw/d|exec/obidos/asin|o/asin|product-reviews)/([A-Za-z0-9]{10})(?:[/?#.]|$)`)
	shortLinkHosts  = []string{"amzn.to", "a.co", "amzn.eu", "amzn.asia", "amzn.com"}
)

func validMarketplace(m string) bool {
	for _, v := range asMarketplaces {
		if v == m {
			return true
		}
	}
	return false
}

// normalizeMarketplace accepts "com", ".com", "amazon.de" or "www.amazon.de".
func normalizeMarketplace(m string) (string, error) {
	m = strings.ToLower(strings.TrimSpace(m))
	m = strings.TrimPrefix(m, "www.")
	m = strings.TrimPrefix(m, "amazon")
	m = strings.TrimPrefix(m, ".")
	if m == "" {
		return "com", nil
	}
	if !validMarketplace(m) {
		return "", usageErr(fmt.Errorf("invalid marketplace %q: use one of %s", m, strings.Join(asMarketplaces, ", ")))
	}
	return m, nil
}

// productRef is what an ASIN or an Amazon link resolves to locally.
type productRef struct {
	Input       string `json:"input"`
	ASIN        string `json:"asin,omitempty"`
	Marketplace string `json:"marketplace"`
	// ShortLink is set for amzn.to / a.co links: only POST /products can
	// resolve them, so ASIN is empty.
	ShortLink bool `json:"short_link,omitempty"`
}

// parseProductRef resolves an ASIN, an Amazon product link or a short link.
// A full link sets the marketplace from its host; otherwise market is used.
func parseProductRef(in, market string) (productRef, error) {
	in = strings.TrimSpace(in)
	ref := productRef{Input: in, Marketplace: market}
	if ref.Marketplace == "" {
		ref.Marketplace = "com"
	}
	if in == "" {
		return ref, usageErr(errors.New("empty product: give an ASIN such as B09DFCB66S or an Amazon link"))
	}
	if asinPattern.MatchString(in) {
		ref.ASIN = strings.ToUpper(in)
		return ref, nil
	}
	raw := in
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ref, usageErr(fmt.Errorf("%q is neither a 10-character ASIN nor an Amazon link", in))
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range shortLinkHosts {
		if host == h || host == "www."+h {
			ref.ShortLink = true
			return ref, nil
		}
	}
	i := strings.Index(host, "amazon.")
	if i < 0 {
		return ref, usageErr(fmt.Errorf("%q is neither a 10-character ASIN nor an Amazon link", in))
	}
	suffix := host[i+len("amazon."):]
	if !validMarketplace(suffix) {
		return ref, usageErr(fmt.Errorf("%q is on amazon.%s, a store Asin does not support (%s)", in, suffix, strings.Join(asMarketplaces, ", ")))
	}
	ref.Marketplace = suffix
	m := asinPathPattern.FindStringSubmatch(u.EscapedPath())
	if m == nil {
		return ref, usageErr(fmt.Errorf("no ASIN found in %q: use a product link (…/dp/B09DFCB66S) or the ASIN itself", in))
	}
	ref.ASIN = strings.ToUpper(m[1])
	return ref, nil
}

// requireASIN parses a reference that must resolve to an ASIN locally.
func requireASIN(in, market string) (productRef, error) {
	ref, err := parseProductRef(in, market)
	if err != nil {
		return ref, err
	}
	if ref.ShortLink {
		return ref, usageErr(fmt.Errorf("%q is a short link; open it once and paste the full amazon link or the ASIN", in))
	}
	return ref, nil
}

// ---------------------------------------------------------------------------
// Local store

var (
	asStoreMu   sync.Mutex
	asStores    = map[string]*store.Store{}
	asStoreErrs = map[string]error{}
)

func asDBPath() string { return defaultDBPath(asStoreName) }

// asStore returns the process-wide local store, opened and migrated once per
// path. It returns nil when local data is disabled, under the mock verifier,
// or when the store cannot be opened (reported once on stderr).
func asStore(ctx context.Context) *store.Store {
	if localDataDisabled() || cliutil.IsVerifyEnv() {
		return nil
	}
	path := asDBPath()
	asStoreMu.Lock()
	defer asStoreMu.Unlock()
	if db, ok := asStores[path]; ok {
		return db
	}
	if _, failed := asStoreErrs[path]; failed {
		return nil
	}
	db, err := store.OpenWithContext(context.WithoutCancel(ctx), path)
	if err != nil {
		asStoreErrs[path] = err
		fmt.Fprintf(os.Stderr, "warning: local store unavailable: %v\n", err)
		return nil
	}
	asStores[path] = db
	return db
}

// asStoreIfPresent is asStore for read-only paths: it never creates a store.
func asStoreIfPresent(ctx context.Context) *store.Store {
	if _, err := os.Stat(asDBPath()); err != nil {
		return nil
	}
	return asStore(ctx)
}

// pricePoint is one read of Amazon for an ASIN on a marketplace.
type pricePoint struct {
	Price     *float64 `json:"price"`
	InStock   *bool    `json:"in_stock"`
	Seller    *string  `json:"seller,omitempty"`
	Coupon    *string  `json:"coupon,omitempty"`
	CheckedAt string   `json:"checked_at"`
}

func nullable[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func boolPtrInt(b *bool) any {
	if b == nil {
		return nil
	}
	if *b {
		return 1
	}
	return 0
}

// recordPricePoints files price points, ignoring ones already stored.
func recordPricePoints(ctx context.Context, db *store.Store, asin, market, currency string, pts []pricePoint) error {
	if db == nil || asin == "" || len(pts) == 0 {
		return nil
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := db.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO as_price_points (asin, marketplace, checked_at, price, in_stock, seller, coupon, currency, recorded_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (asin, marketplace, checked_at) DO NOTHING`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, p := range pts {
		if p.CheckedAt == "" {
			continue
		}
		if _, err := stmt.ExecContext(ctx, strings.ToUpper(asin), market, p.CheckedAt, nullable(p.Price), boolPtrInt(p.InStock), nullable(p.Seller), nullable(p.Coupon), currency, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// storedPoints returns the stored price points of an ASIN, oldest first.
func storedPoints(ctx context.Context, db *store.Store, asin, market string, since time.Time) ([]pricePoint, error) {
	if db == nil {
		return nil, nil
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT checked_at, price, in_stock, seller, coupon FROM as_price_points
		WHERE asin = ? AND marketplace = ? AND checked_at >= ? ORDER BY checked_at`, strings.ToUpper(asin), market, since.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []pricePoint
	for rows.Next() {
		var p pricePoint
		var price *float64
		var inStock *int64
		var seller, coupon *string
		if err := rows.Scan(&p.CheckedAt, &price, &inStock, &seller, &coupon); err != nil {
			return nil, err
		}
		p.Price, p.Seller, p.Coupon = price, seller, coupon
		if inStock != nil {
			b := *inStock != 0
			p.InStock = &b
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// offersDoc is the answer of GET and POST /offers.
type offersDoc struct {
	ASIN            string        `json:"asin"`
	Marketplace     string        `json:"marketplace"`
	Currency        string        `json:"currency"`
	FetchedAt       *string       `json:"fetched_at"`
	Charged         bool          `json:"charged"`
	AmazonPrice     *float64      `json:"amazon_price"`
	LowestNewPrice  *float64      `json:"lowest_new_price"`
	LowestUsedPrice *float64      `json:"lowest_used_price"`
	Offers          []offerRecord `json:"offers"`
}

type offerRecord struct {
	Seller            string  `json:"seller"`
	SellerID          *string `json:"seller_id"`
	Price             float64 `json:"price"`
	Amazon            bool    `json:"amazon"`
	FulfilledByAmazon bool    `json:"fulfilled_by_amazon"`
	Used              bool    `json:"used"`
	DeliveryTime      *string `json:"delivery_time,omitempty"`
	DeliveryPrice     *string `json:"delivery_price,omitempty"`
}

// recordOffers files an offers answer once per fetched_at.
func recordOffers(ctx context.Context, db *store.Store, o offersDoc) error {
	if db == nil || o.ASIN == "" || o.FetchedAt == nil || *o.FetchedAt == "" {
		return nil
	}
	b, err := json.Marshal(o.Offers)
	if err != nil {
		return err
	}
	_, err = db.DB().ExecContext(ctx, `INSERT INTO as_offer_snapshots (asin, marketplace, fetched_at, currency, amazon_price, lowest_new_price, lowest_used_price, offers, recorded_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (asin, marketplace, fetched_at) DO NOTHING`,
		strings.ToUpper(o.ASIN), o.Marketplace, *o.FetchedAt, o.Currency, nullable(o.AmazonPrice), nullable(o.LowestNewPrice), nullable(o.LowestUsedPrice), string(b), time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

// offerSnapshots returns up to limit stored snapshots, newest first.
func offerSnapshots(ctx context.Context, db *store.Store, asin, market string, limit int) ([]offersDoc, error) {
	if db == nil {
		return nil, nil
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT fetched_at, currency, amazon_price, lowest_new_price, lowest_used_price, offers FROM as_offer_snapshots
		WHERE asin = ? AND marketplace = ? ORDER BY fetched_at DESC LIMIT ?`, strings.ToUpper(asin), market, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []offersDoc
	for rows.Next() {
		var o offersDoc
		var fetched, offers string
		var currency *string
		if err := rows.Scan(&fetched, &currency, &o.AmazonPrice, &o.LowestNewPrice, &o.LowestUsedPrice, &offers); err != nil {
			return nil, err
		}
		o.ASIN, o.Marketplace, o.FetchedAt = strings.ToUpper(asin), market, &fetched
		if currency != nil {
			o.Currency = *currency
		}
		if err := json.Unmarshal([]byte(offers), &o.Offers); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// productDoc is the subset of a watchlist product the commands use.
type productDoc struct {
	ProductID       string       `json:"product_id"`
	ASIN            string       `json:"asin"`
	Marketplace     string       `json:"marketplace"`
	Title           *string      `json:"title"`
	Currency        *string      `json:"currency"`
	Price           *float64     `json:"price"`
	FirstPrice      *float64     `json:"first_price"`
	LowestPrice     *float64     `json:"lowest_price"`
	HighestPrice    *float64     `json:"highest_price"`
	InStock         *bool        `json:"in_stock"`
	Seller          *string      `json:"seller"`
	Coupon          *string      `json:"coupon"`
	TargetPrice     *float64     `json:"target_price"`
	AlertOnDrop     bool         `json:"alert_on_drop"`
	AlertsPaused    bool         `json:"alerts_paused"`
	IntervalMinutes int          `json:"interval_minutes"`
	Status          string       `json:"status"`
	LastError       *string      `json:"last_error"`
	Checking        bool         `json:"checking"`
	LastCheckedAt   *string      `json:"last_checked_at"`
	CreatedAt       string       `json:"created_at"`
	History         []pricePoint `json:"history,omitempty"`
}

func (p productDoc) currency() string {
	if p.Currency != nil && *p.Currency != "" {
		return *p.Currency
	}
	return asMarketplaceCurrency[p.Marketplace]
}

func (p productDoc) title() string {
	if p.Title != nil {
		return *p.Title
	}
	return ""
}

func (p productDoc) paused() bool { return strings.EqualFold(p.Status, "paused") }

// recordProduct upserts a product answer and files its price points.
func recordProduct(ctx context.Context, db *store.Store, raw json.RawMessage) error {
	if db == nil {
		return nil
	}
	var p productDoc
	if err := json.Unmarshal(raw, &p); err != nil || p.ProductID == "" {
		return err
	}
	if err := db.ReplaceProduct(raw); err != nil {
		return err
	}
	pts := p.History
	// price may be an older successful read when the latest check failed or
	// is still running, so only a clean check becomes a point.
	clean := !p.Checking && (p.LastError == nil || *p.LastError == "")
	if len(pts) == 0 && clean && p.LastCheckedAt != nil && *p.LastCheckedAt != "" {
		pts = []pricePoint{{Price: p.Price, InStock: p.InStock, Seller: p.Seller, Coupon: p.Coupon, CheckedAt: *p.LastCheckedAt}}
	}
	return recordPricePoints(ctx, db, p.ASIN, p.Marketplace, p.currency(), pts)
}

// forgetProduct removes a deleted product from the local watchlist.
func forgetProduct(ctx context.Context, db *store.Store, id string) error {
	if db == nil || id == "" {
		return nil
	}
	if _, err := db.DB().ExecContext(ctx, `DELETE FROM "products" WHERE "id" = ?`, id); err != nil {
		return err
	}
	_, err := db.DB().ExecContext(ctx, `DELETE FROM resources WHERE resource_type = 'products' AND id = ?`, id)
	return err
}

// localProducts returns every product in the local watchlist (drain-first).
func localProducts(ctx context.Context, db *store.Store) ([]productDoc, error) {
	if db == nil {
		return nil, nil
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT data FROM "products"`)
	if err != nil {
		return nil, err
	}
	var raws []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return nil, err
		}
		raws = append(raws, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	out := make([]productDoc, 0, len(raws))
	for _, s := range raws {
		var p productDoc
		if json.Unmarshal([]byte(s), &p) == nil && p.ProductID != "" {
			p.History = nil
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

// ---------------------------------------------------------------------------
// Recording transport: every command that talks to Asin (typed endpoint
// commands, the hand-written ones and MCP tools) files its answers locally.

var asRoutePattern = regexp.MustCompile(`(/account|/search|/offers|/history|/products(?:/([^/]+)(/check)?)?)$`)

func init() {
	registerClientHook(func(c *client.Client) error {
		if c == nil || c.HTTPClient == nil || cliutil.IsVerifyEnv() || c.DryRun || localDataDisabled() {
			return nil
		}
		base := c.HTTPClient.Transport
		if base == nil {
			base = http.DefaultTransport
		}
		if _, already := base.(*asRecorder); already {
			return nil
		}
		c.HTTPClient.Transport = &asRecorder{base: base}
		return nil
	})
}

const maxRecordedBody = 16 << 20

type asRecorder struct{ base http.RoundTripper }

func (r *asRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := r.base.RoundTrip(req)
	if err != nil || resp == nil || resp.Body == nil || resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp, err
	}
	m := asRoutePattern.FindStringSubmatch(req.URL.Path)
	if m == nil {
		return resp, nil
	}
	body, rerr := io.ReadAll(io.LimitReader(resp.Body, maxRecordedBody+1))
	if rerr != nil {
		_ = resp.Body.Close()
		return nil, rerr
	}
	if len(body) > maxRecordedBody {
		// Too big to record: hand back the whole body untouched.
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(body), resp.Body), resp.Body}
		return resp, nil
	}
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	if !json.Valid(body) {
		return resp, nil
	}
	if rec := recordAnswer(req.Context(), req.Method, m, req.URL.Query(), body); rec != nil {
		fmt.Fprintf(os.Stderr, "warning: could not save the answer locally: %v\n", rec)
	}
	return resp, nil
}

// recordAnswer files one successful answer. m is asRoutePattern's match.
func recordAnswer(ctx context.Context, method string, m []string, q url.Values, body []byte) error {
	route, id, check := m[1], m[2], m[3]
	if route == "/account" || route == "/search" {
		return nil
	}
	db := asStore(ctx)
	if db == nil {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	switch {
	case route == "/history":
		var h struct {
			ASIN        string       `json:"asin"`
			Marketplace string       `json:"marketplace"`
			Currency    string       `json:"currency"`
			History     []pricePoint `json:"history"`
		}
		if err := json.Unmarshal(body, &h); err != nil {
			return nil
		}
		return recordPricePoints(ctx, db, h.ASIN, firstNonEmptyStr(h.Marketplace, q.Get("marketplace"), "com"), h.Currency, h.History)
	case route == "/offers":
		var o offersDoc
		if err := json.Unmarshal(body, &o); err != nil {
			return nil
		}
		return recordOffers(ctx, db, o)
	case strings.HasPrefix(route, "/products") && id == "":
		if method == http.MethodGet {
			var l struct {
				Products []json.RawMessage `json:"products"`
			}
			if err := json.Unmarshal(body, &l); err != nil {
				return nil
			}
			for _, p := range l.Products {
				if err := recordProduct(ctx, db, p); err != nil {
					return err
				}
			}
			return nil
		}
		return recordProduct(ctx, db, body)
	case id != "" && method == http.MethodDelete && check == "":
		return forgetProduct(ctx, db, id)
	case id != "":
		return recordProduct(ctx, db, body)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Credits

// checksPerMonth is how many scheduled checks an interval makes in 30 days.
func checksPerMonth(intervalMinutes int) float64 {
	if intervalMinutes <= 0 {
		intervalMinutes = 1440
	}
	return 30 * 24 * 60 / float64(intervalMinutes)
}

var asIntervals = []int{5, 30, 60, 360, 720, 1440}

func validInterval(m int) bool {
	for _, v := range asIntervals {
		if v == m {
			return true
		}
	}
	return false
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// ---------------------------------------------------------------------------
// Errors

// asinAPIError extracts Asin's {error:{code,message}} from a client error.
func asinAPIError(err error) (status int, code, message string) {
	var ae *client.APIError
	if !errors.As(err, &ae) {
		return 0, "", ""
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	raw := ae.RawBody
	if raw == "" {
		raw = ae.Body
	}
	_ = json.Unmarshal([]byte(raw), &body)
	return ae.StatusCode, body.Error.Code, body.Error.Message
}

// asinErrorHint turns Asin's error codes into exit codes and hints. It runs
// first in classifyAPIErrorOnly; nil means "use the generic mapping".
func asinErrorHint(err error) error {
	status, code, _ := asinAPIError(err)
	switch {
	case code == "api_limit":
		return rateLimitErr(fmt.Errorf("%w\nhint: the free plan's 200 API and MCP requests of the month are used up; they start again on the 1st (UTC)."+
			"\n      'asin-pp-cli account' is not counted and shows api_requests_reset_at; a plan or a credit pack lifts the limit", err))
	case code == "insufficient_credits":
		return apiErr(fmt.Errorf("%w\nhint: out of credits. 'asin-pp-cli budget' shows the balance and the watchlist's monthly burn;"+
			"\n      GET-only commands (verdict, history, offers get, drops) cost nothing", err))
	case code == "email_not_verified":
		return authErr(fmt.Errorf("%w\nhint: confirm the account's email address on asin.dev; until then it has no credits to read Amazon with", err))
	case code == "paid_option":
		return authErr(fmt.Errorf("%w\nhint: checks faster than daily need a plan or a credit pack (60 min with a pack or Starter, 30 with Pro, 5 with Business);"+
			"\n      use --interval-minutes 1440 or see 'asin-pp-cli account --select fastest_interval_minutes'", err))
	case code == "product_limit":
		return authErr(fmt.Errorf("%w\nhint: the plan's product limit is reached; 'asin-pp-cli account --select products,product_limit' shows it."+
			"\n      Stop tracking something with 'asin-pp-cli products delete <product-id>' or upgrade", err))
	case code == "paused_by_team":
		return authErr(fmt.Errorf("%w\nhint: the Asin team paused this product; only they can resume it (write to support)", err))
	case code == "rate_limited" || status == http.StatusTooManyRequests:
		return rateLimitErr(fmt.Errorf("%w\nhint: Asin allows 30 searches and 600 history or offers reads an hour, and a daily number of different products read;"+
			"\n      wait and retry, or answer from local data ('asin-pp-cli drops', 'asin-pp-cli products list --data-source local')", err))
	case code == "amazon_unavailable":
		return apiErr(fmt.Errorf("%w\nhint: Amazon could not be read right now; nothing was charged, retry in a moment", err))
	case code == "product_not_found":
		return notFoundErr(fmt.Errorf("%w\nhint: Amazon has no product for this ASIN on this marketplace (refunded); try another --marketplace", err))
	case code == "not_found":
		return notFoundErr(fmt.Errorf("%w\nhint: no tracked product with this id; 'asin-pp-cli products list --select products.product_id,products.asin' lists them", err))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Small helpers

func firstNonEmptyStr(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// workContext bounds the command by --timeout only when it was set.
func workContext(cmd *cobra.Command, flags *rootFlags) (context.Context, context.CancelFunc) {
	if flags.timeoutExplicit {
		return boundCtx(cmd.Context(), flags)
	}
	return context.WithCancel(cmd.Context())
}

// emitView prints v as JSON for machine callers and rows as an ordered table
// for humans; --csv prints the rows.
func emitView(cmd *cobra.Command, flags *rootFlags, v any, rows []map[string]any, cols []string, empty string) error {
	w := cmd.OutOrStdout()
	if flags.csv && flags.selectFields == "" && rows != nil {
		writeCSVRow(w, cols)
		for _, r := range rows {
			cells := make([]string, len(cols))
			for i, c := range cols {
				cells[i] = formatTabularCell(r[c])
			}
			writeCSVRow(w, cells)
		}
		return nil
	}
	if rows != nil && wantsHumanTable(w, flags) {
		if len(rows) == 0 {
			if empty != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), empty)
			}
			return nil
		}
		tw := newTabWriter(w)
		fmt.Fprintln(tw, strings.ToUpper(strings.Join(cols, "\t")))
		for _, r := range rows {
			cells := make([]string, len(cols))
			for i, c := range cols {
				cells[i] = truncate(terminalText(w, formatTabularCell(r[c])), 60)
			}
			fmt.Fprintln(tw, strings.Join(cells, "\t"))
		}
		return tw.Flush()
	}
	return printJSONFiltered(w, v, flags)
}

// fmtMoney renders a price with its currency for human text.
func fmtMoney(v *float64, currency string) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatFloat(*v, 'f', 2, 64) + " " + currency
}

func f64(v float64) *float64 { return &v }

// bulkStop says whether a failed call should end a bulk run: every later
// call would fail the same way (credits, quota, plan limit, auth, rate limit).
func bulkStop(err error) bool {
	st, code, _ := asinAPIError(err)
	if stopCodes[code] {
		return true
	}
	switch st {
	case 401, 402, 429:
		return true
	case 403:
		return code != "paused_by_team"
	}
	return false
}

// countStatus counts items with the given status.
func countStatus(statuses []string, want string) int {
	n := 0
	for _, s := range statuses {
		if s == want {
			n++
		}
	}
	return n
}

// timeUntilDays is the number of days from now until t (negative when past).
func timeUntilDays(t time.Time) float64 { return time.Until(t).Hours() / 24 }
