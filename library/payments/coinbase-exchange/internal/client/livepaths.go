// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored: classify Coinbase Exchange paths whose responses are live.

package client

import "strings"

// isLiveMarketDataPath reports whether a request path returns live market
// data that must not be served from the on-disk response cache. Only the
// slow-moving catalogs (/products, /products/{id}, /currencies,
// /currencies/{id}) are cacheable.
func isLiveMarketDataPath(path string) bool {
	p := path
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	p = strings.TrimRight(p, "/")
	switch {
	case p == "/time":
		return true
	case p == "/products/stats", p == "/products/volume-summary":
		return true
	}
	for _, suffix := range []string{"/ticker", "/stats", "/book", "/trades", "/candles"} {
		if strings.HasPrefix(p, "/products/") && strings.HasSuffix(p, suffix) {
			return true
		}
	}
	return false
}
