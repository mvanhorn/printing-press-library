// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package nlm

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		name     string
		table    string
		params   map[string]string
		raw      string
		wantOK   bool
		wantLen  int
		wantItem Item
	}{
		{"icd10cm default df", "icd10cm", nil, `[487,["E11.9"],null,[["E11.9","Type 2 diabetes"]]]`, true, 1, Item{"code": "E11.9", "name": "Type 2 diabetes"}},
		{"rxterms extras", "rxterms", map[string]string{"df": "DISPLAY_NAME"}, `[1,["LIPITOR (Oral Pill)"],{"RXCUIS":[["617314"]]},[["LIPITOR (Oral Pill)"]]]`, true, 1, Item{"code": "LIPITOR (Oral Pill)", "DISPLAY_NAME": "LIPITOR (Oral Pill)", "RXCUIS": []any{"617314"}}},
		{"dotted df key", "npi-idv", map[string]string{"df": "NPI,name.full"}, `[1,["1"],null,[["1","SMITH"]]]`, true, 1, Item{"code": "1", "NPI": "1", "name_full": "SMITH"}},
		{"code systems", "ncbi-genes", map[string]string{"df": "Symbol"}, `[1,["672"],null,[["BRCA1"]],["NCBI-gene code"]]`, true, 1, Item{"code": "672", "Symbol": "BRCA1", "code_system": "NCBI-gene code"}},
		{"extra display column", "icd10cm", map[string]string{"df": "name"}, `[1,["A"],null,[["n","x"]]]`, true, 1, Item{"code": "A", "name": "n", "display_1": "x"}},
		{"custom cf keeps code column", "icd10cm", map[string]string{"cf": "name", "df": "code,name"}, `[1,["Type 2 diabetes"],null,[["E11.9","Type 2 diabetes"]]]`, true, 1, Item{"code": "Type 2 diabetes", "code_column": "E11.9", "name": "Type 2 diabetes"}},
		{"default cf drops duplicate code column", "icd10cm", map[string]string{"df": "code,name"}, `[1,["E11.9"],null,[["E11.9","Type 2 diabetes"]]]`, true, 1, Item{"code": "E11.9", "name": "Type 2 diabetes"}},
		{"empty", "icd10cm", nil, `[0,[],null,[]]`, true, 0, nil},
		{"not positional", "icd10cm", nil, `{"a":1}`, false, 0, nil},
		{"short array", "icd10cm", nil, `[1,2]`, false, 0, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, ok := Normalize(tc.table, tc.params, []byte(tc.raw))
			if ok != tc.wantOK {
				t.Fatalf("ok=%v want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if len(res.Items) != tc.wantLen {
				t.Fatalf("items=%d want %d", len(res.Items), tc.wantLen)
			}
			if tc.wantItem != nil && !reflect.DeepEqual(res.Items[0], tc.wantItem) {
				t.Fatalf("item=%v want %v", res.Items[0], tc.wantItem)
			}
		})
	}
}

func TestNormalizeTotalCapped(t *testing.T) {
	res, ok := Normalize("snps", nil, []byte(`[10000,["rs1"],null,[["rs1"]]]`))
	if !ok || !res.TotalCapped || res.Total != 10000 {
		t.Fatalf("got %+v", res)
	}
}

func TestNormalizeBody(t *testing.T) {
	out := NormalizeBody("/api/icd10cm/v3/search", map[string]string{"df": "code,name"}, []byte(`[1,["I10"],null,[["I10","Essential hypertension"]]]`))
	var res Result
	if err := json.Unmarshal(out, &res); err != nil || res.Table != "icd10cm" || res.Items[0]["name"] != "Essential hypertension" {
		t.Fatalf("got %s err %v", out, err)
	}
	raw := []byte(`[{"a":1}]`)
	if got := NormalizeBody("/loinc_answers", nil, raw); string(got) != string(raw) {
		t.Fatalf("non-search path changed: %s", got)
	}
}

func TestPrepareParams(t *testing.T) {
	got := PrepareParams("/api/npi_idv/v3/search", map[string]string{"terms": "x"})
	if got["df"] != "NPI,name.full,provider_type,addr_practice.full" || got["sf"] == "" || got["terms"] != "x" {
		t.Fatalf("got %v", got)
	}
	got = PrepareParams("/api/icd10cm/v3/search", map[string]string{"df": "name"})
	if got["df"] != "name" {
		t.Fatalf("caller df overwritten: %v", got)
	}
	in := map[string]string{"loinc_num": "1"}
	if got := PrepareParams("/loinc_answers", in); !reflect.DeepEqual(got, in) {
		t.Fatalf("non-search changed: %v", got)
	}
}

func TestLookup(t *testing.T) {
	for in, want := range map[string]string{"icd10cm": "icd10cm", "ICD-10": "icd10cm", "icd11_codes": "icd11", "loinc_items": "loinc", "npi": "npi-idv", "npi_org": "npi-org", "clinvar": "variants"} {
		got, ok := Lookup(in)
		if !ok || got.Command != want {
			t.Errorf("Lookup(%q)=%q,%v want %q", in, got.Command, ok, want)
		}
	}
	if _, ok := Lookup("nope"); ok {
		t.Error("Lookup(nope) should fail")
	}
	if len(Tables()) != 26 {
		t.Errorf("tables=%d want 26", len(Tables()))
	}
}

func TestTableForPath(t *testing.T) {
	if got, ok := TableForPath("/api/genes/v4/search?terms=a"); !ok || got.Command != "genes" {
		t.Fatalf("got %v %v", got, ok)
	}
	if _, ok := TableForPath("/api/genes/v3/search"); ok {
		t.Fatal("wrong version matched")
	}
}

func TestCandidateTables(t *testing.T) {
	tests := map[string]string{"E11.9": "icd10cm", "HP:0001250": "hpo", "rs7412": "snps", "2345-7": "loinc", "1578565222": "npi-idv", "A7505": "hcpcs", "250.00": "icd9cm-dx", "5A11": "icd11", "HGNC:1100": "genes"}
	for code, want := range tests {
		got := CandidateTables(code)
		if len(got) == 0 || got[0] != want {
			t.Errorf("CandidateTables(%q)=%v want first %q", code, got, want)
		}
	}
	if got := CandidateTables("hello world"); len(got) != 0 {
		t.Errorf("free text matched %v", got)
	}
}

func TestCodeVariants(t *testing.T) {
	tests := []struct {
		table, code string
		want        []string
	}{
		{"icd10cm", "e119", []string{"e119", "E119", "E11.9"}},
		{"icd10cm", "E11.9", []string{"E11.9"}},
		{"icd9cm-dx", "25000", []string{"25000", "250.00"}},
		{"icd9cm-dx", "E8889", []string{"E8889", "E888.9"}},
		{"icd9cm-sg", "4701", []string{"4701", "47.01"}},
		{"ucum", "mg/dL", []string{"mg/dL"}},
	}
	for _, tc := range tests {
		if got := CodeVariants(tc.table, tc.code); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("CodeVariants(%q,%q)=%v want %v", tc.table, tc.code, got, tc.want)
		}
	}
}

func TestExactQuery(t *testing.T) {
	if got := ExactQuery("code", `E11.9`); got != `code:"E11.9"` {
		t.Fatal(got)
	}
	if got := ExactQuery("id", `a"b\c`); got != `id:"a\"b\\c"` {
		t.Fatal(got)
	}
}

func TestItemName(t *testing.T) {
	tb, _ := Lookup("npi-idv")
	if got := (Item{"name_full": "SMITH"}).Name(tb); got != "SMITH" {
		t.Fatal(got)
	}
	tb, _ = Lookup("icd10cm")
	if got := (Item{"name": "X", "code": "A"}).Code(); got != "A" {
		t.Fatal(got)
	}
	if got := (Item{"name": "X"}).Name(tb); got != "X" {
		t.Fatal(got)
	}
}

func TestItemDisplayCodeAndTrim(t *testing.T) {
	tb, _ := Lookup("icd9cm-dx")
	it := Item{"code": "25000", "code_dotted": "250.00", "long_name": " Diabetes mellitus "}
	if it.DisplayCode() != "250.00" {
		t.Fatalf("DisplayCode=%q", it.DisplayCode())
	}
	if it.Name(tb) != "Diabetes mellitus" {
		t.Fatalf("Name=%q", it.Name(tb))
	}
	if (Item{"code": "E11.9"}).DisplayCode() != "E11.9" {
		t.Fatal("plain code changed")
	}
}

func TestSameCode(t *testing.T) {
	ucum, _ := Lookup("ucum")
	if SameCode(ucum, Item{"code": "mg"}, "cs_code", "Mg") {
		t.Fatal("ucum must be case-sensitive")
	}
	if !SameCode(ucum, Item{"code": "mg"}, "cs_code", "mg") {
		t.Fatal("ucum exact match failed")
	}
	icd, _ := Lookup("icd10cm")
	if !SameCode(icd, Item{"code": "E11.9"}, "code", "e11.9") {
		t.Fatal("icd10 case-insensitive match failed")
	}
	dx, _ := Lookup("icd9cm-dx")
	if !SameCode(dx, Item{"code": "25000", "code_dotted": "250.00"}, "code_dotted", "250.00") {
		t.Fatal("icd9 dotted match failed")
	}
	if SameCode(icd, Item{"code": "E11.65"}, "code", "E11.6") {
		t.Fatal("partial code matched")
	}
}

func TestCandidateTablesICD9(t *testing.T) {
	for code, want := range map[string]string{"25000": "icd9cm-dx", "E8889": "icd9cm-dx", "V700": "icd9cm-dx", "V09.2": "icd9cm-dx", "v09.2": "icd9cm-dx", "V092": "icd9cm-dx", "V70.0": "icd9cm-dx", "V09.21": "icd9cm-dx", "250.00": "icd9cm-dx", "45.13": "icd9cm-sg"} {
		got := CandidateTables(code)
		found := false
		for _, g := range got {
			if g == want {
				found = true
			}
		}
		if !found {
			t.Errorf("CandidateTables(%q)=%v missing %q", code, got, want)
		}
	}
	for _, g := range CandidateTables("E119") {
		if g == "icd9cm-dx" {
			t.Errorf("E119 (ICD-10) should not be an ICD-9 E-code candidate")
		}
	}
}

func TestCandidateTablesICD9Negatives(t *testing.T) {
	for _, code := range []string{"V0", "V12345", "V1.2", "VV09.2", "25"} {
		for _, g := range CandidateTables(code) {
			if g == "icd9cm-dx" {
				t.Errorf("CandidateTables(%q) should not include icd9cm-dx", code)
			}
		}
	}
}

func TestCodeVariantsICD9VCode(t *testing.T) {
	if got := CodeVariants("icd9cm-dx", "V09.2"); got[len(got)-1] != "V09.2" {
		t.Fatalf("dotted V-code variants=%v", got)
	}
	if got := CodeVariants("icd9cm-dx", "v092"); got[len(got)-1] != "V09.2" {
		t.Fatalf("undotted V-code variants=%v", got)
	}
}
