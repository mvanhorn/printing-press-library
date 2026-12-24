// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cliutil

import "testing"

func TestValidateBreweryParams(t *testing.T) {
	ok := []struct {
		path   string
		params map[string]string
	}{
		{"/breweries/random", map[string]string{}},
		{"/breweries/random", map[string]string{"size": "50"}},
		{"/breweries", map[string]string{"per_page": "200", "page": "3"}},
		{"/breweries/search", map[string]string{"query": "dog", "per_page": "1"}},
		{"/breweries/meta", map[string]string{"size": "999"}},
	}
	for _, c := range ok {
		if err := ValidateBreweryParams(c.path, c.params); err != nil {
			t.Fatalf("%s %v: unexpected error %v", c.path, c.params, err)
		}
	}
	bad := []struct {
		path   string
		params map[string]string
	}{
		{"/breweries/random", map[string]string{"size": "51"}},
		{"/breweries/random", map[string]string{"size": "0"}},
		{"/breweries", map[string]string{"per_page": "201"}},
		{"/breweries/search", map[string]string{"per_page": "500"}},
		{"/breweries", map[string]string{"page": "0"}},
		{"/breweries", map[string]string{"per_page": "abc"}},
	}
	for _, c := range bad {
		if err := ValidateBreweryParams(c.path, c.params); err == nil {
			t.Fatalf("%s %v: expected a bounds error", c.path, c.params)
		}
	}
}

func TestBypassesResponseCache(t *testing.T) {
	if !BypassesResponseCache("/breweries/random") || !BypassesResponseCache("/breweries/random?size=3") {
		t.Fatal("random must bypass the response cache")
	}
	if BypassesResponseCache("/breweries") || BypassesResponseCache("/breweries/meta") {
		t.Fatal("list and meta keep the response cache")
	}
}
