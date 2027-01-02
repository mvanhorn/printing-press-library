// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// Every synced ChEMBL resource must have an identity mapping, and rows keyed
// on ChEMBL's resource-specific fields must survive an upsert and read back.
func TestChEMBLResourceIDOverridesStoreAndReadBack(t *testing.T) {
	synced := []string{"activity", "assay", "assay-class", "atc-class", "binding-site", "biotherapeutic", "cell-line", "compound-record", "document", "drug", "drug-indication", "drug-warning", "go-slim", "lookup", "mechanism", "metabolism", "molecule", "molecule-form", "organism", "protein-class", "release", "source", "structural-alert", "target", "target-component", "target-relation", "tissue", "xref-source"}
	for _, r := range synced {
		if resourceIDFieldOverrides[r] == "" {
			t.Errorf("no ID override for synced resource %q", r)
		}
	}

	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	cases := []struct {
		resource string
		items    []map[string]any
		wantID   string
	}{
		{"molecule", []map[string]any{{"molecule_chembl_id": "CHEMBL25", "pref_name": "ASPIRIN"}, {"molecule_chembl_id": "CHEMBL941", "pref_name": "IMATINIB"}}, "CHEMBL25"},
		{"target", []map[string]any{{"target_chembl_id": "CHEMBL203", "pref_name": "Epidermal growth factor receptor erbB1", "organism": "Homo sapiens"}}, "CHEMBL203"},
		{"assay", []map[string]any{{"assay_chembl_id": "CHEMBL615117", "description": "binding assay", "target_chembl_id": "CHEMBL203"}}, "CHEMBL615117"},
		{"activity", []map[string]any{{"activity_id": float64(31863), "molecule_chembl_id": "CHEMBL25", "target_chembl_id": "CHEMBL203", "pchembl_value": "6.1"}}, "31863"},
		{"target-relation", []map[string]any{
			{"target_chembl_id": "CHEMBL203", "related_target_chembl_id": "CHEMBL2095189", "relationship": "SUBSET OF"},
			{"target_chembl_id": "CHEMBL203", "related_target_chembl_id": "CHEMBL3137284", "relationship": "SUBSET OF"},
		}, ""},
	}
	for _, c := range cases {
		raw := make([]json.RawMessage, 0, len(c.items))
		for _, it := range c.items {
			b, _ := json.Marshal(it)
			raw = append(raw, b)
		}
		stored, extractFailures, _, err := s.UpsertBatchDetailed(c.resource, raw)
		if err != nil {
			t.Fatalf("%s upsert: %v", c.resource, err)
		}
		if stored != len(c.items) || extractFailures != 0 {
			t.Fatalf("%s: stored %d of %d, extract failures %d", c.resource, stored, len(c.items), extractFailures)
		}
		rows, err := s.List(c.resource, 10)
		if err != nil || len(rows) != len(c.items) {
			t.Fatalf("%s: list returned %d rows (err %v), want %d", c.resource, len(rows), err, len(c.items))
		}
		if c.wantID != "" {
			if got, err := s.Get(c.resource, c.wantID); err != nil || len(got) == 0 {
				t.Fatalf("%s: Get(%q) = %q, %v", c.resource, c.wantID, got, err)
			}
		}
	}
}
