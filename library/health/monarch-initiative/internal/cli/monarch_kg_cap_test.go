// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
)

// fakeKG serves an association table of total rows in pages.
type fakeKG struct{ total, calls int }

func (f *fakeKG) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	f.calls++
	limit, _ := strconv.Atoi(params["limit"])
	offset, _ := strconv.Atoi(params["offset"])
	page := kgAssocPage{Total: f.total, Items: []kgAssoc{}}
	for i := offset; i < f.total && i < offset+limit; i++ {
		page.Items = append(page.Items, kgAssoc{Subject: fmt.Sprintf("HGNC:%d", i), Object: "MONDO:1"})
	}
	return json.Marshal(page)
}

// A capped fetch must surface total > fetched so gene-panel can flag the
// panel as incomplete instead of presenting it as complete.
func TestKgAssocTableReportsCappedTotal(t *testing.T) {
	f := &fakeKG{total: genePanelFetchCap + 250}
	total, rows, err := kgAssocTable(context.Background(), f, "MONDO:1", kgCausalGene, genePanelFetchCap, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != genePanelFetchCap || total != genePanelFetchCap+250 || total <= len(rows) {
		t.Fatalf("got total=%d rows=%d, want total=%d rows=%d", total, len(rows), genePanelFetchCap+250, genePanelFetchCap)
	}
	f = &fakeKG{total: 42}
	total, rows, err = kgAssocTable(context.Background(), f, "MONDO:1", kgCausalGene, genePanelFetchCap, true)
	if err != nil || total != len(rows) || total != 42 {
		t.Fatalf("uncapped: total=%d rows=%d err=%v", total, len(rows), err)
	}
}

// Negated and Excluded-frequency phenotype rows must never enter a positive
// disease profile used by explain-match.
func TestExcludedRowsLeaveProfile(t *testing.T) {
	rows := []kgAssoc{
		{Subject: "MONDO:1", Object: "HP:1"},
		{Subject: "MONDO:1", Object: "HP:2", Negated: true},
		{Subject: "MONDO:1", Object: "HP:3", FrequencyQualifier: "HP:0040285"},
	}
	kept := []string{}
	for _, r := range rows {
		if !kgExcluded(r) {
			id, _ := kgOtherSide(r, "MONDO:1")
			kept = append(kept, id)
		}
	}
	if len(kept) != 1 || kept[0] != "HP:1" {
		t.Fatalf("kept %v, want [HP:1]", kept)
	}
}
