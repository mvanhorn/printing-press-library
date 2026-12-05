// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"reflect"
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
