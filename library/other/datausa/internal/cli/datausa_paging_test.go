// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written tests for Tesseract paging and place trend gaps.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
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
	raw, truncated, err := walkTesseractPages(context.Background(), f, "/tesseract/data.jsonrecords", map[string]string{"limit": "10", "cube": "c"}, "data")
	if err != nil || truncated {
		t.Fatal(err, truncated)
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
	raw, truncated, err := walkTesseractPages(context.Background(), f, "/p", map[string]string{"limit": "5,4"}, "data")
	if err != nil || truncated {
		t.Fatal(err, truncated)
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
	raw, truncated, err := walkTesseractPages(context.Background(), f, "/tesseract/members", map[string]string{"limit": "3"}, "members")
	if err != nil || truncated {
		t.Fatal(err, truncated)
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
	raw, truncated, err := walkTesseractPages(context.Background(), f, "/p", map[string]string{"limit": "3"}, "members")
	if err != nil || truncated {
		t.Fatal(err, truncated)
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

func withMaxPages(t *testing.T, n int) {
	t.Helper()
	old := tesseractMaxPages
	tesseractMaxPages = n
	t.Cleanup(func() { tesseractMaxPages = old })
}

func TestWalkTesseractPagesCapReportsTruncationWithPageBlock(t *testing.T) {
	withMaxPages(t, 2)
	f := &fakeTesseract{total: 25, itemsKey: "data", pageBlock: true}
	raw, truncated, err := walkTesseractPages(context.Background(), f, "/p", map[string]string{"limit": "10"}, "data")
	if err != nil || !truncated {
		t.Fatalf("truncated=%v err=%v, want truncated", truncated, err)
	}
	items, page := decodeWalk(t, raw, "data")
	if len(items) != 20 || page == nil || page.Total != 25 {
		t.Fatalf("items=%d page=%+v", len(items), page)
	}
	meta := map[string]any{}
	tesseractPageMetaMap(*page, len(items), meta)
	if meta["has_more"] != true || meta["next_limit"] != "20,20" {
		t.Fatalf("meta = %v", meta)
	}
}

func TestWalkTesseractPagesCapReportsTruncationWithoutPageBlock(t *testing.T) {
	withMaxPages(t, 2)
	f := &fakeTesseract{total: 10, itemsKey: "members"}
	raw, truncated, err := walkTesseractPages(context.Background(), f, "/p", map[string]string{"limit": "3"}, "members")
	if err != nil || !truncated {
		t.Fatalf("truncated=%v err=%v, want truncated", truncated, err)
	}
	var obj map[string]any
	_ = json.Unmarshal(raw, &obj)
	if obj["truncated"] != true || obj["next_limit"] != "3,6" {
		t.Fatalf("truncation markers missing: %v %v", obj["truncated"], obj["next_limit"])
	}
}

func TestReadTesseractAllWritesThroughAndWarns(t *testing.T) {
	type write struct {
		resource string
		path     string
		cube     string
		body     string
	}
	var writes []write
	old := tesseractCacheWrite
	tesseractCacheWrite = func(_ context.Context, r, p string, params map[string]string, d json.RawMessage) {
		writes = append(writes, write{r, p, params["cube"], string(d)})
	}
	t.Cleanup(func() { tesseractCacheWrite = old })

	f := &fakeTesseract{total: 5, itemsKey: "data", pageBlock: true}
	data, pageRaw, prov, err := readTesseractAll(context.Background(), f, &rootFlags{dataSource: "auto"}, "data", "/p", map[string]string{"limit": "2", "cube": "acs_yg_total_population_5"}, "data", "data", nil)
	if err != nil || prov.Source != "live" {
		t.Fatalf("err=%v prov=%+v", err, prov)
	}
	var rows []map[string]int
	if json.Unmarshal(data, &rows) != nil || len(rows) != 5 || pageRaw == nil {
		t.Fatalf("data = %s", data)
	}
	if len(writes) != 1 || writes[0].resource != "data" || writes[0].path != "/p" || writes[0].cube != "acs_yg_total_population_5" || writes[0].body != string(data) {
		t.Fatalf("write-through = %+v", writes)
	}

	writes = nil
	m := &fakeTesseract{total: 4, itemsKey: "members"}
	mdata, _, _, err := readTesseractAll(context.Background(), m, &rootFlags{dataSource: "auto"}, "members", "/m", map[string]string{"limit": "3"}, "members", "", nil)
	if err != nil || len(writes) != 1 || writes[0].resource != "members" || !strings.Contains(string(mdata), `"members":[`) {
		t.Fatalf("members write-through = %+v err=%v", writes, err)
	}

	writes = nil
	if _, _, _, err := readTesseractAll(context.Background(), f, &rootFlags{dataSource: "live"}, "data", "/p", map[string]string{"limit": "2"}, "data", "data", nil); err != nil || len(writes) != 0 {
		t.Fatalf("--data-source live must not write through: %+v err=%v", writes, err)
	}

	withMaxPages(t, 1)
	var warn bytes.Buffer
	if _, _, _, err := readTesseractAll(context.Background(), f, &rootFlags{dataSource: "auto"}, "data", "/p", map[string]string{"limit": "2"}, "data", "data", &warn); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warn.String(), "incomplete (has_more=true)") {
		t.Fatalf("no truncation warning: %q", warn.String())
	}
}

// failingTesseract serves page 1, then fails every later page with a network
// error, the case where auto mode used to fall back to a single-page read.
type failingTesseract struct {
	fakeTesseract
}

func (f *failingTesseract) Get(ctx context.Context, path string, params map[string]string) (json.RawMessage, error) {
	if len(f.calls) >= 1 {
		f.calls = append(f.calls, params["limit"])
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	}
	return f.fakeTesseract.Get(ctx, path, params)
}

func TestReadTesseractAllPageTwoFailureIsAnError(t *testing.T) {
	var writes int
	old := tesseractCacheWrite
	tesseractCacheWrite = func(context.Context, string, string, map[string]string, json.RawMessage) { writes++ }
	t.Cleanup(func() { tesseractCacheWrite = old })

	for _, tc := range []struct{ key, resp string }{{"data", "data"}, {"members", ""}} {
		f := &failingTesseract{fakeTesseract{total: 25, itemsKey: tc.key, pageBlock: tc.key == "data"}}
		data, pageRaw, prov, err := readTesseractAll(context.Background(), f, &rootFlags{dataSource: "auto"}, tc.key, "/p", map[string]string{"limit": "10"}, tc.key, tc.resp, nil)
		if err == nil {
			t.Fatalf("%s: page 2 failure reported success with %s", tc.key, data)
		}
		if data != nil || pageRaw != nil || prov.Source != "" {
			t.Fatalf("%s: returned a partial result: data=%s prov=%+v", tc.key, data, prov)
		}
		if !strings.Contains(err.Error(), "stopped before reading every page") {
			t.Fatalf("%s: error does not say the read was incomplete: %v", tc.key, err)
		}
		if fmt.Sprint(f.calls) != "[10,0 10,10]" {
			t.Fatalf("%s: unexpected requests %v", tc.key, f.calls)
		}
	}
	if writes != 0 {
		t.Fatalf("partial walk was written to the store %d times", writes)
	}
}
