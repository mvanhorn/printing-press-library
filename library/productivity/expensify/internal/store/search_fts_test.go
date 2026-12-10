// Copyright 2026 matt-van-horn. Licensed under Apache-2.0. See LICENSE.

// PATCH(fts-search-quotes-user-terms): regression guard for #1615.
// `expense search` passes user text to FTS5 MATCH; punctuation in that text
// must never be read as FTS5 query syntax.

package store

import (
	"path/filepath"
	"testing"
)

func TestFTSMatchQuery(t *testing.T) {
	cases := map[string]string{
		"coffee":         `"coffee"`,
		"Chick-fil-A":    `"Chick-fil-A"`,
		"  uber   eats ": `"uber" "eats"`,
		"starb*":         `"starb"*`,
		`say "hi"`:       `"say" """hi"""`,
		"client: acme":   `"client:" "acme"`,
		"café":           `"café"`,
		"-- ** ::":       "",
	}
	for in, want := range cases {
		if got := ftsMatchQuery(in); got != want {
			t.Errorf("ftsMatchQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearchExpensesTreatsPunctuationAsText(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	if !st.hasFTS() {
		t.Skip("FTS5 not available in this SQLite build")
	}
	for _, e := range []Expense{
		{TransactionID: "t1", Merchant: "Chick-fil-A", Date: "2026-07-01", Category: "Meals"},
		{TransactionID: "t2", Merchant: "Starbucks", Date: "2026-07-02", Comment: "client: acme"},
		{TransactionID: "t3", Merchant: "Uber", Date: "2026-07-03", Tag: "travel"},
		{TransactionID: "t4", Merchant: "Cafeteria Roma", Date: "2026-07-04"},
		{TransactionID: "t5", Merchant: "Café Nero", Date: "2026-07-05"},
	} {
		if err := st.UpsertExpense(e); err != nil {
			t.Fatalf("UpsertExpense(%s): %v", e.TransactionID, err)
		}
	}

	cases := []struct {
		query string
		want  []string
	}{
		{"Chick-fil-A", []string{"t1"}},
		{"chick fil a", []string{"t1"}},
		{"starb*", []string{"t2"}},
		{"client: acme", []string{"t2"}},
		{`"uber"`, []string{"t3"}},
		{"travel", []string{"t3"}},
		// A decomposed accent ("e" + U+0301) stays inside the word, as FTS5
		// keeps it at index time, so it still matches "Cafeteria".
		{"cafe" + string(rune(0x301)) + "teria", []string{"t4"}},
		{"café", []string{"t5"}},
		{"chick-fil", []string{"t1"}},
		{"-- ::", nil},
		{"nomatch", nil},
	}
	for _, tc := range cases {
		got, err := st.SearchExpenses(tc.query, map[string]string{})
		if err != nil {
			t.Errorf("SearchExpenses(%q) error: %v", tc.query, err)
			continue
		}
		var ids []string
		for _, e := range got {
			ids = append(ids, e.TransactionID)
		}
		if len(ids) != len(tc.want) {
			t.Errorf("SearchExpenses(%q) = %v, want %v", tc.query, ids, tc.want)
			continue
		}
		for i := range ids {
			if ids[i] != tc.want[i] {
				t.Errorf("SearchExpenses(%q) = %v, want %v", tc.query, ids, tc.want)
				break
			}
		}
	}
}
