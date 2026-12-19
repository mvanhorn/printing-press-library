// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import "testing"

func TestIsLiveMarketDataPath(t *testing.T) {
	cases := map[string]bool{
		"/time":                          true,
		"/products/stats":                true,
		"/products/volume-summary":       true,
		"/products/BTC-USD/ticker":       true,
		"/products/BTC-USD/stats":        true,
		"/products/BTC-USD/book?level=2": true,
		"/products/BTC-USD/trades":       true,
		"/products/BTC-USD/candles":      true,
		"/products":                      false,
		"/products/BTC-USD":              false,
		"/currencies":                    false,
		"/currencies/BTC":                false,
	}
	for path, want := range cases {
		if got := isLiveMarketDataPath(path); got != want {
			t.Errorf("isLiveMarketDataPath(%q) = %v, want %v", path, got, want)
		}
	}
}
