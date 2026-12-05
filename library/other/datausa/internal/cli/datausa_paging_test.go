// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written tests for Tesseract paging and place trend gaps.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
)

// fakeTesseract serves rows 0..total-1 using the packed limit=size,offset form.
type fakeTesseract struct {
	total     int
	itemsKey  string
	pageBlock bool
	calls     []string
}

func (f *fakeTesseract) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	f.calls = append(f.calls, params["limit"])
	size, offset, err := parseTesseractLimit(params["limit"])
	if err != nil {
		return nil, err
	}
	items := []map[string]int{}
	for i := offset; i < f.total && i < offset+size; i++ {
		items = append(items, map[string]int{"n": i})
	}
	body := map[string]any{f.itemsKey: items, "columns": []string{"n"}}
	if f.pageBlock {
		body["page"] = tesseractPage{Limit: size, Offset: offset, Total: f.total}
	}
	return json.Marshal(body)
}

func decodeWalk(t *testing.T, raw json.RawMessage, key string) ([]map[string]int, *tesseractPage) {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	var items []map[string]int
	if err := json.Unmarshal(obj[key], &items); err != nil {
		t.Fatal(err)
	}
	var page *tesseractPage
	if v, ok := obj["page"]; ok {
		page = &tesseractPage{}
		_ = json.Unmarshal(v, page)
	}
	return items, page
}

func TestParseTesseractLimit(t *testing.T) {
	cases := []struct {
		in           string
		size, offset int
		bad          bool
	}{{"", 0, 0, false}, {"10", 10, 0, false}, {"10,20", 10, 20, false}, {" 5 , 7 ", 5, 7, false}, {"x", 0, 0, true}, {"10,-1", 0, 0, true}}
	for _, c := range cases {
		s, o, err := parseTesseractLimit(c.in)
		if (err != nil) != c.bad || (!c.bad && (s != c.size || o != c.offset)) {
			t.Errorf("parseTesseractLimit(%q) = %d,%d,%v", c.in, s, o, err)
		}
	}
}

func TestWalkTesseractPagesDataUsesPageTotal(t *testing.T) {
	f := &fakeTesseract{total: 25, itemsKey: "data", pageBlock: true}
	raw, err := walkTesseractPages(context.Background(), f, "/tesseract/data.jsonrecords", map[string]string{"limit": "10", "cube": "c"}, "data")
	if err != nil {
		t.Fatal(err)
	}
	items, page := decodeWalk(t, raw, "data")
	if len(items) != 25 || items[24]["n"] != 24 {
		t.Fatalf("got %d items, want 25 in order", len(items))
	}
	if fmt.Sprint(f.calls) != "[10,0 10,10 10,20]" {
		t.Fatalf("limit sequence = %v", f.calls)
	}
	if page == nil || page.Total != 25 || page.Offset != 0 || page.Limit != 25 {
		t.Fatalf("page = %+v", page)
	}
	meta := map[string]any{}
	tesseractPageMetaMap(*page, len(items), meta)
	if meta["has_more"] != false {
		t.Fatalf("has_more after full walk = %v", meta["has_more"])
	}
}

func TestWalkTesseractPagesStartsAtOffset(t *testing.T) {
	f := &fakeTesseract{total: 12, itemsKey: "data", pageBlock: true}
	raw, err := walkTesseractPages(context.Background(), f, "/p", map[string]string{"limit": "5,4"}, "data")
	if err != nil {
		t.Fatal(err)
	}
	items, page := decodeWalk(t, raw, "data")
	if len(items) != 8 || items[0]["n"] != 4 {
		t.Fatalf("got %d items starting at %v", len(items), items[0])
	}
	if page.Offset != 4 || page.Total != 12 {
		t.Fatalf("page = %+v", page)
	}
}

func TestWalkTesseractPagesMembersStopsOnShortPage(t *testing.T) {
	f := &fakeTesseract{total: 7, itemsKey: "members"}
	raw, err := walkTesseractPages(context.Background(), f, "/tesseract/members", map[string]string{"limit": "3"}, "members")
	if err != nil {
		t.Fatal(err)
	}
	items, page := decodeWalk(t, raw, "members")
	if len(items) != 7 || page != nil {
		t.Fatalf("got %d items, page %+v", len(items), page)
	}
	if fmt.Sprint(f.calls) != "[3,0 3,3 3,6]" {
		t.Fatalf("limit sequence = %v", f.calls)
	}
}

func TestWalkTesseractPagesExactMultipleWithoutPageBlock(t *testing.T) {
	f := &fakeTesseract{total: 6, itemsKey: "members"}
	raw, err := walkTesseractPages(context.Background(), f, "/p", map[string]string{"limit": "3"}, "members")
	if err != nil {
		t.Fatal(err)
	}
	items, _ := decodeWalk(t, raw, "members")
	if len(items) != 6 || len(f.calls) != 3 {
		t.Fatalf("got %d items in %d calls", len(items), len(f.calls))
	}
}

func fp(v float64) *float64 { return &v }

func TestBuildTrendLabelsGapsAndSkipsNoYears(t *testing.T) {
	pts, first, last, missing, total, cagr := buildTrend([]trendPoint{
		{Year: 2024, Value: fp(121)},
		{Year: 2021, Value: fp(100)},
		{Year: 2023, Value: nil},
		{Year: 2022, Value: fp(110)},
	})
	if first != 2021 || last != 2024 {
		t.Fatalf("span %d-%d", first, last)
	}
	if fmt.Sprint(missing) != "[2023]" {
		t.Fatalf("missing = %v", missing)
	}
	if len(pts) != 4 || !pts[2].Missing || pts[2].Year != 2023 {
		t.Fatalf("null year not kept as missing: %+v", pts)
	}
	y22 := pts[1]
	if y22.SpanYears != 1 || y22.YoYPct == nil || *y22.YoYPct != 10 {
		t.Fatalf("2022 yoy = %+v", y22)
	}
	y24 := pts[3]
	if y24.SpanYears != 2 || y24.YoYPct != nil || y24.YoYChange != nil {
		t.Fatalf("2024 across a gap must not be YoY: %+v", y24)
	}
	if *y24.ChangePct != 10 || *y24.AnnualizedPct != 4.88 {
		t.Fatalf("2024 change %v annualized %v", *y24.ChangePct, *y24.AnnualizedPct)
	}
	if got := trendChangeLabel(y24); got != "+10.00% over 2y (+4.88%/yr)" {
		t.Fatalf("label = %q", got)
	}
	if *total != 21 || *cagr != 6.56 {
		t.Fatalf("total %v cagr %v", *total, *cagr)
	}
}

func TestBuildTrendAbsentYearIsMissing(t *testing.T) {
	_, _, _, missing, _, _ := buildTrend([]trendPoint{{Year: 2018, Value: fp(1)}, {Year: 2021, Value: fp(2)}})
	if fmt.Sprint(missing) != "[2019 2020]" {
		t.Fatalf("missing = %v", missing)
	}
}

func TestBuildTrendNoValues(t *testing.T) {
	pts, first, _, missing, total, _ := buildTrend([]trendPoint{{Year: 2020}})
	if first != 0 || total != nil || len(missing) != 0 || !pts[0].Missing {
		t.Fatalf("unexpected %+v %d %v", pts, first, missing)
	}
}
