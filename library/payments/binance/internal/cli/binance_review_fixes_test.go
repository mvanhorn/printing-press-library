// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/payments/binance/internal/cliutil/testenv"
)

func runBinanceCmd(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), errOut.String(), err
}

func TestBuildPulseRowMarksUnavailableDepth(t *testing.T) {
	tk := ticker24{Symbol: "XUSDT", LastPrice: "1", HighPrice: "2", LowPrice: "0.5"}
	empty := buildPulseRow("XUSDT", tk, symbolRules{}, orderBook{Bids: []bookLevel{{Price: 1, Qty: 1}}}, nil)
	if empty.Error == "" || empty.SpreadBps != nil || empty.BidQuote1Pct != nil || empty.AskQuote1Pct != nil {
		t.Fatalf("one-sided book must be unavailable, got %+v", empty)
	}
	failed := buildPulseRow("XUSDT", tk, symbolRules{}, orderBook{}, errors.New("boom"))
	if failed.Error != "boom" || failed.SpreadBps != nil {
		t.Fatalf("depth error must be unavailable, got %+v", failed)
	}
	b, _ := json.Marshal(failed)
	if !strings.Contains(string(b), `"spread_bps":null`) {
		t.Fatalf("unavailable spread must serialize as null: %s", b)
	}
	ok := buildPulseRow("XUSDT", tk, symbolRules{}, orderBook{Bids: []bookLevel{{Price: 99, Qty: 1}}, Asks: []bookLevel{{Price: 101, Qty: 1}}}, nil)
	if ok.Error != "" || ok.SpreadBps == nil || *ok.SpreadBps != 200 {
		t.Fatalf("two-sided book should measure spread, got %+v", ok)
	}
}

// One failed depth request out of five must keep the sparse error field under
// --agent compaction.
func TestPulseAgentKeepsSparseDepthError(t *testing.T) {
	testenv.Isolate(t)
	syms := []string{"AAAUSDT", "BBBUSDT", "CCCUSDT", "DDDUSDT", "EEEUSDT"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v3/ticker/24hr":
			rows := make([]map[string]string, 0, len(syms))
			for _, s := range syms {
				rows = append(rows, map[string]string{"symbol": s, "lastPrice": "100", "priceChangePercent": "1", "highPrice": "110", "lowPrice": "90", "quoteVolume": "1000"})
			}
			_ = json.NewEncoder(w).Encode(rows)
		case "/api/v3/exchangeInfo":
			_, _ = w.Write([]byte(`{"symbols":[]}`))
		case "/api/v3/depth":
			if r.URL.Query().Get("symbol") == "CCCUSDT" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":-1121,"msg":"Invalid symbol."}`))
				return
			}
			_, _ = w.Write([]byte(`{"lastUpdateId":1,"bids":[["99.9","10"]],"asks":[["100.1","10"]]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("BINANCE_BASE_URL", srv.URL)
	out, _, err := runBinanceCmd(t, append([]string{"pulse", "--agent"}, syms...)...)
	if err != nil {
		t.Fatalf("pulse: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"error"`) {
		t.Fatalf("--agent output dropped the sparse error field:\n%s", out)
	}
}

func TestNormalizeTradeRowsAddSymbolAndScopedKey(t *testing.T) {
	trades := normalizeKlineSyncItems("trades", map[string]string{"symbol": "BTCUSDT"}, []json.RawMessage{json.RawMessage(`{"id":7,"price":"1"}`)})
	agg := normalizeKlineSyncItems("agg-trades", map[string]string{"symbol": "ETHUSDT"}, []json.RawMessage{json.RawMessage(`{"a":7,"p":"1"}`)})
	for _, tc := range []struct {
		raw      json.RawMessage
		sym, key string
	}{{trades[0], "BTCUSDT", "BTCUSDT:7"}, {agg[0], "ETHUSDT", "ETHUSDT:7"}} {
		var obj map[string]any
		if err := json.Unmarshal(tc.raw, &obj); err != nil {
			t.Fatal(err)
		}
		if obj["symbol"] != tc.sym || obj[binanceStoreKeyField] != tc.key {
			t.Fatalf("got %v, want symbol %s key %s", obj, tc.sym, tc.key)
		}
	}
}

// Synced trades must be readable locally with the required --symbol filter,
// and the same trade id on two pairs must not collide.
func TestSyncedTradesReadLocallyBySymbol(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v3/trades" {
			http.NotFound(w, r)
			return
		}
		price := "100"
		if r.URL.Query().Get("symbol") == "ETHUSDT" {
			price = "5"
		}
		_, _ = w.Write([]byte(`[{"id":42,"price":"` + price + `","qty":"1","quoteQty":"1","time":1700000000000,"isBuyerMaker":true,"isBestMatch":true}]`))
	}))
	defer srv.Close()
	t.Setenv("BINANCE_BASE_URL", srv.URL)
	for _, sym := range []string{"BTCUSDT", "ETHUSDT"} {
		if out, errOut, err := runBinanceCmd(t, "sync", "--resources", "trades", "--param", "symbol="+sym, "--json"); err != nil {
			t.Fatalf("sync %s: %v\n%s\n%s", sym, err, out, errOut)
		}
	}
	out, errOut, err := runBinanceCmd(t, "trades", "--symbol", "BTCUSDT", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local trades read failed: %v\n%s\n%s", err, out, errOut)
	}
	if !strings.Contains(out, `"price": "100"`) && !strings.Contains(out, `"price":"100"`) {
		t.Fatalf("expected the BTCUSDT trade locally:\n%s", out)
	}
	if strings.Contains(out, `"ETHUSDT"`) {
		t.Fatalf("local read leaked another pair's trade:\n%s", out)
	}
}

func TestAllRejectedOnWindowPagedEndpoints(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("BINANCE_BASE_URL", "http://127.0.0.1:1")
	cases := [][]string{
		{"klines", "--symbol", "BTCUSDT", "--interval", "1h", "--all"},
		{"ui-klines", "--symbol", "BTCUSDT", "--interval", "1h", "--all", "--dry-run"},
		{"agg-trades", "--symbol", "BTCUSDT", "--all"},
		{"trades", "--symbol", "BTCUSDT", "--all"},
	}
	for _, args := range cases {
		_, _, err := runBinanceCmd(t, args...)
		if err == nil || !strings.Contains(err.Error(), "--all is not supported") {
			t.Fatalf("%v: want --all rejection, got %v", args, err)
		}
	}
}
