// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

func TestExpandRxRows(t *testing.T) {
	items := []nlm.Item{{
		"code":                "LIPITOR (Oral Pill)",
		"DISPLAY_NAME":        "LIPITOR (Oral Pill)",
		"STRENGTHS_AND_FORMS": []any{"10 mg Tab", "20 mg Tab "},
		"RXCUIS":              []any{"617314", "617318"},
		"SXDG_RXCUI":          "1177401",
	}}
	got := expandRxRows(items)
	want := []rxStrengthRow{
		{DisplayName: "LIPITOR (Oral Pill)", StrengthForm: "10 mg Tab", RXCUI: "617314", SXDGRXCUI: "1177401"},
		{DisplayName: "LIPITOR (Oral Pill)", StrengthForm: "20 mg Tab", RXCUI: "617318", SXDGRXCUI: "1177401"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if rows := expandRxRows(nil); rows == nil || len(rows) != 0 {
		t.Fatalf("empty input should give empty non-nil rows, got %#v", rows)
	}
}

func TestCrosswalkRowFrom(t *testing.T) {
	it := nlm.Item{
		"code":           "2143",
		"consumer_name":  "Diabetes mellitus (DM)",
		"term_icd9_code": "250.00",
		"icd10cm":        []any{map[string]any{"code": "E11.9", "name": "Type 2"}, map[string]any{"code": "S62.10?", "name": "Wrist fracture"}},
	}
	row := crosswalkRowFrom("conditions", it)
	if row.KeyID != "2143" || row.ICD9Code != "250.00" || len(row.ICD10CM) != 2 {
		t.Fatalf("row %+v", row)
	}
	if row.ICD10CM[0].NeedsEpisode || !row.ICD10CM[1].NeedsEpisode {
		t.Fatalf("needs_episode wrong: %+v", row.ICD10CM)
	}
}

func TestReadCodesFile(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "claims.csv")
	if err := os.WriteFile(csvPath, []byte("id,dx\n1,E11.9\n2, I10 \n3,\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readCodesFile(csvPath, "DX")
	if err != nil || !reflect.DeepEqual(got, []string{"E11.9", "I10"}) {
		t.Fatalf("got %v err %v", got, err)
	}
	if _, err := readCodesFile(csvPath, "missing"); err == nil || !strings.Contains(err.Error(), "column") {
		t.Fatalf("expected missing column error, got %v", err)
	}
	lines, err := readCodeLines(strings.NewReader("A\n\n B \n"))
	if err != nil || !reflect.DeepEqual(lines, []string{"A", "B"}) {
		t.Fatalf("lines %v err %v", lines, err)
	}
}

func TestLookupTableArg(t *testing.T) {
	if tb, err := lookupTableArg("ICD-10"); err != nil || tb.Command != "icd10cm" {
		t.Fatalf("got %v %v", tb, err)
	}
	if _, err := lookupTableArg("nope"); err == nil || !strings.Contains(err.Error(), "valid tables") {
		t.Fatalf("expected usage error, got %v", err)
	}
}

func TestNLMItemsData(t *testing.T) {
	env := json.RawMessage(`{"table":"icd10cm","total":2,"returned":2,"total_capped":false,"items":[{"code":"E11.9"},{"code":"E10.9"}]}`)
	got := nlmItemsData(env)
	var rows []map[string]any
	if err := json.Unmarshal(got, &rows); err != nil || len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %s (%v)", got, err)
	}
	other := json.RawMessage(`[{"AnswerStringID":"LA1"}]`)
	if string(nlmItemsData(other)) != string(other) {
		t.Fatalf("non-envelope payload must pass through unchanged")
	}
}

func TestNLMHasPrefixUCUMCaseSensitive(t *testing.T) {
	ucum, _ := nlm.Lookup("ucum")
	if nlmHasPrefix(ucum, "Mg", "mg") {
		t.Fatal("ucum prefix must be case-sensitive (Mg is not mg)")
	}
	if !nlmHasPrefix(ucum, "mg/dL", "mg") {
		t.Fatal("ucum prefix should match same case")
	}
	icd, _ := nlm.Lookup("icd10cm")
	if !nlmHasPrefix(icd, "E11.9", "e11") {
		t.Fatal("icd10cm prefix should be case-insensitive")
	}
}

func TestNLMRowSelect(t *testing.T) {
	env := json.RawMessage(`{"table":"icd10cm","total":1,"items":[{"code":"E11.9","name":"x"}]}`)
	if got := nlmRowSelect(env, "items.code, items.name"); got != "code,name" {
		t.Fatalf("got %q", got)
	}
	raw := json.RawMessage(`[{"code":"a"}]`)
	if got := nlmRowSelect(raw, "items.code"); got != "items.code" {
		t.Fatalf("non-envelope selectors must be unchanged, got %q", got)
	}
}
