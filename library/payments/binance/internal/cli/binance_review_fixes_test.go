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
	"github.com/mvanhorn/printing-press-library/library/payments/binance/internal/store"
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

func TestNormalizeKlineTimeZone(t *testing.T) {
	for in, want := range map[string]string{"": "0", "0": "0", "+00:00": "0", "8": "8", "+08:00": "8", "08": "8", "-1:00": "-1", "-00:30": "-0:30", "5:45": "5:45"} {
		if got := normalizeKlineTimeZone(in); got != want {
			t.Fatalf("normalizeKlineTimeZone(%q) = %q, want %q", in, got, want)
		}
	}
}

// Candles synced in UTC and in timeZone=8 must stay separate: a default local
// read returns only UTC rows and --time-zone +08:00 returns only the shifted ones.
func TestKlineLocalReadKeepsTimezonesApart(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v3/klines" {
			http.NotFound(w, r)
			return
		}
		open, closePx := "1700000000000", "111"
		if r.URL.Query().Get("timeZone") == "8" {
			open, closePx = "1699971200000", "888"
		}
		_, _ = w.Write([]byte(`[[` + open + `,"1","2","0.5","` + closePx + `","10",1700086399999,"15",3,"4","6","0"]]`))
	}))
	defer srv.Close()
	t.Setenv("BINANCE_BASE_URL", srv.URL)
	for _, extra := range [][]string{nil, {"--param", "timeZone=8"}} {
		args := append([]string{"sync", "--resources", "klines", "--param", "symbol=BTCUSDT", "--param", "interval=1d", "--json"}, extra...)
		if out, errOut, err := runBinanceCmd(t, args...); err != nil {
			t.Fatalf("sync %v: %v\n%s\n%s", extra, err, out, errOut)
		}
	}
	base := []string{"klines", "--symbol", "BTCUSDT", "--interval", "1d", "--data-source", "local", "--json"}
	out, errOut, err := runBinanceCmd(t, base...)
	if err != nil {
		t.Fatalf("UTC local read: %v\n%s\n%s", err, out, errOut)
	}
	if !strings.Contains(out, "111") || strings.Contains(out, "888") {
		t.Fatalf("default local read must return only UTC candles:\n%s", out)
	}
	out, errOut, err = runBinanceCmd(t, append(base, "--time-zone", "+08:00")...)
	if err != nil {
		t.Fatalf("tz8 local read: %v\n%s\n%s", err, out, errOut)
	}
	if !strings.Contains(out, "888") || strings.Contains(out, "111") {
		t.Fatalf("--time-zone +08:00 local read must return only tz 8 candles:\n%s", out)
	}
}

// Depth snapshots carry no symbol; they must be stored with it so a local
// --symbol read works and pairs never share a row.
func TestDepthLocalReadBySymbol(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v3/depth" {
			http.NotFound(w, r)
			return
		}
		px := "100.5"
		if r.URL.Query().Get("symbol") == "ETHUSDT" {
			px = "5.5"
		}
		_, _ = w.Write([]byte(`{"lastUpdateId":77,"bids":[["` + px + `","1"]],"asks":[["` + px + `","1"]]}`))
	}))
	defer srv.Close()
	t.Setenv("BINANCE_BASE_URL", srv.URL)
	for _, sym := range []string{"BTCUSDT", "ETHUSDT"} {
		if out, errOut, err := runBinanceCmd(t, "sync", "--resources", "depth", "--param", "symbol="+sym, "--json"); err != nil {
			t.Fatalf("sync depth %s: %v\n%s\n%s", sym, err, out, errOut)
		}
	}
	out, errOut, err := runBinanceCmd(t, "depth", "--symbol", "ETHUSDT", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local depth read: %v\n%s\n%s", err, out, errOut)
	}
	if !strings.Contains(out, "5.5") || strings.Contains(out, "100.5") {
		t.Fatalf("local depth read must return only the ETHUSDT snapshot:\n%s", out)
	}
}

type depthEnvelope struct {
	Results struct {
		LastUpdateID int64      `json:"lastUpdateId"`
		Symbol       string     `json:"symbol"`
		Bids         [][]string `json:"bids"`
		Asks         [][]string `json:"asks"`
	} `json:"results"`
	Meta struct {
		Source string `json:"source"`
	} `json:"meta"`
}

// Repeated depth syncs for the same symbol must overwrite the current book
// rather than keeping several snapshots; local reads return one book object,
// apply --limit to price levels, replace empty sides cleanly, and fail on an
// uncached symbol instead of returning [].
func TestDepthRepeatedSyncKeepsSingleLatestBook(t *testing.T) {
	testenv.Isolate(t)
	updateID := 100
	bidsJSON := `[["100.5","1"],["99.5","2"]]`
	asksJSON := `[["101.5","1"],["102.5","2"]]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v3/depth" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("symbol") == "ETHUSDT" {
			_, _ = w.Write([]byte(`{"lastUpdateId":999,"bids":[["5.5","1"]],"asks":[["5.6","1"]]}`))
			return
		}
		_, _ = w.Write([]byte(`{"lastUpdateId":` + jsonNumber(updateID) + `,"bids":` + bidsJSON + `,"asks":` + asksJSON + `}`))
	}))
	defer srv.Close()
	t.Setenv("BINANCE_BASE_URL", srv.URL)

	if out, errOut, err := runBinanceCmd(t, "sync", "--resources", "depth", "--param", "symbol=BTCUSDT", "--json"); err != nil {
		t.Fatalf("sync 1: %v\n%s\n%s", err, out, errOut)
	}
	if out, errOut, err := runBinanceCmd(t, "sync", "--resources", "depth", "--param", "symbol=ETHUSDT", "--json"); err != nil {
		t.Fatalf("sync eth: %v\n%s\n%s", err, out, errOut)
	}
	updateID = 200
	bidsJSON = `[["200.5","3"],["199.5","4"]]`
	asksJSON = `[["201.5","3"],["202.5","4"]]`
	if out, errOut, err := runBinanceCmd(t, "sync", "--resources", "depth", "--param", "symbol=BTCUSDT", "--json"); err != nil {
		t.Fatalf("sync 2: %v\n%s\n%s", err, out, errOut)
	}

	out, errOut, err := runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local depth read: %v\n%s\n%s", err, out, errOut)
	}
	var env depthEnvelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("local depth must return a single book object in results, got:\n%s\nerr: %v", out, err)
	}
	if env.Results.LastUpdateID != 200 || env.Results.Symbol != "BTCUSDT" || len(env.Results.Bids) != 2 || env.Results.Bids[0][0] != "200.5" {
		t.Fatalf("unexpected local depth book: %+v\nraw:\n%s", env.Results, out)
	}

	out, errOut, err = runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--limit", "1", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local depth --limit 1: %v\n%s\n%s", err, out, errOut)
	}
	var trimmed depthEnvelope
	if err := json.Unmarshal([]byte(out), &trimmed); err != nil {
		t.Fatalf("unmarshal trimmed depth: %v\n%s", err, out)
	}
	if trimmed.Results.LastUpdateID != 200 || len(trimmed.Results.Bids) != 1 || len(trimmed.Results.Asks) != 1 {
		t.Fatalf("expected 1 bid and 1 ask level, got %+v", trimmed.Results)
	}

	// Syncing a newer one-sided book must clear stale asks instead of merging them forward.
	updateID = 300
	bidsJSON = `[["300.5","5"]]`
	asksJSON = `[]`
	if out, errOut, err := runBinanceCmd(t, "sync", "--resources", "depth", "--param", "symbol=BTCUSDT", "--json"); err != nil {
		t.Fatalf("sync 3: %v\n%s\n%s", err, out, errOut)
	}
	out, errOut, err = runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local depth after empty asks: %v\n%s\n%s", err, out, errOut)
	}
	var oneSided depthEnvelope
	if err := json.Unmarshal([]byte(out), &oneSided); err != nil {
		t.Fatalf("unmarshal one-sided depth: %v\n%s", err, out)
	}
	if oneSided.Results.LastUpdateID != 300 || len(oneSided.Results.Asks) != 0 {
		t.Fatalf("stale asks leaked into newer snapshot: %+v", oneSided.Results)
	}

	// An uncached symbol must fail locally even when other symbols are stored.
	if _, _, err := runBinanceCmd(t, "depth", "--symbol", "SOLUSDT", "--data-source", "local", "--json"); err == nil {
		t.Fatal("expected error for uncached symbol SOLUSDT")
	}
}

// Live write-through followed by a network failure in default auto mode must
// fall back to the single newest cached book object.
func TestDepthAutoNetworkFallbackReturnsSingleLatestBook(t *testing.T) {
	testenv.Isolate(t)
	updateID := 10
	px := "10.0"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v3/depth" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"lastUpdateId":` + jsonNumber(updateID) + `,"bids":[["` + px + `","1"]],"asks":[["` + px + `","2"]]}`))
	}))
	t.Setenv("BINANCE_BASE_URL", srv.URL)

	if out, errOut, err := runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--no-cache", "--json"); err != nil {
		t.Fatalf("live depth 1: %v\n%s\n%s", err, out, errOut)
	}
	updateID = 20
	px = "20.0"
	if out, errOut, err := runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--no-cache", "--json"); err != nil {
		t.Fatalf("live depth 2: %v\n%s\n%s", err, out, errOut)
	}
	srv.Close()

	out, errOut, err := runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--no-cache", "--json")
	if err != nil {
		t.Fatalf("auto fallback depth: %v\n%s\n%s", err, out, errOut)
	}
	var env depthEnvelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("fallback depth must return a single book object in results, got:\n%s\nerr: %v", out, err)
	}
	if env.Meta.Source != "local" || env.Results.LastUpdateID != 20 || len(env.Results.Bids) != 1 || env.Results.Bids[0][0] != "20.0" {
		t.Fatalf("unexpected fallback depth: %+v\nraw:\n%s", env, out)
	}
}

// Even if an existing store already holds multiple legacy symbol:lastUpdateId
// depth rows for the same symbol, local reads must pick the newest snapshot.
func TestDepthLegacyMultipleSnapshotsSelectsNewest(t *testing.T) {
	testenv.Isolate(t)
	db, err := store.Open(defaultDBPath("binance-pp-cli"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	for _, raw := range []string{
		`{"pp_key":"BTCUSDT:100","symbol":"BTCUSDT","lastUpdateId":100,"bids":[["100","1"],["99","1"]],"asks":[["101","1"],["102","1"]]}`,
		`{"pp_key":"BTCUSDT:250","symbol":"BTCUSDT","lastUpdateId":250,"bids":[["250","1"],["249","1"]],"asks":[["251","1"],["252","1"]]}`,
		`{"pp_key":"BTCUSDT:150","symbol":"BTCUSDT","lastUpdateId":150,"bids":[["150","1"],["149","1"]],"asks":[["151","1"],["152","1"]]}`,
	} {
		if err := db.UpsertDepth(json.RawMessage(raw)); err != nil {
			t.Fatalf("seed depth: %v", err)
		}
	}
	_ = db.Close()

	out, errOut, err := runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--limit", "1", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local legacy depth read: %v\n%s\n%s", err, out, errOut)
	}
	var env depthEnvelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("legacy depth must return a single book object, got:\n%s\nerr: %v", out, err)
	}
	if env.Results.LastUpdateID != 250 || len(env.Results.Bids) != 1 || env.Results.Bids[0][0] != "250" {
		t.Fatalf("expected newest snapshot 250 trimmed to 1 level, got %+v", env.Results)
	}
}

// Replaying an older cached depth response (e.g. --limit 100 after --limit 500)
// or writing a shallower book at the same lastUpdateId must not overwrite the
// newer or deeper book already saved for that symbol.
func TestDepthOlderOrShallowerWriteDoesNotOverwriteNewerBook(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v3/depth" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("limit") == "500" {
			_, _ = w.Write([]byte(`{"lastUpdateId":200,"bids":[["200.5","1"],["200.4","2"],["200.3","3"]],"asks":[["200.6","1"],["200.7","2"],["200.8","3"]]}`))
			return
		}
		_, _ = w.Write([]byte(`{"lastUpdateId":100,"bids":[["100.5","1"]],"asks":[["100.6","1"]]}`))
	}))
	defer srv.Close()
	t.Setenv("BINANCE_BASE_URL", srv.URL)

	// 1) Fetch --limit 100 (lastUpdateId 100, cached by HTTP response cache).
	if out, errOut, err := runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--limit", "100", "--json"); err != nil {
		t.Fatalf("depth limit 100 (1): %v\n%s\n%s", err, out, errOut)
	}
	// 2) Fetch --limit 500 (lastUpdateId 200, deeper and newer).
	if out, errOut, err := runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--limit", "500", "--json"); err != nil {
		t.Fatalf("depth limit 500: %v\n%s\n%s", err, out, errOut)
	}
	// 3) Repeat --limit 100 (reuses the older HTTP-cached lastUpdateId 100 response).
	if out, errOut, err := runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--limit", "100", "--json"); err != nil {
		t.Fatalf("depth limit 100 (2): %v\n%s\n%s", err, out, errOut)
	}

	// Local read must still return the newer lastUpdateId 200 book with all 3 levels per side.
	out, errOut, err := runBinanceCmd(t, "depth", "--symbol", "BTCUSDT", "--data-source", "local", "--json")
	if err != nil {
		t.Fatalf("local depth read after stale replay: %v\n%s\n%s", err, out, errOut)
	}
	var env depthEnvelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("unmarshal local depth: %v\n%s", err, out)
	}
	if env.Results.LastUpdateID != 200 || len(env.Results.Bids) != 3 || len(env.Results.Asks) != 3 {
		t.Fatalf("older cached response overwrote newer book: %+v", env.Results)
	}

	// Same lastUpdateId with fewer levels must not truncate the deeper saved book,
	// whereas same lastUpdateId with more levels replaces it.
	db, err := store.Open(defaultDBPath("binance-pp-cli"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer db.Close()
	shallower := json.RawMessage(`{"pp_key":"BTCUSDT","symbol":"BTCUSDT","lastUpdateId":200,"bids":[["200.5","1"]],"asks":[["200.6","1"]]}`)
	if err := db.UpsertDepth(shallower); err != nil {
		t.Fatalf("upsert shallower: %v", err)
	}
	if _, _, err := db.UpsertBatch("depth", []json.RawMessage{shallower}); err != nil {
		t.Fatalf("upsert batch shallower: %v", err)
	}
	raw, err := db.Get("depth", "BTCUSDT")
	if err != nil {
		t.Fatalf("get depth after shallower write: %v", err)
	}
	var got struct {
		LastUpdateID int64      `json:"lastUpdateId"`
		Bids         [][]string `json:"bids"`
		Asks         [][]string `json:"asks"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal depth: %v", err)
	}
	if got.LastUpdateID != 200 || len(got.Bids) != 3 || len(got.Asks) != 3 {
		t.Fatalf("shallower same-id snapshot truncated deeper book: %+v", got)
	}

	deeper := json.RawMessage(`{"pp_key":"BTCUSDT","symbol":"BTCUSDT","lastUpdateId":200,"bids":[["200.5","1"],["200.4","2"],["200.3","3"],["200.2","4"]],"asks":[["200.6","1"],["200.7","2"],["200.8","3"],["200.9","4"]]}`)
	if err := db.UpsertDepth(deeper); err != nil {
		t.Fatalf("upsert deeper: %v", err)
	}
	raw, err = db.Get("depth", "BTCUSDT")
	if err != nil {
		t.Fatalf("get depth after deeper write: %v", err)
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal deeper depth: %v", err)
	}
	if got.LastUpdateID != 200 || len(got.Bids) != 4 || len(got.Asks) != 4 {
		t.Fatalf("deeper same-id snapshot should replace shallower book: %+v", got)
	}
}

func jsonNumber(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
