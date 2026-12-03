package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/pinclicks/internal/cliutil/testenv"
)

func TestAnnotationAggregation(t *testing.T) {
	ks := []string{"one", "two"}
	data := [][]map[string]any{{{"position": 1, "visual_annotation": []any{"Self Care", "Calm"}}, {"position": 25, "visual_annotation": []any{"Calm"}}, {"position": 2, "visual_annotation": []any{"Focus"}}}, {{"position": 1, "visual_annotation": []any{"self care"}}, {"position": 20, "visual_annotation": []any{"Focus"}}, {"position": 10, "visual_annotation": []any{"Calm"}}}}
	count := aggregateAnnotations(ks, data, "count", 20)
	if count[0]["annotation"] != "Calm" {
		t.Fatalf("annotation top=%v", count[0]["annotation"])
	}
	if count[0]["share"] != float64(.5) {
		t.Fatalf("share top=%v", count[0]["share"])
	}
	if count[0]["keywords"] != 2 {
		t.Fatalf("keywords top=%v", count[0]["keywords"])
	}
	for _, r := range count {
		if r["annotation"] == "Self Care" && r["pins"] != 2 {
			t.Fatalf("case merge failed: %#v", r)
		}
	}
	pos := aggregateAnnotations(ks, data, "position", 20)
	if pos[0]["annotation"] == count[0]["annotation"] {
		t.Fatalf("position weight did not change order: %#v", pos)
	}
}
func TestAnnotationNoDataDenominator(t *testing.T) {
	rows := aggregateAnnotations([]string{"good", "empty"}, [][]map[string]any{{{"visual_annotation": []any{"A"}}, {"visual_annotation": []any{"A"}}}, {}}, "count", 10)
	if len(rows) != 1 {
		t.Fatalf("row count=%v", len(rows))
	}
	if rows[0]["share"] != float64(1) {
		t.Fatalf("share=%v type=%T", rows[0]["share"], rows[0]["share"])
	}
}
func TestPresenceDomainMatching(t *testing.T) {
	for _, tc := range []struct {
		pin, filter string
		want        bool
	}{{"gardenblog.com", "gardenblog", true}, {"www.gardenblog.com", "gardenblog.com", true}, {"gardenblog.com", "blog.com", false}, {"Uploaded by user", "user", false}} {
		if got := domainMatches(tc.pin, tc.filter); got != tc.want {
			t.Errorf("domainMatches(%q,%q)=%t", tc.pin, tc.filter, got)
		}
	}
}
func TestRankingsHistoryMovement(t *testing.T) {
	single := buildRankMovers(nil, []map[string]any{{"keyword": "same", "position": 5}}, true)
	if single[0]["position_before"] != nil || single[0]["change"] != nil || rankingsHistoryNote(1) == nil {
		t.Fatalf("single-snapshot history: %#v note=%v", single, rankingsHistoryNote(1))
	}
	if v := positionChange(5, 5); v != float64(0) {
		t.Fatalf("unchanged movement=%v", v)
	}
	missing := buildRankMovers([]map[string]any{{"keyword": "gone", "position": 3}}, []map[string]any{{"keyword": "here", "position": 4}}, false)
	for _, row := range missing {
		if row["keyword"] == "gone" && (row["position_now"] != nil || row["change"] != "missing") {
			t.Fatalf("missing rank row=%#v", row)
		}
	}
	for _, tc := range []struct {
		b, n any
		want any
	}{{12, 5, float64(7)}, {"Not Ranking", 3, "entered"}, {4, "Not Ranking", "dropped"}} {
		if got := positionChange(tc.b, tc.n); got != tc.want {
			t.Errorf("positionChange(%v,%v)=%v want %v", tc.b, tc.n, got, tc.want)
		}
	}
}

func TestAggregateAnnotationsExampleKeywordsSortedBeforeLimit(t *testing.T) {
	rows := aggregateAnnotations([]string{"z", "b", "d", "a", "c"}, [][]map[string]any{{{"visual_annotation": []any{"Garden"}}}, {{"visual_annotation": []any{"Garden"}}}, {{"visual_annotation": []any{"Garden"}}}, {{"visual_annotation": []any{"Garden"}}}, {{"visual_annotation": []any{"Garden"}}}}, "count", 10)
	want := []string{"a", "b", "c"}
	got := rows[0]["example_keywords"].([]string)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("examples=%v want %v", got, want)
	}
}

func TestIDStringAndMissingNumber(t *testing.T) {
	if got := idString(float64(902295127269)); got != "902295127269" {
		t.Fatal(got)
	}
	if got := idString(json.Number("902295127269")); got != "902295127269" {
		t.Fatal(got)
	}
	if got := idString(nil); got != "" {
		t.Fatal(got)
	}
	if got := number(nil); got != nil {
		t.Fatal(got)
	}
}
func TestOpportunityMetricsIgnoreNulls(t *testing.T) {
	m := opportunityMetrics([]map[string]any{{"total_saves": float64(1), "pin_score": float64(10), "pin_grade": float64(80)}, {"total_saves": nil, "pin_score": nil, "pin_grade": nil}, {"total_saves": float64(3), "pin_score": float64(20), "pin_grade": float64(70)}}, float64(40))
	if m["median_saves"] != 2.0 || m["median_pin_score"] != 15.0 || m["strong_pin_share"] != .5 || m["opportunity_score"] != 13.33 {
		t.Fatalf("metrics=%#v", m)
	}
	rows := []map[string]any{{"keyword": "a", "opportunity_score": nil}, {"keyword": "b", "opportunity_score": 2.0}}
	sortOpportunityRows(rows)
	if rows[0]["keyword"] != "b" {
		t.Fatalf("null score order: %#v", rows)
	}
}
func TestBriefCalculations(t *testing.T) {
	m := briefMetrics([]map[string]any{{"pin_grade": 95, "title": "abc", "domain": "Uploaded by user", "is_promoted": true}, {"pin_grade": 82, "title": "", "domain": "example.com"}, {"pin_grade": 55, "title": "12345", "domain": "example.com"}, {"pin_grade": nil, "title": "x", "domain": "Uploaded by user"}})
	g := m["grade_distribution"].(map[string]int)
	if g["90-100"] != 1 || g["80-89"] != 1 || g["<60"] != 1 || g["unknown"] != 1 {
		t.Fatal(g)
	}
	tl := m["title_length"].(map[string]any)
	if tl["min"] != 1.0 || tl["max"] != 5.0 || tl["empty_titles"] != 1 {
		t.Fatalf("title length %#v", tl)
	}
	if m["uploaded_share"] != .5 || len(m["top_domains"].([]map[string]any)) != 1 || m["top_domains"].([]map[string]any)[0]["domain"] != "example.com" {
		t.Fatalf("domain stats %#v", m)
	}
}
func TestGapRespectsThresholdAndPresentCase(t *testing.T) {
	shared, missing := pinAnnotationsGap([]string{"SELF care"}, []map[string]any{{"annotation": "self Care", "share": .9, "pins": 9}, {"annotation": "Calm", "share": .19, "pins": 2}, {"annotation": "Focus", "share": .4, "pins": 4}}, .2)
	if len(shared) != 1 || len(missing) != 1 || missing[0]["annotation"] != "Focus" {
		t.Fatalf("gap shared=%#v missing=%#v", shared, missing)
	}
}
func TestAccountDeltaSingleSnapshot(t *testing.T) {
	if d := accountPerformanceDelta(nil, nil); d == nil {
		t.Fatal("delta should be explicit with null fields")
	}
	baseline, delta := accountHistoryValues(nil, nil, false)
	if baseline != nil || delta != nil {
		t.Fatalf("single snapshot baseline=%v delta=%v", baseline, delta)
	}
}

func TestTranscendenceDryRunsAndRequiredInputs(t *testing.T) {
	cases := [][]string{{"annotations", "top", "--dry-run", "--json"}, {"annotations", "gap", "--dry-run", "--json"}, {"pins", "presence", "--dry-run", "--json"}, {"rankings", "history", "--dry-run", "--json"}, {"keywords", "opportunity", "--dry-run", "--json"}, {"accounts", "history", "--dry-run", "--json"}, {"pins", "brief", "--dry-run", "--json"}}
	for _, args := range cases {
		testenv.Isolate(t)
		cmd := RootCmd()
		cmd.SetArgs(args)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Execute(); err != nil {
			t.Errorf("%v dry run: %v", args, err)
			continue
		}
		var v map[string]any
		if err := json.Unmarshal(out.Bytes(), &v); err != nil || v["success"] != true || v["dry_run"] != true {
			t.Errorf("%v invalid dry-run JSON %q (%v)", args, out.String(), err)
		}
	}
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"annotations", "gap", "123", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "--keyword is required") {
		t.Fatalf("missing keyword error=%v", err)
	}
}

var _ = time.Second

func TestHasStubPin(t *testing.T) {
	stub := map[string]any{"id": "1"}
	full := map[string]any{"id": "2", "title": "Garden ideas", "saves": float64(3)}
	noTitleButAnnotated := map[string]any{"id": "3", "visual_annotation": []any{"Garden"}}
	if !hasStubPin([]map[string]any{full, stub}) {
		t.Fatal("stub record not detected")
	}
	if hasStubPin([]map[string]any{full, noTitleButAnnotated}) {
		t.Fatal("annotated record misclassified as stub")
	}
}
