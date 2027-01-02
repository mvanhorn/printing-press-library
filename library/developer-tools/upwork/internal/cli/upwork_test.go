// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import "testing"

func TestJobReports(t *testing.T) {
	raw := []byte(`{"jobs":[{"title":"Fix login","buyer":"Payment unverified","terms":"Hourly","proposals":"Less than 5"},{"terms":"Fixed-price","proposals":"5 to 10"},{"proposals":"50+"}]}`)
	for report, key := range map[string]string{"verification": "unverified", "contracts": "fixed", "repairs": "matched"} {
		r, err := analyzePage(report, raw)
		if err != nil || len(r["buckets"].(map[string][]card)[key]) != 1 {
			t.Fatal(report, r, err)
		}
	}
	r, _ := analyzePage("competition", raw)
	if *r["medianBoundedCeiling"].(*float64) != 7 || r["unknownOrOpenEnded"] != 1 {
		t.Fatal(r)
	}
	r, _ = analyzePage("connects", []byte(`{"requiredConnects":10,"availableConnects":0}`))
	if r["shortfall"] != 10 {
		t.Fatal(r)
	}
	r, _ = analyzePage("connects", []byte(`{}`))
	if r["sufficient"] != nil {
		t.Fatal(r)
	}
}
