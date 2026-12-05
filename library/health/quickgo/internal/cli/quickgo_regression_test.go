// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
)

// gene shared P04637 UniProtKB:P04637 must count one gene, not two.
func TestQgDedupeGenesNormalizesPrefixAndCase(t *testing.T) {
	got := qgDedupeGenes([]string{"P04637", "UniProtKB:P04637", "p04637", "P38398", "UniProtKB:P38398"})
	want := []string{"P04637", "P38398"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("qgDedupeGenes = %v, want %v", got, want)
	}
	if n := len(qgDedupeGenes([]string{"P04637", "UniProtKB:P04637"})); n >= 2 {
		t.Fatalf("one gene spelled two ways counted as %d genes; gene shared --min 2 would match it", n)
	}
}

// A secondary-ID input (GO:0006917) resolves to GO:0006915, which QuickGO
// lists among its own ancestors; lineage must drop it.
func TestQgLineageIsSelfUsesResolvedPrimary(t *testing.T) {
	if !qgLineageIsSelf("GO:0006915", "GO:0006917", "GO:0006915") {
		t.Fatal("resolved primary ID of a secondary input was not treated as self")
	}
	if !qgLineageIsSelf("GO:0006915", "GO:0006915", "GO:0006915") {
		t.Fatal("primary input not treated as self")
	}
	if qgLineageIsSelf("GO:0008150", "GO:0006917", "GO:0006915") {
		t.Fatal("a real ancestor was treated as self")
	}
}

// QuickGO envelopes report numberOfHits plus pageInfo{total=pages}; the
// pagination loop must see a total above page 1's row count.
func TestReportedCollectionTotalReadsQuickGOEnvelope(t *testing.T) {
	parse := func(s string) map[string]json.RawMessage {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	withHits := parse(`{"numberOfHits":352,"results":[{},{}],"pageInfo":{"resultsPerPage":2,"current":1,"total":176}}`)
	if got := reportedCollectionTotal(withHits); got != 352 {
		t.Fatalf("numberOfHits total = %d, want 352", got)
	}
	pageInfoOnly := parse(`{"results":[{},{}],"pageInfo":{"resultsPerPage":2,"current":1,"total":176}}`)
	if got := reportedCollectionTotal(pageInfoOnly); got <= 2 {
		t.Fatalf("pageInfo-only total = %d, want > first page size so paging continues", got)
	}
	if !envelopeMetadataKeys["numberOfHits"] || !envelopeMetadataKeys["pageInfo"] {
		t.Fatal("numberOfHits/pageInfo not registered as envelope metadata")
	}
}

// qgPage builds a QuickGO-shaped page: n result rows plus numberOfHits/pageInfo.
func qgPage(t *testing.T, n, hits, rpp, current int, withHits bool) json.RawMessage {
	t.Helper()
	rows := make([]map[string]string, n)
	for i := range rows {
		rows[i] = map[string]string{"id": "GO:" + strconv.Itoa(current*1000+i)}
	}
	pages := (hits + rpp - 1) / rpp
	body := map[string]any{"results": rows, "pageInfo": map[string]int{"resultsPerPage": rpp, "current": current, "total": pages}}
	if withHits {
		body["numberOfHits"] = hits
	}
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func qgPageFields(t *testing.T, data json.RawMessage, page, limit int) listPageFields {
	t.Helper()
	params := map[string]string{"page": strconv.Itoa(page), "limit": strconv.Itoa(limit)}
	f, _, ok := pageFieldsFrom(data, "", "", "page", "page", "limit", params, "/ontology/go/search")
	if !ok {
		t.Fatal("pageFieldsFrom did not parse a QuickGO page")
	}
	return f
}

// Single-page metadata against QuickGO's real shapes (352 hits for
// "apoptosis"): mid page continues, last page and exact multiples stop.
func TestQuickGOSinglePageHasMore(t *testing.T) {
	cases := []struct {
		name                 string
		n, hits, limit, page int
		wantMore             bool
		wantNext             string
	}{
		{"mid page", 100, 352, 100, 2, true, "3"},
		{"short last page", 52, 352, 100, 4, false, ""},
		{"exact multiple last page", 88, 352, 88, 4, false, ""},
		{"exact multiple mid page", 88, 352, 88, 3, true, "4"},
		{"single exact page", 352, 352, 352, 1, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := qgPageFields(t, qgPage(t, tc.n, tc.hits, tc.limit, tc.page, true), tc.page, tc.limit)
			if f.HasMore != tc.wantMore || f.NextCursor != tc.wantNext {
				t.Fatalf("has_more=%v next=%q, want has_more=%v next=%q", f.HasMore, f.NextCursor, tc.wantMore, tc.wantNext)
			}
			if !f.CountSet || f.Count != tc.hits {
				t.Fatalf("count=%d (set=%v), want numberOfHits %d", f.Count, f.CountSet, tc.hits)
			}
		})
	}
}

// The --all walker must stop on QuickGO's last page; on an exact multiple a
// phantom next page returns HTTP 400 and would fail the whole walk.
func TestQuickGOWalkStopsAtLastPage(t *testing.T) {
	parse := func(b json.RawMessage) map[string]json.RawMessage {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	cases := []struct {
		name                  string
		n, hits, rpp, current int
		fetched               int
		withHits, wantDone    bool
	}{
		{"exact multiple last page", 88, 352, 88, 4, 352, true, true},
		{"exact multiple mid page", 88, 352, 88, 3, 264, true, false},
		{"short last page", 52, 352, 100, 4, 352, true, true},
		{"mid page", 100, 352, 100, 2, 200, true, false},
		{"pageInfo only last page", 88, 352, 88, 4, 352, false, true},
		{"pageInfo only mid page", 88, 352, 88, 2, 176, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obj := parse(qgPage(t, tc.n, tc.hits, tc.rpp, tc.current, tc.withHits))
			total := reportedCollectionTotal(obj)
			if got := collectionWalkComplete(obj, total, tc.fetched); got != tc.wantDone {
				t.Fatalf("collectionWalkComplete=%v (total=%d fetched=%d), want %v", got, total, tc.fetched, tc.wantDone)
			}
			if tc.wantDone && total != tc.hits {
				t.Fatalf("last-page total=%d, want %d", total, tc.hits)
			}
		})
	}
}
