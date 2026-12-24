// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func testStores() *storeDirectory {
	stores := []csStore{
		{StoreID: "1", StoreName: "Steam", IsActive: 1},
		{StoreID: "3", StoreName: "GreenManGaming", IsActive: 1},
		{StoreID: "7", StoreName: "GOG", IsActive: 1},
		{StoreID: "25", StoreName: "Epic Games Store", IsActive: 1},
		{StoreID: "11", StoreName: "Humble Store", IsActive: 0},
		{StoreID: "27", StoreName: "Gamesplanet", IsActive: 1},
		{StoreID: "28", StoreName: "Gamesload", IsActive: 0},
	}
	d := &storeDirectory{byID: map[string]csStore{}, stores: stores}
	for _, s := range stores {
		d.byID[s.StoreID] = s
	}
	return d
}

func TestStoreResolve(t *testing.T) {
	d := testStores()
	cases := map[string]string{
		"steam":            "1",
		"Steam,gog":        "1,7",
		"gmg":              "3",
		"epic":             "25",
		"Epic Games Store": "25",
		"humble":           "11",
		"7":                "7",
		"steam,1":          "1",
		"gamesp":           "27",
	}
	for in, want := range cases {
		got, err := d.resolve(in)
		if err != nil || got != want {
			t.Errorf("resolve(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"nosuchstore", "99", "games", ""} {
		if got, err := d.resolve(bad); err == nil {
			t.Errorf("resolve(%q) = %q, want error", bad, got)
		}
	}
	if _, err := d.resolve("games"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("resolve(games) should be ambiguous, got %v", err)
	}
}

func TestClassifyVerdict(t *testing.T) {
	cases := []struct {
		sale, low float64
		cheaper   int
		want      string
	}{
		{4.99, 4.99, 0, "AT_LOW"},
		{4.50, 4.99, 0, "AT_LOW"},
		{5.40, 4.99, 0, "NEAR_LOW"},
		{9.99, 4.99, 0, "ABOVE_LOW"},
		{4.99, 4.99, 2, "CHEAPER_ELSEWHERE"},
		{0, 0, 0, "AT_LOW"},
		{5, 0, 0, "ABOVE_LOW"},
		{5, math.NaN(), 0, "NO_HISTORY"},
		{math.NaN(), 4.99, 0, "NO_HISTORY"},
	}
	for _, c := range cases {
		got, _ := classifyVerdict(c.sale, c.low, c.cheaper, 10)
		if got != c.want {
			t.Errorf("classifyVerdict(%v,%v,%d) = %s, want %s", c.sale, c.low, c.cheaper, got, c.want)
		}
	}
}

func TestDealIDFromInput(t *testing.T) {
	want := "rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U+mM6b2VE="
	for _, in := range []string{
		"rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U%2BmM6b2VE%3D",
		"rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U+mM6b2VE=",
		"https://www.cheapshark.com/redirect?dealID=rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U%2BmM6b2VE%3D",
		"https://www.cheapshark.com/redirect?dealID=rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U+mM6b2VE=",
	} {
		if got := dealIDFromInput(in); got != want {
			t.Errorf("dealIDFromInput(%q) = %q, want %q", in, got, want)
		}
	}
	if got := dealLink(want); got != "https://www.cheapshark.com/redirect?dealID=rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U%2BmM6b2VE%3D" {
		t.Errorf("dealLink = %q", got)
	}
}

func TestBestMatchAndPct(t *testing.T) {
	hits := []csGameSearchHit{{GameID: "1", External: "Portal 2 - The Final Hours"}, {GameID: "36", External: "Portal 2"}}
	if b, _ := bestMatch(hits, "portal 2"); b.GameID != "36" {
		t.Errorf("bestMatch exact = %s, want 36", b.GameID)
	}
	if _, ok := bestMatch(nil, "x"); ok {
		t.Error("bestMatch(nil) should report no match")
	}
	if got := pctAbove(9.99, 0.99); got != 909.09 {
		t.Errorf("pctAbove = %v", got)
	}
	if got := pctAbove(1, 2); got != 0 {
		t.Errorf("pctAbove below low = %v", got)
	}
}

func TestDecodeGamesMapEmpty(t *testing.T) {
	m, err := decodeGamesMap([]byte("[]"))
	if err != nil || len(m) != 0 {
		t.Fatalf("decodeGamesMap([]) = %v, %v", m, err)
	}
}

func TestTermSafe(t *testing.T) {
	in := "Half\x1b[31m-Life‮ 2\x07\tGOTY"
	if got, want := termSafe(in), "Half[31m-Life 2 GOTY"; got != want {
		t.Errorf("termSafe(%q) = %q, want %q", in, got, want)
	}
}

func TestPctAboveLowPreviouslyFree(t *testing.T) {
	pct, free := pctAboveLow(9.99, 0)
	if pct != nil || !free {
		t.Fatalf("free low with paid price: got pct=%v free=%v, want nil,true", pct, free)
	}
	if got := fmtPctAboveLow(pct, free, " above the low"); got != "previously free" {
		t.Errorf("fmtPctAboveLow = %q", got)
	}
	pct, free = pctAboveLow(0, 0)
	if pct == nil || *pct != 0 || free {
		t.Errorf("free now and free low: got pct=%v free=%v, want 0,false", pct, free)
	}
	pct, free = pctAboveLow(5.40, 4.99)
	if pct == nil || *pct != 8.22 || free {
		t.Errorf("normal: got pct=%v free=%v, want 8.22,false", pct, free)
	}
	if pct, free = pctAboveLow(5, math.NaN()); pct != nil || free {
		t.Errorf("no recorded low: got pct=%v free=%v, want nil,false", pct, free)
	}
}

func TestBuildCompareRowRejectsUnusablePrices(t *testing.T) {
	g := &csGameDetail{}
	g.Info.Title = "Example"
	g.CheapestPriceEver.Price = "0.00"
	if err := json.Unmarshal([]byte(`[{"storeID":"1","dealID":"a","price":"n/a"},{"storeID":"7","dealID":"b","price":""}]`), &g.Deals); err != nil {
		t.Fatal(err)
	}
	if _, ok := buildCompareRow("x", "1", g, &storeDirectory{}); ok {
		t.Fatal("buildCompareRow ok=true for deals with no usable price")
	}
	if err := json.Unmarshal([]byte(`[{"storeID":"1","dealID":"a","price":"4.99"}]`), &g.Deals); err != nil {
		t.Fatal(err)
	}
	row, ok := buildCompareRow("x", "1", g, &storeDirectory{})
	if !ok || row.Price != 4.99 || row.PctAboveLow != nil || !row.PreviouslyFree {
		t.Fatalf("got ok=%v price=%v pct=%v free=%v, want true,4.99,nil,true", ok, row.Price, row.PctAboveLow, row.PreviouslyFree)
	}
}

func TestAssembleCompareByStoreSkipsRejectedGames(t *testing.T) {
	good := &csGameDetail{}
	good.Info.Title = "Good Game"
	good.CheapestPriceEver.Price = "1.99"
	bad := &csGameDetail{}
	bad.Info.Title = "Bad Game"
	if err := json.Unmarshal([]byte(`[{"storeID":"1","dealID":"a","price":"4.99"}]`), &good.Deals); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`[{"storeID":"7","dealID":"b","price":"n/a"}]`), &bad.Deals); err != nil {
		t.Fatal(err)
	}
	games := map[string]*csGameDetail{"1": good, "2": bad}
	inputs := map[string]string{"1": "1", "2": "2"}
	view := assembleCompare([]string{"1", "2"}, inputs, games, &storeDirectory{}, nil, true)
	if len(view.Games) != 1 || view.CheapestTotal != 4.99 {
		t.Fatalf("games=%d total=%v, want 1 game and 4.99", len(view.Games), view.CheapestTotal)
	}
	if len(view.Failures) != 1 || view.Failures[0].Input != "2" {
		t.Fatalf("failures=%+v, want the unusable game", view.Failures)
	}
	if len(view.ByStore) != 1 {
		t.Fatalf("byStore=%+v, want only the store with a usable price", view.ByStore)
	}
	for _, s := range view.ByStore {
		for _, m := range s.Missing {
			if m == "" {
				t.Fatalf("store %s has an empty missing title: %+v", s.StoreID, s.Missing)
			}
		}
		if s.GamesCount != 1 || len(s.Missing) != 0 {
			t.Errorf("store %s: count=%d missing=%v, want 1 and none", s.StoreID, s.GamesCount, s.Missing)
		}
	}
}
