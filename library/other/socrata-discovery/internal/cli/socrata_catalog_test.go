// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

type fakeCatalog struct {
	total int
	calls []map[string]string
}

func (f *fakeCatalog) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	f.calls = append(f.calls, params)
	var offset, limit int
	fmt.Sscan(params["offset"], &offset)
	fmt.Sscan(params["limit"], &limit)
	var results []map[string]any
	for i := offset; i < offset+limit && i < f.total; i++ {
		results = append(results, map[string]any{"resource": map[string]any{"id": fmt.Sprintf("a%03d-0000", i)}})
	}
	return json.Marshal(map[string]any{"results": results, "resultSetSize": f.total})
}

func TestFetchCatalogStopsAtMaxAndLastPage(t *testing.T) {
	f := &fakeCatalog{total: 250}
	got, total, truncated, err := fetchCatalog(context.Background(), f, map[string]string{"q": "x"}, 150)
	if err != nil || len(got) != 150 || total != 250 || !truncated {
		t.Fatalf("got %d results total=%d truncated=%v err=%v", len(got), total, truncated, err)
	}
	f = &fakeCatalog{total: 120}
	got, _, truncated, err = fetchCatalog(context.Background(), f, nil, 500)
	if err != nil || len(got) != 120 || truncated || len(f.calls) != 2 {
		t.Fatalf("got %d results truncated=%v calls=%d err=%v", len(got), truncated, len(f.calls), err)
	}
}

func TestParseAge(t *testing.T) {
	cases := map[string]time.Duration{"365d": 365 * 24 * time.Hour, "2w": 14 * 24 * time.Hour, "36h": 36 * time.Hour, "1y": 365 * 24 * time.Hour}
	for in, want := range cases {
		got, err := parseAge(in)
		if err != nil || got != want {
			t.Fatalf("parseAge(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "-3d"} {
		if _, err := parseAge(bad); err == nil {
			t.Fatalf("parseAge(%q) should fail", bad)
		}
	}
}

func TestNormalizeHelpers(t *testing.T) {
	if d, err := normalizeDomain("https://Data.CityOfChicago.org/browse"); err != nil || d != "data.cityofchicago.org" {
		t.Fatalf("normalizeDomain = %q, %v", d, err)
	}
	if _, err := normalizeDomain("chicago"); err == nil {
		t.Fatal("bare word should not be a domain")
	}
	ids, err := normalizeAssetIDs([]string{"IJZP-Q8T2,x2n5-8w5q", "ijzp-q8t2"})
	if err != nil || len(ids) != 2 {
		t.Fatalf("normalizeAssetIDs = %v, %v", ids, err)
	}
	if _, err := normalizeAssetIDs([]string{"not-an-id"}); err == nil {
		t.Fatal("invalid id should fail")
	}
}

func asset(id, domain string, views float64, fields, types []string, updated string) catalogResult {
	var r catalogResult
	r.Resource.ID = id
	r.Resource.Name = id
	r.Resource.PageViews.Total = views
	r.Resource.PageViews.LastMonth = views
	r.Resource.ColumnsFieldName = fields
	r.Resource.ColumnsName = fields
	r.Resource.ColumnsDatatype = types
	r.Resource.DataUpdatedAt = updated
	r.Metadata.Domain = domain
	return r
}

func TestGroupMatchShareStale(t *testing.T) {
	rs := []catalogResult{
		asset("aaaa-0001", "a.gov", 10, []string{"latitude", "zip_code"}, []string{"Number", "Text"}, "2020-01-01T00:00:00Z"),
		asset("aaaa-0002", "a.gov", 50, []string{"latitude"}, []string{"Number"}, "2026-12-01T00:00:00Z"),
		asset("bbbb-0001", "b.gov", 99, []string{"Latitude", "ZIP Code"}, []string{"Text", "Text"}, "2019-01-01T00:00:00Z"),
	}
	groups := groupByPortal(rs)
	if len(groups) != 2 || groups[0].Domain != "a.gov" || groups[0].Count != 2 || groups[0].TopAsset.ID != "aaaa-0002" {
		t.Fatalf("groupByPortal = %+v", groups)
	}
	if m := matchColumns(rs[0], []string{"latitude", "zip_code"}); len(m) != 2 {
		t.Fatalf("matchColumns all = %+v", m)
	}
	if m := matchColumns(rs[1], []string{"latitude", "zip_code"}); m != nil {
		t.Fatalf("matchColumns missing column should be nil, got %+v", m)
	}
	shared := sharedColumns([]catalogResult{rs[0], rs[2]})
	if len(shared) != 2 {
		t.Fatalf("sharedColumns = %+v", shared)
	}
	mismatch := 0
	for _, s := range shared {
		if s.TypeMismatch {
			mismatch++
		}
	}
	if mismatch != 1 {
		t.Fatalf("expected one type mismatch (latitude Number vs Text), got %+v", shared)
	}
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	stale := staleAssets(rs, now.Add(-365*24*time.Hour), now)
	if len(stale) != 2 || stale[0].ID != "bbbb-0001" {
		t.Fatalf("staleAssets = %+v", stale)
	}
}
