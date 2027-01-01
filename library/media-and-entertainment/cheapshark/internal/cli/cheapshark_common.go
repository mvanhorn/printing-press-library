// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the CheapShark novel commands.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/cheapshark/internal/client"
)

func init() {
	if v := strings.TrimSpace(version); v != "" && v != "0.0.0-dev" {
		client.UserAgent = "cheapshark-pp-cli/" + v
	}
}

const cheapsharkRedirectBase = "https://www.cheapshark.com/redirect?dealID="

// dealLink builds the CheapShark redirect link the API terms require when
// sending users to a deal. dealID may be encoded or decoded.
func dealLink(dealID string) string {
	if dealID == "" {
		return ""
	}
	return cheapsharkRedirectBase + url.QueryEscape(client.UnescapeDealID(dealID))
}

// csStore is one row of GET /stores.
type csStore struct {
	StoreID   string `json:"storeID"`
	StoreName string `json:"storeName"`
	IsActive  int    `json:"isActive"`
}

type storeDirectory struct {
	byID   map[string]csStore
	stores []csStore
}

func (d *storeDirectory) name(id string) string {
	if d == nil {
		return id
	}
	if s, ok := d.byID[id]; ok {
		return s.StoreName
	}
	return id
}

// storeAliases maps common shorthand to the canonical CheapShark store name.
var storeAliases = map[string]string{
	"gmg":            "greenmangaming",
	"greenman":       "greenmangaming",
	"epic":           "epicgamesstore",
	"egs":            "epicgamesstore",
	"humble":         "humblestore",
	"humblebundle":   "humblestore",
	"ubisoft":        "uplay",
	"ubisoftstore":   "uplay",
	"bundlestars":    "fanatical",
	"goodoldgames":   "gog",
	"gogcom":         "gog",
	"valve":          "steam",
	"origin":         "origin",
	"ea":             "origin",
	"blizzard":       "blizzardshop",
	"razer":          "razergamestore",
	"indiegamestand": "indiegamestand",
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func normStoreKey(s string) string {
	return nonAlnum.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "")
}

// resolve maps a comma-separated list of store names, aliases, prefixes, or
// numeric IDs to a comma-separated list of CheapShark store IDs.
func (d *storeDirectory) resolve(spec string) (string, error) {
	var ids []string
	seen := map[string]bool{}
	for _, raw := range strings.Split(spec, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		id, err := d.resolveOne(raw)
		if err != nil {
			return "", err
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("--store needs at least one store name or ID")
	}
	return strings.Join(ids, ","), nil
}

func (d *storeDirectory) resolveOne(raw string) (string, error) {
	if _, err := strconv.Atoi(raw); err == nil {
		if _, ok := d.byID[raw]; ok || len(d.byID) == 0 {
			return raw, nil
		}
		return "", fmt.Errorf("unknown store ID %q (run 'stores list' to see IDs)", raw)
	}
	key := normStoreKey(raw)
	if alias, ok := storeAliases[key]; ok {
		key = alias
	}
	for _, s := range d.stores {
		if normStoreKey(s.StoreName) == key {
			return s.StoreID, nil
		}
	}
	var matches []csStore
	for _, s := range d.stores {
		if strings.HasPrefix(normStoreKey(s.StoreName), key) {
			matches = append(matches, s)
		}
	}
	if len(matches) == 1 {
		return matches[0].StoreID, nil
	}
	if len(matches) > 1 {
		names := make([]string, 0, len(matches))
		for _, m := range matches {
			names = append(names, m.StoreName)
		}
		return "", fmt.Errorf("store %q is ambiguous: %s", raw, strings.Join(names, ", "))
	}
	return "", fmt.Errorf("unknown store %q (run 'stores list' to see store names)", raw)
}

// loadStoreDirectory fetches GET /stores (served from the client's short
// response cache when fresh). Store metadata is static, unlike deal prices.
func loadStoreDirectory(ctx context.Context, c *client.Client) (*storeDirectory, error) {
	data, err := c.Get(ctx, "/stores", nil)
	if err != nil {
		return nil, err
	}
	var stores []csStore
	if err := json.Unmarshal(data, &stores); err != nil {
		return nil, fmt.Errorf("parsing stores: %w", err)
	}
	d := &storeDirectory{byID: map[string]csStore{}, stores: stores}
	for _, s := range stores {
		d.byID[s.StoreID] = s
	}
	return d, nil
}

// csGameSearchHit is one row of GET /games?title=.
type csGameSearchHit struct {
	GameID         string `json:"gameID"`
	SteamAppID     string `json:"steamAppID"`
	Cheapest       string `json:"cheapest"`
	CheapestDealID string `json:"cheapestDealID"`
	External       string `json:"external"`
}

// csGameDetail is GET /games?id= (and each value of GET /games?ids=).
type csGameDetail struct {
	Info struct {
		Title      string  `json:"title"`
		SteamAppID *string `json:"steamAppID"`
	} `json:"info"`
	CheapestPriceEver struct {
		Price string `json:"price"`
		Date  int64  `json:"date"`
	} `json:"cheapestPriceEver"`
	Deals []struct {
		StoreID     string `json:"storeID"`
		DealID      string `json:"dealID"`
		Price       string `json:"price"`
		RetailPrice string `json:"retailPrice"`
		Savings     string `json:"savings"`
	} `json:"deals"`
}

func parsePrice(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

func round2(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return math.Round(f*100) / 100
}

// pctAboveLow is pctAbove for JSON output. It returns nil when there is no
// recorded low, and nil plus previouslyFree=true when the all-time low was $0
// but the game now costs money, so a percentage would be meaningless.
func pctAboveLow(price, low float64) (pct *float64, previouslyFree bool) {
	if math.IsNaN(price) || math.IsNaN(low) {
		return nil, false
	}
	if low <= 0 && price > 0 {
		return nil, true
	}
	v := pctAbove(price, low)
	return &v, false
}

// fmtPctAboveLow renders pctAboveLow for human output.
func fmtPctAboveLow(pct *float64, previouslyFree bool, suffix string) string {
	switch {
	case previouslyFree:
		return "previously free"
	case pct == nil:
		return "no recorded low"
	}
	return fmt.Sprintf("%.0f%%%s", *pct, suffix)
}

// pctAbove returns how far price is above low, in percent (0 when at or below).
func pctAbove(price, low float64) float64 {
	if math.IsNaN(price) || math.IsNaN(low) || low <= 0 || price <= low {
		return 0
	}
	return round2((price - low) / low * 100)
}

// searchGames runs GET /games?title= (or steamAppID when the query is all digits
// and byAppID is set).
func searchGames(ctx context.Context, c *client.Client, title, steamAppID string, limit int) ([]csGameSearchHit, error) {
	params := map[string]string{}
	if steamAppID != "" {
		params["steamAppID"] = steamAppID
	} else {
		params["title"] = title
	}
	if limit > 0 {
		params["limit"] = strconv.Itoa(limit)
	}
	data, err := c.Get(ctx, "/games", params)
	if err != nil {
		return nil, err
	}
	var hits []csGameSearchHit
	if err := json.Unmarshal(data, &hits); err != nil {
		return nil, fmt.Errorf("parsing game search: %w", err)
	}
	return hits, nil
}

// bestMatch prefers an exact (case-insensitive, punctuation-insensitive) title
// match, then the shortest title containing the query, then the first hit.
func bestMatch(hits []csGameSearchHit, query string) (csGameSearchHit, bool) {
	if len(hits) == 0 {
		return csGameSearchHit{}, false
	}
	q := normStoreKey(query)
	for _, h := range hits {
		if normStoreKey(h.External) == q {
			return h, true
		}
	}
	cands := make([]csGameSearchHit, 0, len(hits))
	for _, h := range hits {
		if strings.Contains(normStoreKey(h.External), q) {
			cands = append(cands, h)
		}
	}
	if len(cands) > 0 {
		sort.SliceStable(cands, func(i, j int) bool { return len(cands[i].External) < len(cands[j].External) })
		return cands[0], true
	}
	return hits[0], true
}

func fetchGame(ctx context.Context, c *client.Client, gameID string) (*csGameDetail, error) {
	data, err := c.Get(ctx, "/games", map[string]string{"id": gameID})
	if err != nil {
		return nil, err
	}
	var g csGameDetail
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("parsing game %s: %w", gameID, err)
	}
	return &g, nil
}

// fetchGames runs GET /games?ids= for up to 25 IDs and returns id -> detail.
func fetchGames(ctx context.Context, c *client.Client, ids []string) (map[string]*csGameDetail, error) {
	out := map[string]*csGameDetail{}
	if len(ids) == 0 {
		return out, nil
	}
	data, err := c.Get(ctx, "/games", map[string]string{"ids": strings.Join(ids, ",")})
	if err != nil {
		if isNotFound(err) {
			return out, nil
		}
		return nil, err
	}
	return decodeGamesMap(data)
}

// decodeGamesMap parses a GET /games?ids= body. An all-unknown ID list can
// come back as [] instead of an object.
func decodeGamesMap(data json.RawMessage) (map[string]*csGameDetail, error) {
	out := map[string]*csGameDetail{}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return out, nil
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parsing games lookup: %w", err)
	}
	return out, nil
}

// isNotFound reports a 404, which CheapShark returns (with body "[]") when no
// requested game ID exists.
func isNotFound(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

func isNumericID(s string) bool {
	if s == "" {
		return false
	}
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}

// termSafe strips control characters (including ESC, so ANSI sequences) and
// Unicode bidi overrides from API-supplied strings before they reach a
// terminal in human-readable output. JSON output is left untouched.
func termSafe(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r < 0x20, r == 0x7f, r >= 0x80 && r < 0xa0:
			return -1
		case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			return -1
		}
		return r
	}, s)
}
