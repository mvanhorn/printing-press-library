// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestParseEuro(t *testing.T) {
	for in, want := range map[string]float64{"0,90 €": 0.9, "1.234,56 €": 1234.56, "0.90": 0.9, "": 0} {
		if got := parseEuro(in); got != want {
			t.Errorf("parseEuro(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestParseItem(t *testing.T) {
	cases := []struct {
		in    string
		query string
		qty   float64
		unit  string
	}{
		{"2 kg laranjas", "laranjas", 2, "kg"},
		{"500 g bananas", "bananas", 500, "g"},
		{"6 iogurtes naturais", "iogurtes naturais", 6, ""},
		{"3x leite", "leite", 3, ""},
		{"- azeite", "azeite", 1, ""},
		{"1,5 kg de batatas", "batatas", 1.5, "kg"},
	}
	for _, c := range cases {
		got := parseItem(c.in)
		if got.Query != c.query || got.Qty != c.qty || got.Unit != c.unit {
			t.Errorf("parseItem(%q) = %+v, want query=%q qty=%v unit=%q", c.in, got, c.query, c.qty, c.unit)
		}
	}
}

func TestSplitLines(t *testing.T) {
	got := splitLines([]string{`leite; azeite\npão`, "ovos"})
	if len(got) != 4 || got[2] != "pão" {
		t.Fatalf("splitLines = %v", got)
	}
}

func TestStem(t *testing.T) {
	for in, want := range map[string]string{"naturais": "natural", "iogurtes": "iogurte", "limoes": "limao", "paes": "pao", "leite": "leite", "atuns": "atum"} {
		if got := stem(in); got != want {
			t.Errorf("stem(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeQty(t *testing.T) {
	unit := eciProduct{Description: "Leite 1 L", SaleType: "SALE_TYPE_UNIT", MinQty: 1, StepQty: 1, MaxQty: 99}
	piece := eciProduct{Description: "Laranja Peso Aproximado por unidade 250 g", SaleType: "SALE_TYPE_PIECE", MinQty: 1, StepQty: 1, MaxQty: 99}
	weight := eciProduct{Description: "Queijo ao peso", SaleType: "SALE_TYPE_WEIGHT", MinQty: 0.1, StepQty: 0.05, MaxQty: 5}
	cases := []struct {
		name string
		req  itemRequest
		p    eciProduct
		want float64
	}{
		{"units", itemRequest{Qty: 6}, unit, 6},
		{"max cap", itemRequest{Qty: 500}, unit, 99},
		{"kg to pieces", itemRequest{Qty: 2, Unit: "kg"}, piece, 8},
		{"grams to pieces", itemRequest{Qty: 600, Unit: "g"}, piece, 3},
		{"grams to kg", itemRequest{Qty: 300, Unit: "g"}, weight, 0.3},
		{"snap to step", itemRequest{Qty: 0.33, Unit: "kg"}, weight, 0.35},
		{"raise to min", itemRequest{Qty: 50, Unit: "g"}, weight, 0.1},
	}
	for _, c := range cases {
		if got, _ := normalizeQty(c.req, c.p); got != c.want {
			t.Errorf("%s: normalizeQty = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRankProductsPrefersProductType(t *testing.T) {
	ps := []eciProduct{
		{ID: "1", Description: "Atum em Azeite lata 120 g"},
		{ID: "2", Description: "Azeite Virgem Extra garrafa 1 L", UnitPrice: 5.2, Unit: "Litro"},
		{ID: "3", Description: "Azeite Virgem Extra 750 ml", UnitPrice: 7.7, Unit: "Litro"},
	}
	r := rankProducts("azeite", ps, nil)
	if r[0].Product.ID != "2" {
		t.Fatalf("top = %s, want 2 (cheapest azeite)", r[0].Product.Description)
	}
	if got := classify(r); got != "matched" {
		t.Errorf("classify = %s, want matched (same product type)", got)
	}
	r = rankProducts("azeite", ps, map[string]int{"3": 4})
	if r[0].Product.ID != "3" {
		t.Errorf("history should promote product 3, got %s", r[0].Product.ID)
	}
}

func TestParseStock(t *testing.T) {
	raw := json.RawMessage(`{"availability":{"offers":[{"sales_reference":"052020616600043   ","availability":{"centers":[{"available_units":12,"shipping_methods":{"home_delivery":{"is_available":true}}}]}},
	{"sales_reference":"999","availability":{"centers":[{"available_units":0,"shipping_methods":{"home_delivery":{"is_available":true}}}]}}]}}`)
	s, err := parseStock(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !s["052020616600043"].Available || s["052020616600043"].Units != 12 || s["999"].Available {
		t.Fatalf("parseStock = %+v", s)
	}
}

func TestBuildCheck(t *testing.T) {
	cart := cartView{Total: 3, Lines: []cartLine{
		{SalesRef: "a", Qty: 2, Price: 2, SalePrice: 1.5},
		{SalesRef: "b", Qty: 1},
	}}
	ck := buildCheck(cart, map[string]stockInfo{"a": {Available: true, Units: 10}, "b": {Available: false}})
	if ck.Ready || ck.Lines[0].Status != "ok" || ck.Lines[1].Status != "warn" {
		t.Fatalf("buildCheck = %+v", ck)
	}
}

func TestUsualScoreDecays(t *testing.T) {
	now := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	fresh := usualScore(2, now.Format(time.RFC3339), now)
	old := usualScore(2, now.AddDate(0, 0, -60).Format(time.RFC3339), now)
	if fresh != 2 || old != 0.5 {
		t.Fatalf("usualScore fresh=%v old=%v", fresh, old)
	}
}

func TestPickSubstituteCheaperPrefersOwnBrand(t *testing.T) {
	line := cartLine{ProductID: "x", Description: "Leite Meio Gordo 1 L", UnitPrice: 1.0, Unit: "Litro"}
	cands := []eciProduct{
		{ID: "x", Description: "Leite Meio Gordo 1 L", UnitPrice: 1.0, Unit: "Litro"},
		{ID: "y", Description: "Leite Meio Gordo 1 L - Mimosa", UnitPrice: 0.85, Unit: "Litro"},
		{ID: "z", Description: "Leite Meio Gordo 1 L - El Corte Inglés", UnitPrice: 0.9, Unit: "Litro"},
	}
	p, _, ok := pickSubstitute(line, cands, true, func(eciProduct) bool { return true })
	if !ok || p.ID != "z" {
		t.Fatalf("pickSubstitute = %v %v, want own brand z", p.ID, ok)
	}
}

func TestFindCartLine(t *testing.T) {
	cart := cartView{Lines: []cartLine{
		{LineID: "c-1-1", Description: "Leite Meio Gordo embalagem 1 L"},
		{LineID: "c-1-2", Description: "Leite sem Lactose Magro embalagem 1 L"},
	}}
	if l, err := findCartLine(cart, "leite magro"); err != nil || l.LineID != "c-1-2" {
		t.Fatalf("leite magro -> %v %v", l.LineID, err)
	}
	if _, err := findCartLine(cart, "leite"); err == nil {
		t.Fatal("ambiguous name must error")
	}
	if l, err := findCartLine(cart, "c-1-1"); err != nil || l.LineID != "c-1-1" {
		t.Fatalf("line id lookup failed: %v", err)
	}
}

func TestEciSiteFor(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.elcorteingles.es": "es", "https://www.elcorteingles.es/": "es",
		"https://www.elcorteingles.pt": "pt", "": "pt", "http://127.0.0.1:8080": "pt",
		"https://evil-elcorteingles.es": "pt",
	} {
		if got := eciSiteFor(in).Country; got != want {
			t.Errorf("eciSiteFor(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestStemSpanish(t *testing.T) {
	for in, want := range map[string]string{"limones": "limon", "nueces": "nuez", "cereales": "cereal", "naranjas": "naranja", "huevos": "huevo"} {
		if got := stem(in); got != want {
			t.Errorf("stem(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeQtyPacks(t *testing.T) {
	eggs := eciProduct{Description: "huevos camperos estuche 12 unidades", MinQty: 1, StepQty: 1, MaxQty: 99}
	milk := eciProduct{Description: "leche entera brik 1 l", PackUnits: 6, MinQty: 1, StepQty: 1, MaxQty: 99}
	bag := eciProduct{Description: "naranja de zumo malla 3 kg", MinQty: 1, StepQty: 1, MaxQty: 99}
	cases := []struct {
		name string
		req  itemRequest
		p    eciProduct
		want float64
	}{
		{"6 eggs -> 1 box", itemRequest{Qty: 6}, eggs, 1},
		{"18 eggs -> 2 boxes", itemRequest{Qty: 18}, eggs, 2},
		{"1 egg box stays 1", itemRequest{Qty: 1}, eggs, 1},
		{"1 milk -> 1 pack", itemRequest{Qty: 1}, milk, 1},
		{"12 milk -> 2 packs", itemRequest{Qty: 12}, milk, 2},
		{"2 kg vs 3 kg bag", itemRequest{Qty: 2, Unit: "kg"}, bag, 1},
		{"7 kg vs 3 kg bag", itemRequest{Qty: 7, Unit: "kg"}, bag, 3},
	}
	for _, c := range cases {
		if got, note := normalizeQty(c.req, c.p); got != c.want {
			t.Errorf("%s: got %v (%s), want %v", c.name, got, note, c.want)
		}
	}
}

func TestPackCount(t *testing.T) {
	for in, want := range map[string]float64{"Iogurte Natural pack 4 x 125 g": 4, "huevos estuche 12 unidades": 12, "Ovos classe M 6 un": 6, "Leite 1 L": 0, "Iogurte Natural Pack 8 embalagem 125 g": 8} {
		if got := packCount(in); got != want {
			t.Errorf("packCount(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestRankPrefersLessSpecific(t *testing.T) {
	ps := []eciProduct{
		{ID: "g", Description: "Iogurte Grego Natural embalagem 900 g - Danone Oikos", UnitPrice: 5.32, Unit: "Kilo", OnPromo: true},
		{ID: "n", Description: "Iogurte Natural Pack 8 embalagem 125 g - El Corte Inglés", UnitPrice: 1.45, Unit: "Kilo"},
	}
	for i := 0; i < 8; i++ { // a realistic result page: neighbours in site order
		ps = append(ps, eciProduct{ID: fmt.Sprint("f", i), Description: "Queijo fresco"})
	}
	if r := rankProducts("iogurtes naturais", ps, nil); r[0].Product.ID != "n" {
		t.Fatalf("top = %s, want plain natural yogurt", r[0].Product.Description)
	}
}

func TestFindListItem(t *testing.T) {
	items := []listItem{
		{ItemID: "i1", SalesRef: "r1", Name: "Leite Meio Gordo embalagem 1 L"},
		{ItemID: "i2", SalesRef: "r2", Name: "Leite Magro embalagem 1 L"},
	}
	if _, err := findListItem(items, "leite"); err == nil {
		t.Fatal("ambiguous name must error")
	}
	if it, err := findListItem(items, "leite magro"); err != nil || it.ItemID != "i2" {
		t.Fatalf("leite magro -> %v %v", it, err)
	}
	if it, err := findListItem(items, "i1"); err != nil || it.ItemID != "i1" {
		t.Fatalf("id lookup -> %v %v", it, err)
	}
}

func TestSnapQtyNoReconversion(t *testing.T) {
	milk := eciProduct{Description: "leche entera brik 1 l", PackUnits: 6, MinQty: 1, StepQty: 1, MaxQty: 99}
	if q, _ := snapQty(2, milk); q != 2 {
		t.Fatalf("2 packs from history must stay 2, got %v", q)
	}
}

func TestCartUnitsToSteps(t *testing.T) {
	eggs := eciProduct{Description: "huevos estuche 12 unidades", MinQty: 1, StepQty: 1, MaxQty: 99}
	milk := eciProduct{Description: "leche entera brik 1 l", PackUnits: 6, MinQty: 1, StepQty: 1, MaxQty: 99}
	if q, _ := cartUnitsToSteps(2, eggs); q != 2 {
		t.Errorf("2 egg boxes must stay 2 boxes, got %v", q)
	}
	if q, _ := cartUnitsToSteps(12, milk); q != 2 {
		t.Errorf("12 milk units must be 2 packs, got %v", q)
	}
}
