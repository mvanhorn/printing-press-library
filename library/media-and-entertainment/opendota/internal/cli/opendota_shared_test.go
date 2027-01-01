// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestResolveHero(t *testing.T) {
	idx := map[int]heroInfo{
		1:  {ID: 1, Name: "npc_dota_hero_antimage", Localized: "Anti-Mage"},
		14: {ID: 14, Name: "npc_dota_hero_pudge", Localized: "Pudge"},
		53: {ID: 53, Name: "npc_dota_hero_furion", Localized: "Nature's Prophet"},
		74: {ID: 74, Name: "npc_dota_hero_invoker", Localized: "Invoker"},
	}
	cases := []struct {
		in      string
		want    int
		wantErr bool
	}{
		{"Pudge", 14, false},
		{"pudge", 14, false},
		{"am", 1, false},
		{"anti mage", 1, false},
		{"np", 53, false},
		{"natures prophet", 53, false},
		{"npc_dota_hero_invoker", 74, false},
		{"74", 74, false},
		{"inv", 74, false},
		{"999", 0, true},
		{"not a hero", 0, true},
		{"", 0, true},
	}
	for _, c := range cases {
		got, err := resolveHero(idx, c.in)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("resolveHero(%q) = %d, %v; want %d, err=%v", c.in, got, err, c.want, c.wantErr)
		}
	}
}

func TestBracketRateAndRatio(t *testing.T) {
	row := map[string]any{"1_pick": 10.0, "1_win": 6.0, "5_pick": 100.0, "5_win": 40.0}
	if p, w := bracketRate(row, 5); p != 100 || w != 40 {
		t.Fatalf("bracket 5 = %v/%v", p, w)
	}
	if p, w := bracketRate(row, 0); p != 110 || w != 46 {
		t.Fatalf("all brackets = %v/%v", p, w)
	}
	if got := ratio(46, 110); got != 0.4182 {
		t.Fatalf("ratio = %v", got)
	}
	if got := ratio(1, 0); got != 0 {
		t.Fatalf("ratio with zero denominator = %v", got)
	}
}

func TestMatchWonAndRankTier(t *testing.T) {
	if !matchWon(3, true) || matchWon(3, false) || !matchWon(130, false) || matchWon(130, true) {
		t.Fatal("matchWon slot/side mapping wrong")
	}
	for tier, want := range map[int]string{54: "Legend 4", 80: "Immortal", 11: "Herald 1", 0: ""} {
		if got := rankTierLabel(tier); got != want {
			t.Errorf("rankTierLabel(%d) = %q, want %q", tier, got, want)
		}
	}
	if termSafe("a\x1b[31mb\nc") != "a[31mbc" {
		t.Fatalf("termSafe did not strip control characters: %q", termSafe("a\x1b[31mb\nc"))
	}
}

func TestBoolAndNumFieldOK(t *testing.T) {
	obj := map[string]any{"b_true": true, "b_false": false, "b_null": nil, "n_zero": float64(0), "n_null": nil, "n_str": "128"}
	if v, ok := boolField(obj, "b_true"); !ok || !v {
		t.Fatalf("boolField b_true = %v, %v", v, ok)
	}
	if v, ok := boolField(obj, "b_false"); !ok || v {
		t.Fatalf("boolField b_false = %v, %v", v, ok)
	}
	if _, ok := boolField(obj, "b_null"); ok {
		t.Fatalf("boolField b_null must be false")
	}
	if _, ok := boolField(obj, "missing"); ok {
		t.Fatalf("boolField missing must be false")
	}
	if v, ok := numFieldOK(obj, "n_zero"); !ok || v != 0 {
		t.Fatalf("numFieldOK n_zero = %v, %v", v, ok)
	}
	if v, ok := numFieldOK(obj, "n_str"); !ok || v != 128 {
		t.Fatalf("numFieldOK n_str = %v, %v", v, ok)
	}
	if _, ok := numFieldOK(obj, "n_null"); ok {
		t.Fatalf("numFieldOK n_null must be false")
	}
}
