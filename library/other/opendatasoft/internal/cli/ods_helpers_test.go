// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestODSQLIdentifiers(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"popultion > 1000000", []string{"popultion"}},
		{`name = "Paris" and population > 10`, []string{"name", "population"}},
		{"country_code, count(*) as n", []string{"country_code"}},
		{"within_distance(coordinates, geom'POINT(2.35 48.85)', 20km)", []string{"coordinates"}},
		{"`my field` is not null", []string{"my field"}},
		{"search(\"velo\")", []string{}},
		{"year(modified) = 2024 or theme in ('A', 'B')", []string{"modified", "theme"}},
	}
	for _, tc := range cases {
		got := odsqlIdentifiers(tc.in)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("odsqlIdentifiers(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestODSQLAliases(t *testing.T) {
	got := odsqlAliases("country_code, count(*) as n, avg(population) AS mean_pop")
	if !got["n"] || !got["mean_pop"] || got["country_code"] {
		t.Fatalf("odsqlAliases = %v", got)
	}
}

func TestLevenshtein(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"popultion", "population", 1},
		{"abc", "abc", 0},
		{"", "abc", 3},
		{"Name", "name", 0},
	}
	for _, tc := range cases {
		if got := levenshtein(tc.a, tc.b); got != tc.want {
			t.Errorf("levenshtein(%q,%q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestSuggestFields(t *testing.T) {
	fields := []odsField{
		{Name: "population", Type: "int", Label: "Population"},
		{Name: "country_code", Type: "text", Label: "Country Code"},
		{Name: "name", Type: "text", Label: "Name"},
	}
	if got := suggestFields("popultion", fields, 3); len(got) == 0 || got[0] != "population" {
		t.Fatalf("suggestFields(popultion) = %v", got)
	}
	if got := suggestFields("country", fields, 3); len(got) == 0 || got[0] != "country_code" {
		t.Fatalf("suggestFields(country) = %v", got)
	}
	if got := suggestFields("zzzzzzzzzz", fields, 3); len(got) != 0 {
		t.Fatalf("suggestFields(zzz) should be empty, got %v", got)
	}
}

func TestUnknownFieldsFromMessage(t *testing.T) {
	msg := "ODSQL query is malformed: Unknown field: popultion. Clause(s) containing the error(s): where."
	if got := unknownFieldsFromMessage(msg); !reflect.DeepEqual(got, []string{"popultion"}) {
		t.Fatalf("got %v", got)
	}
	if got := unknownFieldsFromMessage("other error"); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestNormalizePortalBaseURL(t *testing.T) {
	cases := map[string]string{
		"opendata.paris.fr":                                     "https://opendata.paris.fr/api/explore/v2.1",
		"https://public.opendatasoft.com":                       "https://public.opendatasoft.com/api/explore/v2.1",
		"https://data.opendatasoft.com/api/explore/v2.1/":       "https://data.opendatasoft.com/api/explore/v2.1",
		" https://opendata.paris.fr/explore/dataset/foo/table ": "https://opendata.paris.fr/api/explore/v2.1",
	}
	for in, want := range cases {
		got, err := normalizePortalBaseURL(in)
		if err != nil || got != want {
			t.Errorf("normalizePortalBaseURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "http://opendata.paris.fr"} {
		if _, err := normalizePortalBaseURL(bad); err == nil {
			t.Errorf("normalizePortalBaseURL(%q) should fail", bad)
		}
	}
}

func TestParseODSDatasetAndMatchFields(t *testing.T) {
	raw := json.RawMessage(`{"dataset_id":"cities","fields":[{"name":"population","type":"int","label":"Population"},{"name":"coordinates","type":"geo_point_2d","label":"Coordinates"}],"metas":{"default":{"title":"Cities","records_count":42,"modified":"2026-01-01T00:00:00+00:00","publisher":["GeoNames"]}}}`)
	ds, err := parseODSDataset(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ds.DatasetID != "cities" || ds.RecordsCount != 42 || ds.Title != "Cities" || ds.Publisher != "GeoNames" || len(ds.Fields) != 2 {
		t.Fatalf("parsed = %+v", ds)
	}
	other := odsDataset{DatasetID: "budget", RecordsCount: 7, Fields: []odsField{{Name: "amount", Type: "double"}}}
	rows := matchFields([]odsDataset{other, ds}, "popul", "")
	if len(rows) != 1 || rows[0].DatasetID != "cities" || rows[0].Field != "population" {
		t.Fatalf("matchFields(popul) = %+v", rows)
	}
	if rows := matchFields([]odsDataset{other, ds}, "", "geo_point_2d"); len(rows) != 1 || rows[0].Field != "coordinates" {
		t.Fatalf("matchFields(type geo) = %+v", rows)
	}
	if rows := matchFields([]odsDataset{other, ds}, "popul", "text"); len(rows) != 0 {
		t.Fatalf("type filter should exclude int field, got %+v", rows)
	}
}

func TestPickGeoField(t *testing.T) {
	fields := []odsField{{Name: "shape", Type: "geo_shape"}, {Name: "point", Type: "geo_point_2d"}, {Name: "name", Type: "text"}}
	if got, err := pickGeoField(fields, ""); err != nil || got != "point" {
		t.Fatalf("auto = %q, %v", got, err)
	}
	if got, err := pickGeoField(fields, "shape"); err != nil || got != "shape" {
		t.Fatalf("explicit = %q, %v", got, err)
	}
	if _, err := pickGeoField(fields, "name"); err == nil {
		t.Fatal("non-geo explicit field should fail")
	}
	if _, err := pickGeoField([]odsField{{Name: "x", Type: "text"}}, ""); err == nil {
		t.Fatal("no geo field should fail")
	}
}
