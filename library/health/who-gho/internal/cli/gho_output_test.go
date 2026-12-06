// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"strings"
	"testing"
)

// --csv and --plain must export one record per prepared row, not the nested
// answer object (which would collapse into a single row of JSON arrays).
func TestEmitRowsExportsRowsForCSVAndPlain(t *testing.T) {
	payload := map[string]any{"indicator": "X", "results": []any{1, 2}, "other_series": []string{"SEX_MLE"}}
	rows := []map[string]any{{"country": "JPN", "value": 84.5}, {"country": "USA", "value": 76.4}}
	for _, f := range []*rootFlags{{csv: true}, {plain: true}} {
		var buf bytes.Buffer
		if err := emitRows(&buf, f, payload, rows, rows); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		if !strings.Contains(out, "JPN") || !strings.Contains(out, "USA") {
			t.Fatalf("rows missing from export: %q", out)
		}
		if strings.Contains(out, "other_series") || strings.Contains(out, "[") {
			t.Fatalf("export leaked the answer object: %q", out)
		}
		if f.csv && len(strings.Split(strings.TrimSpace(out), "\n")) != 3 {
			t.Fatalf("csv should be header + 2 rows, got %q", out)
		}
	}
}

// Terminal compare output must include every year in the window, not only
// first/latest/change.
func TestRenderComparisonShowsYearTable(t *testing.T) {
	rows := []ghoFact{fact("USA", 2010, "", 78), fact("USA", 2015, "", 78.7), fact("USA", 2020, "", 77), fact("GBR", 2010, "", 80), fact("GBR", 2020, "", 81)}
	codes := []string{"USA", "GBR", "FRA"}
	summaries, table, missing := buildComparison(rows, codes, nil)
	var buf bytes.Buffer
	if err := renderComparison(&buf, "WHOSIS_000001", "SEX_BTSX", summaries, table, codes, missing); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"By year:", "YEAR", "2015", "78.7", "no data for: FRA"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	// GBR has no 2015 value: the cell is a dash, and FRA (no data) gets no column.
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "2015") && !strings.Contains(line, "-") {
			t.Fatalf("2015 row should mark the missing GBR value: %q", line)
		}
		if strings.HasPrefix(line, "YEAR") && strings.Contains(line, "FRA") {
			t.Fatalf("country without data should not get a column: %q", line)
		}
	}
}

// facts --csv --select must resolve against the full exported factRow fields,
// not the condensed terminal table (which has no numeric_value).
func TestFactsCSVSelectKeepsNumericValue(t *testing.T) {
	v, lo, hi := 84.5, 84.2, 84.8
	out := []factRow{{SpatialType: "COUNTRY", Spatial: "JPN", Region: "WPR", Year: 2021, Dim1: "SEX_BTSX", Value: "84.5 [84.2-84.8]", Numeric: &v, Low: &lo, High: &hi}}
	table := []map[string]any{{"spatial": "JPN", "year": 2021, "series": "SEX_BTSX", "value": "84.5 [84.2-84.8]"}}
	var buf bytes.Buffer
	if err := emitRows(&buf, &rootFlags{csv: true, selectFields: "spatial,year,numeric_value"}, out, table, out); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, "numeric_value") || !strings.Contains(got, "84.5") || !strings.Contains(got, "JPN") {
		t.Fatalf("facts csv lost numeric_value: %q", got)
	}
	// Without --select, the export keeps the full record (bounds, region, dimensions).
	buf.Reset()
	if err := emitRows(&buf, &rootFlags{csv: true}, out, table, out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"low", "high", "region", "dim1", "84.2", "WPR"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("facts csv missing %q: %q", want, buf.String())
		}
	}
}

// A nil export slice still produces an empty export, not a literal null.
func TestEmitRowsNilExport(t *testing.T) {
	var buf bytes.Buffer
	var none []rankEntry
	if err := emitRows(&buf, &rootFlags{csv: true}, nil, nil, none); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "null") {
		t.Fatalf("nil export printed null: %q", buf.String())
	}
}
