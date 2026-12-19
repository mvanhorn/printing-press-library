// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestParseAmountHandlesNullAndStrings(t *testing.T) {
	if _, ok := parseAmount("null"); ok {
		t.Fatal("\"null\" must not parse as a number")
	}
	if v, ok := parseAmount("40809295870885.48"); !ok || v != 40809295870885.48 {
		t.Fatalf("parseAmount = %v, %v", v, ok)
	}
}

func TestFxMatchesAliasesAndSubstrings(t *testing.T) {
	cases := []struct {
		desc, country, currency, q string
		want                       bool
	}{
		{"Canada-Dollar", "Canada", "Dollar", "cad", true},
		{"Canada-Dollar", "Canada", "Dollar", "canada", true},
		{"Australia-Dollar", "Australia", "Dollar", "cad", false},
		{"Euro Zone-Euro", "Euro Zone", "Euro", "EUR", true},
		{"Japan-Yen", "Japan", "Yen", "yen", true},
	}
	for _, c := range cases {
		if got := fxMatches(c.desc, c.country, c.currency, c.q); got != c.want {
			t.Errorf("fxMatches(%q, %q) = %v, want %v", c.desc, c.q, got, c.want)
		}
	}
}

func TestResolveDateFlagRejectsBadDates(t *testing.T) {
	if _, err := resolveDateFlag("on", "2026-13-01"); err == nil {
		t.Fatal("expected invalid month to fail")
	}
	if _, err := resolveDateFlag("on", "12/01/2026"); err == nil {
		t.Fatal("expected non-ISO date to fail")
	}
	if d, err := resolveDateFlag("on", "2026-06-30"); err != nil || d != "2026-06-30" {
		t.Fatalf("resolveDateFlag = %q, %v", d, err)
	}
}

func TestCatalogKebab(t *testing.T) {
	if got := catalogKebab("/debt-to-the-penny/"); got != "debt-to-the-penny" {
		t.Fatalf("catalogKebab = %q", got)
	}
	if got := catalogKebab("operating_cash_balance"); got != "operating-cash-balance" {
		t.Fatalf("catalogKebab = %q", got)
	}
}
