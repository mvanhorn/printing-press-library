// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import "testing"

func TestGroupReports(t *testing.T) {
	raw := []byte(`{"posts":[{"text":"Help with plugins plugin","url":"a"},{"text":"plugin","url":"b"},{"text":"plugin","url":"a"}],"groups":[{"summary":"Private group"}],"comments":[{"text":"why?"}],"rules":"No spam"}`)
	for report, key := range map[string]string{"questions": "questionMark", "audience": "private", "requests": "matched"} {
		r, err := analyzePage(report, raw)
		if err != nil || len(r["buckets"].(map[string][]card)[key]) != 1 {
			t.Fatal(report, r, err)
		}
	}
	r, _ := analyzePage("recurring", raw)
	if r["recurring"].(map[string]int)["plugin"] != 2 {
		t.Fatal(r)
	}
	r, _ = analyzePage("restrictions", raw)
	if len(r["highlighted"].([]string)) != 1 {
		t.Fatal(r)
	}
}
