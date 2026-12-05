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
		if err := emitRows(&buf, f, payload, rows); err != nil {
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
