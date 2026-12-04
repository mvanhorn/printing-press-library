// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: El Corte Inglés supermarket shopping core (SSR search,
// resolver, cart/list writes, local ledger).

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/internal/client"
	"github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/internal/store"
)

const (
	eciAPI       = "/api/food-firefly"
	eciCLIName   = "elcorteingles-supermercado-pp-cli"
	eciOwnBrands = "el corte ingles|aliada|club del gourmet"
)

// eciProduct is a search-result (plp) product. Raw keeps the full payload:
// add-to-cart and add-product require it verbatim.
type eciProduct struct {
	ID          string          `json:"id"`
	Description string          `json:"description"`
	Brand       string          `json:"brand"`
	Price       float64         `json:"price"`
	SalePrice   float64         `json:"sale_price"`
	UnitPrice   float64         `json:"unit_price"`
	Unit        string          `json:"unit"`
	OnPromo     bool            `json:"on_promo"`
	SaleType    string          `json:"sale_type"`
	MinQty      float64         `json:"min_qty"`
	MaxQty      float64         `json:"max_qty"`
	StepQty     float64         `json:"step_qty"`
	PackUnits   float64         `json:"pack_units,omitempty"` // units added per cart step (e.g. 6-brik milk on .es)
	SalesRef    string          `json:"sales_reference"`
	URL         string          `json:"url"`
	Raw         json.RawMessage `json:"-"`
}

type plpProduct struct {
	PackingUnits float64 `json:"packingUnits"`
	ID           string  `json:"id"`
	Description  string  `json:"description"`
	Brand        struct {
		Name string `json:"name"`
	} `json:"brand"`
	PriceSpecification struct {
		Price                string `json:"price"`
		SalePrice            string `json:"salePrice"`
		MeasurementUnitPrice string `json:"measurementUnitPrice"`
		PumDescription       string `json:"pum_description"`
	} `json:"priceSpecification"`
	Preparation struct {
		SaleType          string  `json:"saleType"`
		MinQuantity       float64 `json:"minQuantity"`
		MaxQuantity       float64 `json:"maxQuantity"`
		IncrementQuantity float64 `json:"incrementQuantity"`
	} `json:"preparation"`
	SalesReference string `json:"sales_reference"`
	URL            string `json:"url"`
}

// parseEuro turns "1.234,56 €" or "0.90" into a float.
func parseEuro(s string) float64 {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "€"))
	if strings.Contains(s, ",") {
		s = strings.ReplaceAll(s, ".", "")
		s = strings.ReplaceAll(s, ",", ".")
	}
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

func toProduct(raw json.RawMessage) (eciProduct, bool) {
	var p plpProduct
	if err := json.Unmarshal(raw, &p); err != nil || p.ID == "" || strings.TrimSpace(p.Description) == "" {
		return eciProduct{}, false
	}
	price := parseEuro(p.PriceSpecification.Price)
	sale := parseEuro(p.PriceSpecification.SalePrice)
	if sale == 0 {
		sale = price
	}
	return eciProduct{
		ID: p.ID, Description: strings.TrimSpace(p.Description), Brand: p.Brand.Name,
		Price: price, SalePrice: sale, OnPromo: sale > 0 && sale < price,
		UnitPrice: parseEuro(p.PriceSpecification.MeasurementUnitPrice),
		Unit:      p.PriceSpecification.PumDescription, SaleType: p.Preparation.SaleType,
		MinQty: p.Preparation.MinQuantity, MaxQty: p.Preparation.MaxQuantity, StepQty: p.Preparation.IncrementQuantity,
		SalesRef: strings.TrimSpace(p.SalesReference), URL: p.URL, Raw: raw, PackUnits: p.PackingUnits,
	}, true
}

var moonshineRe = regexp.MustCompile(`__MOONSHINE_STATE__\s*=\s*`)

// extractPLP pulls viewData.plp.products from the SSR page state.
func extractPLP(html []byte) ([]eciProduct, error) {
	loc := moonshineRe.FindIndex(html)
	if loc == nil {
		if strings.Contains(string(html), "bm-verify") {
			return nil, authErr(fmt.Errorf("blocked by the site's bot check; open the supermarket site in Chrome, then run 'auth login --chrome' to refresh cookies"))
		}
		return nil, fmt.Errorf("page has no product state (site layout changed?)")
	}
	var state struct {
		ViewData struct {
			PLP struct {
				Products []json.RawMessage `json:"products"`
			} `json:"plp"`
		} `json:"viewData"`
	}
	dec := json.NewDecoder(strings.NewReader(string(html[loc[1]:])))
	if err := dec.Decode(&state); err != nil {
		return nil, fmt.Errorf("parsing page state: %w", err)
	}
	out := make([]eciProduct, 0, len(state.ViewData.PLP.Products))
	for _, raw := range state.ViewData.PLP.Products {
		if p, ok := toProduct(raw); ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func eciGetHTML(ctx context.Context, c *client.Client, path string, params map[string]string) ([]byte, error) {
	data, err := c.GetWithHeaders(ctx, path, params, map[string]string{client.HTMLResponseHeader: "true"})
	if err != nil {
		return nil, err
	}
	// The client may wrap non-JSON bodies as a JSON string.
	var s string
	if json.Unmarshal(data, &s) == nil {
		return []byte(s), nil
	}
	return data, nil
}

func eciSearch(ctx context.Context, c *client.Client, query string, page int) ([]eciProduct, error) {
	site := eciSiteOf(c)
	path := "/supermercado/" + site.Search
	if site.Country == "es" {
		path += "/" // .es canonical search URL has the slash; .pt bot-checks it
	}
	if page > 1 {
		path = fmt.Sprintf("/supermercado/%d/%s/", page, site.Search)
	}
	html, err := eciGetHTML(ctx, c, path, map[string]string{"question": query, "catalog": "supermercado", "stype": "text_box"})
	if err != nil {
		return nil, err
	}
	return extractPLP(html)
}

func eciBrowse(ctx context.Context, c *client.Client, category string, page int) ([]eciProduct, error) {
	category = strings.Trim(strings.TrimPrefix(strings.TrimPrefix(category, eciSiteOf(c).Origin), "/supermercado"), "/")
	path := "/supermercado/" + category + "/"
	if page > 1 {
		path += strconv.Itoa(page) + "/"
	}
	html, err := eciGetHTML(ctx, c, path, nil)
	if err != nil {
		return nil, err
	}
	return extractPLP(html)
}

// eciErr classifies API failures: 401/403 mean a missing or expired session
// (or the site's bot check), which 'auth login --chrome' fixes.
func eciErr(err error) error {
	if err == nil {
		return nil
	}
	var ce *cliError
	if errors.As(err, &ce) {
		return err
	}
	msg := err.Error()
	if strings.Contains(msg, "HTTP 401") || strings.Contains(msg, "HTTP 403") {
		return authErr(fmt.Errorf("%w\nhint: not logged in, session expired, or blocked by the bot check; log in to the supermarket site in Chrome, then run '%s auth login --chrome'", err, eciCLIName))
	}
	return apiErr(err)
}

// ---- text normalisation and quantity parsing ----

func fold(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, _ := transform.String(t, strings.ToLower(s))
	return out
}

func tokens(s string) []string {
	return strings.FieldsFunc(fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// stem folds common Portuguese plural endings so "naturais" matches "natural".
func stem(t string) string {
	switch {
	case len(t) <= 3:
		return t
	case strings.HasSuffix(t, "oes"), strings.HasSuffix(t, "aes"):
		return t[:len(t)-3] + "ao"
	case strings.HasSuffix(t, "ais"):
		return t[:len(t)-3] + "al"
	case strings.HasSuffix(t, "eis"):
		return t[:len(t)-3] + "el"
	case strings.HasSuffix(t, "ois"):
		return t[:len(t)-3] + "ol"
	case strings.HasSuffix(t, "ns"):
		return t[:len(t)-2] + "m"
	case strings.HasSuffix(t, "ces"): // es: nueces -> nuez
		return t[:len(t)-3] + "z"
	case strings.HasSuffix(t, "nes"), strings.HasSuffix(t, "les"): // es: limones -> limon, cereales -> cereal
		return t[:len(t)-2]
	case strings.HasSuffix(t, "res"), strings.HasSuffix(t, "zes"), strings.HasSuffix(t, "ses"):
		return t[:len(t)-2]
	case strings.HasSuffix(t, "s"):
		return t[:len(t)-1]
	}
	return t
}

func stems(s string) []string {
	ts := tokens(s)
	for i, t := range ts {
		ts[i] = stem(t)
	}
	return ts
}

// itemRequest is one parsed shopping-list line, e.g. "2 kg laranjas".
type itemRequest struct {
	Text  string  `json:"text"`
	Query string  `json:"query"`
	Qty   float64 `json:"qty"`
	Unit  string  `json:"unit,omitempty"` // "kg", "g" or "" (units)
}

var qtyRe = regexp.MustCompile(`(?i)^\s*(\d+(?:[.,]\d+)?)\s*(kg|kgs|quilos?|g|gr|gramas?|x|un|uni|unid|unidades?)?\.?\s+(.+)$`)

func parseItem(line string) itemRequest {
	line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*•"))
	r := itemRequest{Text: line, Query: line, Qty: 1}
	if m := qtyRe.FindStringSubmatch(line); m != nil {
		q, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
		if q > 0 {
			r.Qty = q
			r.Query = strings.TrimSpace(m[3])
			switch u := strings.ToLower(m[2]); {
			case strings.HasPrefix(u, "k"), strings.HasPrefix(u, "q"):
				r.Unit = "kg"
			case strings.HasPrefix(u, "g"):
				r.Unit = "g"
			}
		}
	}
	r.Query = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(r.Query, "de "), "of "))
	return r
}

// splitLines accepts newline-, semicolon- or literal "\n"-separated items.
func splitLines(args []string) []string {
	joined := strings.ReplaceAll(strings.Join(args, "\n"), `\n`, "\n")
	var out []string
	for _, l := range strings.FieldsFunc(joined, func(r rune) bool { return r == '\n' || r == ';' }) {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

var pieceRe = regexp.MustCompile(`(?i)(?:peso aproximado|unidade).*?(\d+(?:[.,]\d+)?)\s*(kg|g)\b`)

var (
	countRe  = regexp.MustCompile(`(?i)\b(\d+)\s*(?:unidades|unidade|unid|uds?|un\b|x\s*\d)`)
	packNRe  = regexp.MustCompile(`(?i)\bpack\s*(\d+)\b`)
	packWtRe = regexp.MustCompile(`(?i)\b(\d+(?:[.,]\d+)?)\s*(kg|g)\b`)
)

// packCount is the item count a package holds per its description
// ("estuche 12 unidades" -> 12), or 0.
func packCount(desc string) float64 {
	m := countRe.FindStringSubmatch(desc)
	if m == nil {
		m = packNRe.FindStringSubmatch(desc)
	}
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	return v
}

// packGrams is a unit-sold package's weight per its description
// ("malla 3 kg" -> 3000), or 0.
func packGrams(desc string) float64 {
	m := packWtRe.FindStringSubmatch(desc)
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	if strings.EqualFold(m[2], "kg") {
		v *= 1000
	}
	return v
}

func pieceGrams(desc string) float64 {
	m := pieceRe.FindStringSubmatch(desc)
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	if strings.EqualFold(m[2], "kg") {
		v *= 1000
	}
	return v
}

// normalizeQty converts a request into the quantity the cart API expects for p,
// snapping to the product's min/step/max rules.
func normalizeQty(req itemRequest, p eciProduct) (float64, string) {
	q := req.Qty
	weight := strings.Contains(p.SaleType, "WEIGHT") || p.StepQty > 0 && p.StepQty < 1
	note := ""
	if weight {
		switch req.Unit {
		case "g":
			q = q / 1000
		case "":
			if q >= 1 && p.MinQty > 0 && p.MinQty < 1 {
				note = "weight-sold item; quantity read as kg"
			}
		}
	} else if req.Unit != "" {
		// Produce sold per piece with an approximate weight ("... por unidade 250 g").
		if g := pieceGrams(p.Description); g > 0 {
			grams := q
			if req.Unit == "kg" {
				grams = q * 1000
			}
			q = math.Ceil(grams / g)
			note = fmt.Sprintf("sold per piece (~%g g); %g pieces", g, q)
		} else if pg := packGrams(p.Description); pg > 0 {
			grams := q
			if req.Unit == "kg" {
				grams = q * 1000
			}
			q = math.Max(1, math.Ceil(grams/pg-1e-9))
			note = fmt.Sprintf("sold in packs of %g g; %g pack(s)", pg, q)
		} else {
			note = "sold per unit; weight ignored, using 1"
			q = 1
		}
	} else if p.PackUnits > 1 {
		// One cart step adds a whole pack; a bare count means items.
		packs := math.Max(1, math.Ceil(q/p.PackUnits-1e-9))
		note = fmt.Sprintf("sold in packs of %g; %g pack(s) = %g units", p.PackUnits, packs, packs*p.PackUnits)
		q = packs
	} else if n := packCount(p.Description); n > 1 && q > 1 {
		// "6 huevos" against a 12-egg box means one box, not six.
		boxes := math.Ceil(q/n - 1e-9)
		note = fmt.Sprintf("package holds %g; %g package(s) for %g", n, boxes, q)
		q = boxes
	}
	sq, snote := snapQty(q, p)
	if snote != "" {
		note = snote
	}
	return sq, note
}

// cartUnitsToSteps converts a cart line's quantity (cart lines report units:
// a 6-pack of milk reads 6) into cart steps for product p. No free-text
// heuristics: the units are exact.
func cartUnitsToSteps(units float64, p eciProduct) (float64, string) {
	q, note := units, ""
	if p.PackUnits > 1 {
		q = math.Max(1, math.Ceil(units/p.PackUnits-1e-9))
		note = fmt.Sprintf("%g units -> %g pack(s) of %g", units, q, p.PackUnits)
	}
	sq, snote := snapQty(q, p)
	if snote != "" {
		note = snote
	}
	return sq, note
}

// snapQty fits a cart-step quantity (packs, boxes, kg) to the product's
// minimum, increment and maximum. Quantities already in cart steps (ledger
// history, list items, cart lines) go through this, never normalizeQty, so
// pack conversion is not applied twice.
func snapQty(q float64, p eciProduct) (float64, string) {
	note := ""
	step := p.StepQty
	if step <= 0 {
		step = 1
	}
	if p.MinQty > 0 && q < p.MinQty {
		q, note = p.MinQty, "raised to minimum quantity"
	}
	snapped := math.Round(q/step) * step
	if snapped < step {
		snapped = step
	}
	if math.Abs(snapped-q) > 1e-9 {
		note = "rounded to sale increment"
	}
	q = math.Round(snapped*1000) / 1000
	if p.MaxQty > 0 && q > p.MaxQty {
		q, note = p.MaxQty, "capped at maximum quantity"
	}
	return q, note
}

// ---- resolver ----

type matchCandidate struct {
	Product eciProduct `json:"product"`
	Score   float64    `json:"score"`
	Reasons []string   `json:"reasons"`
}

type matchResult struct {
	Line       string           `json:"line"`
	Query      string           `json:"query"`
	Status     string           `json:"status"` // matched | ambiguous | unmatched
	Qty        float64          `json:"qty"`
	QtyNote    string           `json:"qty_note,omitempty"`
	Outcome    string           `json:"outcome,omitempty"` // writes: added | would add | skipped | failed
	Error      string           `json:"error,omitempty"`
	Best       *eciProduct      `json:"best,omitempty"`
	Candidates []matchCandidate `json:"candidates"`
}

// rankProducts scores candidates for a query. history maps product id to
// how many times the user added it (local ledger).
// eciPackWords are packaging and size words (pt, es) that do not make a product
// more specific than the request. Stemmed form.
var eciPackWords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields("embalagem garrafa lata frasco pack brik malla estuche unidade unidades unidad uds caixa caja bolsa saco botella tarrina vaso peso aproximado por familiar") {
		m[stem(w)] = true
	}
	return m
}()

func rankProducts(query string, products []eciProduct, history map[string]int) []matchCandidate {
	qt := stems(query)
	out := make([]matchCandidate, 0, len(products))
	for i, p := range products {
		desc := stems(p.Description)
		name := append(desc, stems(p.Brand)...)
		set := map[string]bool{}
		for _, t := range name {
			set[t] = true
		}
		hit := 0
		for _, t := range qt {
			if set[t] {
				hit++
				continue
			}
			for n := range set { // plural/singular and prefix tolerance
				if len(t) >= 4 && (strings.HasPrefix(n, t) || strings.HasPrefix(t, n) && len(n) >= 4) {
					hit++
					break
				}
			}
		}
		var reasons []string
		score := 0.0
		if len(qt) > 0 {
			score = 6 * float64(hit) / float64(len(qt))
			reasons = append(reasons, fmt.Sprintf("%d/%d words match", hit, len(qt)))
		}
		// The product type leads ECI descriptions ("Azeite Virgem..." vs "Atum em Azeite").
		if len(qt) > 0 && len(desc) > 0 && desc[0] == qt[0] {
			score += 2
			reasons = append(reasons, "product type matches")
		}
		// Unrequested descriptive words ("Grego", "sem lactose") mean a more
		// specific product than asked for; packaging words and sizes don't count.
		if len(qt) > 0 {
			want := map[string]bool{}
			for _, t := range qt {
				want[t] = true
			}
			extra := 0
			for _, t := range stems(strings.SplitN(p.Description, " - ", 2)[0]) {
				if len(t) > 2 && !want[t] && !eciPackWords[t] && strings.Trim(t, "0123456789.,") != "" {
					extra++
				}
			}
			if extra > 0 {
				score -= math.Min(0.4*float64(extra), 1.2)
			}
		}
		score += 1.5 * (1 - float64(i)/float64(max(len(products), 1))) // site relevance order
		if n := history[p.ID]; n > 0 {
			score += 2 + math.Min(float64(n), 5)*0.3
			reasons = append(reasons, fmt.Sprintf("bought before (%dx)", n))
		}
		if p.OnPromo {
			score += 0.3
			reasons = append(reasons, "on promotion")
		}
		out = append(out, matchCandidate{Product: p, Score: math.Round(score*100) / 100, Reasons: reasons})
	}
	// Among equally good matches prefer the lower price per unit.
	// Bucket scores to 0.5 so near-equal matches compare by unit price; the
	// bucketed key keeps the comparator transitive.
	// Sort key (bucket desc, unit price asc, score desc); unit price only counts
	// in the top candidate's unit so the key is a total order.
	bucket := func(s float64) float64 { return math.Floor(s * 2) }
	refUnit := ""
	best := -1.0
	for _, c := range out {
		if c.Score > best {
			best, refUnit = c.Score, c.Product.Unit
		}
	}
	priceKey := func(p eciProduct) float64 {
		if p.UnitPrice > 0 && p.Unit == refUnit {
			return p.UnitPrice
		}
		return math.Inf(1)
	}
	sort.SliceStable(out, func(a, b int) bool {
		if ba, bb := bucket(out[a].Score), bucket(out[b].Score); ba != bb {
			return ba > bb
		}
		if pa, pb := priceKey(out[a].Product), priceKey(out[b].Product); pa != pb {
			return pa < pb
		}
		return out[a].Score > out[b].Score
	})
	return out
}

func classify(c []matchCandidate) string {
	if len(c) == 0 || c[0].Score < 3 {
		return "unmatched"
	}
	// Close call between different product types ("laranja" vs "sumo de laranja");
	// different brands of the same type are a preference, not ambiguity.
	if len(c) > 1 && c[0].Score-c[1].Score < 1 {
		a, b := stems(c[0].Product.Description), stems(c[1].Product.Description)
		if len(a) == 0 || len(b) == 0 || a[0] != b[0] {
			return "ambiguous"
		}
	}
	return "matched"
}

func resolveLine(ctx context.Context, c *client.Client, line string, history map[string]int, limit int) (matchResult, []eciProduct, error) {
	req := parseItem(line)
	res := matchResult{Line: line, Query: req.Query, Qty: req.Qty, Candidates: []matchCandidate{}}
	products, err := eciSearch(ctx, c, req.Query, 1)
	if err != nil {
		return res, nil, err
	}
	if limit < 1 {
		limit = 1
	}
	ranked := rankProducts(req.Query, products, history)
	res.Status = classify(ranked)
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	res.Candidates = ranked
	if res.Status != "unmatched" {
		best := ranked[0].Product
		res.Best = &best
		res.Qty, res.QtyNote = normalizeQty(req, best)
	}
	return res, products, nil
}

// ---- API writes ----

func withQty(raw json.RawMessage, qty float64, extra map[string]any) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if qty > 0 {
		m["quantity"] = qty
	}
	for k, v := range extra {
		m[k] = v
	}
	return m, nil
}

func eciAddToCart(ctx context.Context, c *client.Client, p eciProduct, qty float64) error {
	body, err := withQty(p.Raw, qty, nil)
	if err != nil {
		return err
	}
	_, _, err = c.Post(ctx, eciAPI+"/add-to-cart/", map[string]any{"product": body})
	return err
}

func eciUpdateCart(ctx context.Context, c *client.Client, p eciProduct, lineID string, qty float64) error {
	body, err := withQty(p.Raw, qty, map[string]any{"identifier": lineID})
	if err != nil {
		return err
	}
	_, _, err = c.Patch(ctx, eciAPI+"/update-from-cart/", map[string]any{"product": body, "loyaltyPromotionId": ""})
	return err
}

func eciDeleteCartLine(ctx context.Context, c *client.Client, lineID string) error {
	// Line ids are positional and renumber after a delete: a replayed request
	// after a lost response would remove the next product.
	_, _, err := c.DeleteWithBodyAndHeaders(ctx, eciAPI+"/delete-from-cart/", map[string]any{"productId": lineID, "loyaltyPromotionId": ""},
		map[string]string{client.ReplaySafeHeader: "false"})
	return err
}

func eciAddToList(ctx context.Context, c *client.Client, p eciProduct, listID string, qty float64) error {
	body, err := withQty(p.Raw, qty, nil)
	if err != nil {
		return err
	}
	_, _, err = c.Post(ctx, eciAPI+"/add-product", map[string]any{"product": body, "favoritesListsIds": []string{listID}})
	return err
}

func eciRemoveFromList(ctx context.Context, c *client.Client, listID, itemID string) error {
	_, _, err := c.DeleteWithBody(ctx, eciAPI+"/delete-favorite-product", map[string]any{"product": itemID, "favoritesListsIds": listID})
	return err
}

// ---- reads ----

type cartLine struct {
	LineID      string  `json:"line_id"`
	ProductID   string  `json:"product_id"`
	Description string  `json:"description"`
	Brand       string  `json:"brand"`
	Qty         float64 `json:"qty"`
	Price       float64 `json:"line_price"`
	SalePrice   float64 `json:"line_sale_price"`
	UnitPrice   float64 `json:"unit_price"`
	Unit        string  `json:"unit"`
	Total       float64 `json:"total"`
	SalesRef    string  `json:"sales_reference"`
	Category    string  `json:"category"`
	SaleType    string  `json:"sale_type"`
}

type cartView struct {
	ID       string     `json:"cart_id"`
	Lines    []cartLine `json:"lines"`
	Subtotal float64    `json:"subtotal"`
	Total    float64    `json:"total"`
}

func eciGetCart(ctx context.Context, c *client.Client) (cartView, error) {
	data, err := c.GetNoCache(ctx, eciAPI+"/get-cart/", nil)
	if err != nil {
		return cartView{}, err
	}
	return parseCart(data)
}

func parseCart(data json.RawMessage) (cartView, error) {
	var raw struct {
		Identifier string `json:"identifier"`
		Error      string `json:"error"`
		PriceSpec  struct {
			Subtotal string `json:"subtotal_amount"`
			Total    string `json:"total_amount"`
		} `json:"price_specification"`
		Products []struct {
			Identifier    string `json:"identifier"`
			SalesRef      string `json:"sales_reference"`
			OrderQuantity struct {
				Value json.Number `json:"value"`
			} `json:"order_quantity"`
			Offer struct {
				ItemOffered struct {
					IsVariantOf struct {
						Brand struct {
							Name string `json:"name"`
						} `json:"brand"`
						Description string `json:"description"`
						ProductID   string `json:"product_id"`
					} `json:"is_variant_of"`
				} `json:"item_offered"`
			} `json:"offer"`
			PriceSpecification struct {
				Price     string `json:"price"`
				SalePrice string `json:"salePrice"`
				MUP       string `json:"measurementUnitPrice"`
				Pum       string `json:"pum_description"`
			} `json:"priceSpecification"`
			PS struct {
				Total string `json:"total_amount"`
			} `json:"price_specification"`
			Product struct {
				Group struct {
					Name string `json:"name"`
				} `json:"group_category"`
				SaleType string `json:"sale_type"`
			} `json:"product"`
		} `json:"products"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return cartView{}, fmt.Errorf("parsing cart: %w", err)
	}
	v := cartView{ID: raw.Identifier, Lines: make([]cartLine, 0, len(raw.Products)),
		Subtotal: parseEuro(raw.PriceSpec.Subtotal), Total: parseEuro(raw.PriceSpec.Total)}
	for _, p := range raw.Products {
		q, _ := p.OrderQuantity.Value.Float64()
		iv := p.Offer.ItemOffered.IsVariantOf
		v.Lines = append(v.Lines, cartLine{
			LineID: p.Identifier, ProductID: iv.ProductID, Description: strings.TrimSpace(iv.Description), Brand: iv.Brand.Name,
			Qty: q, Price: parseEuro(p.PriceSpecification.Price), SalePrice: parseEuro(p.PriceSpecification.SalePrice),
			UnitPrice: parseEuro(p.PriceSpecification.MUP), Unit: p.PriceSpecification.Pum, Total: parseEuro(p.PS.Total),
			SalesRef: strings.TrimSpace(p.SalesRef), Category: p.Product.Group.Name, SaleType: p.Product.SaleType,
		})
	}
	return v, nil
}

type eciList struct {
	ID        string `json:"identifier"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default_list"`
	Count     int    `json:"num_products"`
}

func eciGetLists(ctx context.Context, c *client.Client) ([]eciList, error) {
	data, err := c.GetNoCache(ctx, eciAPI+"/get-lists/"+eciSiteOf(c).Scope, nil)
	if err != nil {
		return nil, err
	}
	var ls []eciList
	if err := json.Unmarshal(data, &ls); err != nil {
		return nil, fmt.Errorf("parsing lists: %w", err)
	}
	return ls, nil
}

// resolveList accepts a list id, an exact/fuzzy name, or "" for the default list.
func resolveList(ctx context.Context, c *client.Client, ref string) (eciList, error) {
	ls, err := eciGetLists(ctx, c)
	if err != nil {
		return eciList{}, err
	}
	r := fold(strings.TrimSpace(ref))
	for _, l := range ls {
		if (r == "" || r == "default") && l.IsDefault || l.ID == ref || fold(l.Name) == r {
			return l, nil
		}
	}
	for _, l := range ls {
		if r != "" && strings.Contains(fold(l.Name), r) {
			return l, nil
		}
	}
	names := make([]string, 0, len(ls))
	for _, l := range ls {
		names = append(names, l.Name)
	}
	return eciList{}, notFoundErr(fmt.Errorf("no list matches %q (lists: %s)", ref, strings.Join(names, ", ")))
}

type listItem struct {
	ItemID    string  `json:"item_id"`
	SalesRef  string  `json:"sales_reference"`
	Name      string  `json:"name"`
	Category  string  `json:"category"`
	Qty       float64 `json:"qty"`
	Price     float64 `json:"price"`
	UnitPrice string  `json:"unit_price"`
	Available bool    `json:"available"`
	OutOfStck bool    `json:"out_of_stock"`
	URL       string  `json:"url"`
}

func eciGetListItems(ctx context.Context, c *client.Client, listID string) ([]listItem, json.RawMessage, error) {
	data, err := c.GetNoCache(ctx, eciAPI+"/get-list/"+listID+"/"+eciSiteOf(c).Scope, nil)
	if err != nil {
		return nil, nil, err
	}
	var raw struct {
		Categories []struct {
			Name     string `json:"name"`
			Products []struct {
				Identifier  string  `json:"identifier"`
				Description string  `json:"description"`
				Price       string  `json:"price"`
				MeasurePr   string  `json:"measurePrice"`
				MeasureType string  `json:"measureType"`
				Quantity    float64 `json:"quantity"`
				IsAvailable bool    `json:"is_available"`
				OutOfStock  bool    `json:"out_of_stock"`
				URL         string  `json:"url"`
				Offer       struct {
					Identifier string `json:"identifier"`
				} `json:"offer"`
			} `json:"products"`
		} `json:"categories"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, nil, fmt.Errorf("parsing list: %w", err)
	}
	items := make([]listItem, 0)
	for _, cat := range raw.Categories {
		for _, p := range cat.Products {
			items = append(items, listItem{ItemID: p.Identifier, SalesRef: strings.TrimSpace(p.Offer.Identifier),
				Name: strings.TrimSpace(p.Description), Category: cat.Name, Qty: p.Quantity, Price: parseEuro(p.Price),
				UnitPrice: strings.TrimSpace(p.MeasurePr + " / " + p.MeasureType), Available: p.IsAvailable, OutOfStck: p.OutOfStock, URL: p.URL})
		}
	}
	return items, data, nil
}

// ---- local ledger (cart/list writes + price snapshots) ----

func openLedger(ctx context.Context) (*store.Store, error) {
	return store.OpenWithContext(ctx, defaultDBPath(eciCLIName))
}

// recordProducts upserts the latest payload and appends a price snapshot
// (at most one per product per day).
func recordProducts(db *store.Store, ps []eciProduct) {
	if db == nil {
		return
	}
	now := time.Now().UTC()
	day := now.Format("2006-01-02")
	for _, p := range ps {
		_, _ = db.DB().Exec(`INSERT INTO eci_products(id,sales_ref,description,brand,price,sale_price,unit_price,unit,payload,seen_at) VALUES(?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET sales_ref=excluded.sales_ref,description=excluded.description,brand=excluded.brand,price=excluded.price,sale_price=excluded.sale_price,unit_price=excluded.unit_price,unit=excluded.unit,payload=excluded.payload,seen_at=excluded.seen_at`,
			p.ID, p.SalesRef, p.Description, p.Brand, p.Price, p.SalePrice, p.UnitPrice, p.Unit, string(p.Raw), now.Format(time.RFC3339))
		_, _ = db.DB().Exec(`INSERT INTO eci_price_snapshots(product_id,price,sale_price,seen_at) SELECT ?,?,?,? WHERE NOT EXISTS
			(SELECT 1 FROM eci_price_snapshots WHERE product_id=? AND substr(seen_at,1,10)=?)`, p.ID, p.Price, p.SalePrice, now.Format(time.RFC3339), p.ID, day)
	}
}

func recordEvent(db *store.Store, p eciProduct, qty float64, target string) {
	if db == nil {
		return
	}
	recordProducts(db, []eciProduct{p})
	_, _ = db.DB().Exec(`INSERT INTO eci_events(product_id,description,qty,target,at) VALUES(?,?,?,?,?)`,
		p.ID, p.Description, qty, target, time.Now().UTC().Format(time.RFC3339))
}

func purchaseHistory(db *store.Store) map[string]int {
	h := map[string]int{}
	if db == nil {
		return h
	}
	rows, err := db.DB().Query(`SELECT product_id, COUNT(*) FROM eci_events GROUP BY product_id`)
	if err != nil {
		return h
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if rows.Scan(&id, &n) == nil {
			h[id] = n
		}
	}
	return h
}

// storedProduct returns the last plp payload seen for a product id or sales reference.
func storedProduct(db *store.Store, idOrRef string) (eciProduct, bool) {
	if db == nil || strings.TrimSpace(idOrRef) == "" {
		return eciProduct{}, false
	}
	var payload string
	err := db.DB().QueryRow(`SELECT payload FROM eci_products WHERE id=? OR sales_ref=? LIMIT 1`, idOrRef, strings.TrimSpace(idOrRef)).Scan(&payload)
	if err != nil {
		return eciProduct{}, false
	}
	return toProduct(json.RawMessage(payload))
}

// findProduct resolves a product id (B0520...) or sales reference to a full plp
// payload, from the ledger first, then by searching its description.
func findProduct(ctx context.Context, c *client.Client, db *store.Store, idOrRef, hint string) (eciProduct, error) {
	if strings.TrimSpace(idOrRef) == "" {
		return eciProduct{}, notFoundErr(fmt.Errorf("product has no id or sales reference"))
	}
	if p, ok := storedProduct(db, idOrRef); ok {
		return p, nil
	}
	q := hint
	if q == "" {
		q = strings.TrimPrefix(idOrRef, "B")
	}
	ps, err := eciSearch(ctx, c, q, 1)
	if err != nil {
		return eciProduct{}, err
	}
	recordProducts(db, ps)
	ref := strings.TrimSpace(idOrRef)
	for _, p := range ps {
		if p.ID == ref || p.SalesRef == ref || "B"+p.SalesRef == ref {
			return p, nil
		}
	}
	return eciProduct{}, notFoundErr(fmt.Errorf("product %q not found; use 'products search' to get a product id", idOrRef))
}

func looksLikeProductID(s string) bool {
	return regexp.MustCompile(`^B?\d{12,}$`).MatchString(strings.TrimSpace(s))
}
