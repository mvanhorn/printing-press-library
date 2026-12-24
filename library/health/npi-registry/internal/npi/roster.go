// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package npi

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// RosterEntry is one input row: an NPI plus optional expectations.
type RosterEntry struct {
	NPI              string `json:"npi"`
	ExpectedName     string `json:"expected_name,omitempty"`
	ExpectedTaxonomy string `json:"expected_taxonomy,omitempty"`
	Line             int    `json:"line"`
}

// ParseRoster reads a CSV with a header row naming an "npi" column (plus
// optional name, first_name, last_name, organization_name, taxonomy columns),
// or a plain list with one NPI per line (extra comma-separated fields are
// ignored). Blank lines and lines starting with # are skipped.
func ParseRoster(r io.Reader) ([]RosterEntry, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	cr.Comment = '#'
	var records [][]string
	var lines []int
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading roster: %w", err)
		}
		line, _ := cr.FieldPos(0)
		records = append(records, rec)
		lines = append(lines, line)
	}
	out := make([]RosterEntry, 0, len(records))
	if len(records) == 0 {
		return out, nil
	}
	col := map[string]int{}
	start := 0
	for i, h := range records[0] {
		k := strings.NewReplacer(" ", "_", "-", "_").Replace(strings.ToLower(strings.TrimSpace(h)))
		if k == "npi_number" || k == "npinumber" {
			k = "npi"
		}
		col[k] = i
	}
	_, hasHeader := col["npi"]
	switch {
	case hasHeader:
		start = 1
	case !rowHasDigits(records[0]):
		return nil, fmt.Errorf("roster header has no npi column (got %q)", strings.Join(records[0], ","))
	default:
		col = map[string]int{"npi": 0}
	}
	get := func(rec []string, names ...string) string {
		for _, n := range names {
			if i, ok := col[n]; ok && i < len(rec) && strings.TrimSpace(rec[i]) != "" {
				return strings.TrimSpace(rec[i])
			}
		}
		return ""
	}
	for i := start; i < len(records); i++ {
		rec := records[i]
		n := get(rec, "npi")
		if n == "" {
			continue
		}
		name := get(rec, "name", "expected_name", "organization_name")
		if name == "" {
			name = strings.TrimSpace(get(rec, "first_name") + " " + get(rec, "last_name"))
		}
		out = append(out, RosterEntry{NPI: n, ExpectedName: name, ExpectedTaxonomy: get(rec, "taxonomy", "expected_taxonomy", "taxonomy_code", "specialty"), Line: lines[i]})
	}
	return out, nil
}

// NameMatches reports whether every token of want appears in the record's
// name, organization name, or authorized-official-free display name.
func NameMatches(p Provider, want string) bool {
	tokens := nameTokens(want)
	if len(tokens) == 0 {
		return true
	}
	have := map[string]bool{}
	for _, t := range nameTokens(p.Name() + " " + p.Basic.OrganizationName) {
		have[t] = true
	}
	for _, t := range tokens {
		if !have[t] {
			return false
		}
	}
	return true
}

// TaxonomyMatches reports whether want equals a taxonomy code or appears in a
// taxonomy description (case-insensitive).
func TaxonomyMatches(p Provider, want string) bool {
	w := strings.ToUpper(strings.TrimSpace(want))
	if w == "" {
		return true
	}
	for _, t := range p.Taxonomies {
		if strings.ToUpper(t.Code) == w || strings.Contains(strings.ToUpper(t.Desc), w) {
			return true
		}
	}
	return false
}

func nameTokens(s string) []string {
	f := strings.FieldsFunc(strings.ToUpper(s), func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	})
	out := make([]string, 0, len(f))
	for _, t := range f {
		switch t {
		case "MD", "DO", "NP", "PA", "RN", "DDS", "PHD", "LLC", "PLLC", "INC", "PC", "JR", "SR", "DR", "THE":
			continue
		}
		out = append(out, t)
	}
	return out
}

// rowHasDigits reports whether any field looks like an NPI-ish number, which
// tells a headerless list apart from a header row.
func rowHasDigits(rec []string) bool {
	for _, f := range rec {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		digits := true
		for _, r := range f {
			if r < '0' || r > '9' {
				digits = false
				break
			}
		}
		if digits {
			return true
		}
	}
	return false
}
