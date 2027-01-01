// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cliutil

import (
	"fmt"
	"strconv"
	"strings"
)

// Open Brewery DB documents these limits; values outside them are refused
// locally so the CLI and MCP tools fail fast with a usage error instead of
// sending a request the API answers with an HTML redirect.
const (
	BreweryMaxPerPage    = 200
	BreweryMaxRandomSize = 50
)

// ValidateBreweryParams checks size, per_page and page for Open Brewery DB
// request paths. Absent parameters are allowed (the API applies defaults).
func ValidateBreweryParams(path string, params map[string]string) error {
	p := strings.TrimRight(strings.SplitN(path, "?", 2)[0], "/")
	check := func(name string, min, max int) error {
		raw, ok := params[name]
		if !ok || strings.TrimSpace(raw) == "" {
			return nil
		}
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil {
			return fmt.Errorf("%s must be a whole number, got %q", name, raw)
		}
		if n < min || (max > 0 && n > max) {
			if max > 0 {
				return fmt.Errorf("%s must be between %d and %d, got %d", name, min, max, n)
			}
			return fmt.Errorf("%s must be at least %d, got %d", name, min, n)
		}
		return nil
	}
	switch p {
	case "/breweries/random":
		return check("size", 1, BreweryMaxRandomSize)
	case "/breweries", "/breweries/search":
		if err := check("per_page", 1, BreweryMaxPerPage); err != nil {
			return err
		}
		return check("page", 1, 0)
	}
	return nil
}

// BypassesResponseCache reports request paths whose answers must never be
// served from the response cache. /breweries/random returns a new sample on
// every call, so a cached body would repeat the same "random" breweries.
func BypassesResponseCache(path string) bool {
	return strings.TrimRight(strings.SplitN(path, "?", 2)[0], "/") == "/breweries/random"
}
