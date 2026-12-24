// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

// Package npi holds the pure logic behind the NPI Registry novel commands:
// record parsing, check-digit validation, summaries, flattening, license
// audits, name-match scoring, and snapshot diffs. It performs no I/O.
package npi

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Provider is the subset of an NPI Registry v2.1 result the commands use.
type Provider struct {
	Number           string     `json:"number"`
	EnumerationType  string     `json:"enumeration_type"`
	Basic            Basic      `json:"basic"`
	Addresses        []Address  `json:"addresses"`
	PracticeLocation []Address  `json:"practiceLocations"`
	Taxonomies       []Taxonomy `json:"taxonomies"`
	LastUpdatedEpoch string     `json:"last_updated_epoch"`
}

// Basic carries name, status, and date fields for both NPI-1 and NPI-2.
type Basic struct {
	FirstName                   string `json:"first_name"`
	LastName                    string `json:"last_name"`
	MiddleName                  string `json:"middle_name"`
	Credential                  string `json:"credential"`
	OrganizationName            string `json:"organization_name"`
	Status                      string `json:"status"`
	EnumerationDate             string `json:"enumeration_date"`
	LastUpdated                 string `json:"last_updated"`
	AuthorizedOfficialFirstName string `json:"authorized_official_first_name"`
	AuthorizedOfficialLastName  string `json:"authorized_official_last_name"`
	AuthorizedOfficialTitle     string `json:"authorized_official_title_or_position"`
	AuthorizedOfficialPhone     string `json:"authorized_official_telephone_number"`
}

// Address is a mailing or practice-location address.
type Address struct {
	Address1   string `json:"address_1"`
	Address2   string `json:"address_2"`
	Purpose    string `json:"address_purpose"`
	City       string `json:"city"`
	State      string `json:"state"`
	PostalCode string `json:"postal_code"`
	Country    string `json:"country_code"`
	Phone      string `json:"telephone_number"`
}

// Taxonomy is one taxonomy assignment with its license.
type Taxonomy struct {
	Code    string  `json:"code"`
	Desc    string  `json:"desc"`
	License *string `json:"license"`
	State   *string `json:"state"`
	Primary bool    `json:"primary"`
}

// ParseResults accepts a raw registry body ({"results":[...]}), a bare
// results array, a CLI envelope ({"meta":..., "results":[...]}), or a single
// record object, and returns the providers it contains.
func ParseResults(data []byte) ([]Provider, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return []Provider{}, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var out []Provider
		if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
			return nil, fmt.Errorf("parsing provider array: %w", err)
		}
		return out, nil
	}
	var wrapper struct {
		Results json.RawMessage `json:"results"`
		Number  string          `json:"number"`
	}
	if err := json.Unmarshal([]byte(trimmed), &wrapper); err != nil {
		return nil, fmt.Errorf("parsing provider object: %w", err)
	}
	if len(wrapper.Results) > 0 && strings.HasPrefix(strings.TrimSpace(string(wrapper.Results)), "[") {
		var out []Provider
		if err := json.Unmarshal(wrapper.Results, &out); err != nil {
			return nil, fmt.Errorf("parsing results: %w", err)
		}
		return out, nil
	}
	if wrapper.Number != "" {
		var p Provider
		if err := json.Unmarshal([]byte(trimmed), &p); err != nil {
			return nil, err
		}
		return []Provider{p}, nil
	}
	return []Provider{}, nil
}

// ValidCheckDigit reports whether s is a 10-digit NPI whose last digit is the
// Luhn check digit computed over the "80840" prefix plus the first 9 digits.
func ValidCheckDigit(s string) (bool, string) {
	if len(s) != 10 {
		return false, "must be exactly 10 digits"
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false, "must contain only digits"
		}
	}
	if s[0] != '1' && s[0] != '2' {
		return false, "must start with 1 or 2"
	}
	if CheckDigit(s[:9]) != int(s[9]-'0') {
		return false, fmt.Sprintf("check digit mismatch (expected %d)", CheckDigit(s[:9]))
	}
	return true, ""
}

// CheckDigit computes the NPI check digit for the first 9 digits.
func CheckDigit(first9 string) int {
	sum := 24 // Luhn contribution of the "80840" prefix
	for i := len(first9) - 1; i >= 0; i-- {
		d := int(first9[i] - '0')
		// Rightmost of the 9 digits is doubled (the check digit sits to its right).
		if (len(first9)-1-i)%2 == 0 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return (10 - sum%10) % 10
}

// IsOrg reports whether the record is an NPI-2 organization.
func (p Provider) IsOrg() bool { return p.EnumerationType == "NPI-2" }

// Name returns the display name (organization name for NPI-2).
func (p Provider) Name() string {
	if p.IsOrg() || p.Basic.OrganizationName != "" && p.Basic.LastName == "" {
		return p.Basic.OrganizationName
	}
	parts := []string{p.Basic.FirstName, p.Basic.MiddleName, p.Basic.LastName}
	out := make([]string, 0, 3)
	for _, s := range parts {
		if strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return strings.Join(out, " ")
}

// Active reports whether the record's status is active ("A").
func (p Provider) Active() bool { return strings.EqualFold(p.Basic.Status, "A") }

// PrimaryTaxonomy returns the primary taxonomy, or the first one, or nil.
func (p Provider) PrimaryTaxonomy() *Taxonomy {
	for i := range p.Taxonomies {
		if p.Taxonomies[i].Primary {
			return &p.Taxonomies[i]
		}
	}
	if len(p.Taxonomies) > 0 {
		return &p.Taxonomies[0]
	}
	return nil
}

// PrimaryLocation returns the LOCATION address from addresses, falling back to
// the first practice location, then any address.
func (p Provider) PrimaryLocation() *Address {
	for i := range p.Addresses {
		if strings.EqualFold(p.Addresses[i].Purpose, "LOCATION") {
			return &p.Addresses[i]
		}
	}
	if len(p.PracticeLocation) > 0 {
		return &p.PracticeLocation[0]
	}
	if len(p.Addresses) > 0 {
		return &p.Addresses[0]
	}
	return nil
}

// LocationStates returns the set of states across LOCATION addresses and
// practice locations.
func (p Provider) LocationStates() map[string]bool {
	out := map[string]bool{}
	for _, a := range p.Addresses {
		if strings.EqualFold(a.Purpose, "LOCATION") && a.State != "" {
			out[strings.ToUpper(a.State)] = true
		}
	}
	for _, a := range p.PracticeLocation {
		if a.State != "" {
			out[strings.ToUpper(a.State)] = true
		}
	}
	return out
}

// Summary is the one-line agent view of a record.
type Summary struct {
	NPI             string `json:"npi"`
	Type            string `json:"type"`
	Name            string `json:"name"`
	Credential      string `json:"credential,omitempty"`
	Status          string `json:"status"`
	PrimaryTaxonomy string `json:"primary_taxonomy,omitempty"`
	TaxonomyCode    string `json:"taxonomy_code,omitempty"`
	City            string `json:"city,omitempty"`
	State           string `json:"state,omitempty"`
	PostalCode      string `json:"postal_code,omitempty"`
	Phone           string `json:"phone,omitempty"`
	LastUpdated     string `json:"last_updated,omitempty"`
}

// Summarize builds the summary view.
func Summarize(p Provider) Summary {
	s := Summary{NPI: p.Number, Type: p.EnumerationType, Name: p.Name(), Credential: p.Basic.Credential, Status: StatusLabel(p.Basic.Status), LastUpdated: p.Basic.LastUpdated}
	if t := p.PrimaryTaxonomy(); t != nil {
		s.PrimaryTaxonomy, s.TaxonomyCode = t.Desc, t.Code
	}
	if a := p.PrimaryLocation(); a != nil {
		s.City, s.State, s.PostalCode, s.Phone = a.City, a.State, Zip5(a.PostalCode), a.Phone
	}
	return s
}

// StatusLabel maps the registry status code to a word.
func StatusLabel(code string) string {
	switch strings.ToUpper(code) {
	case "A":
		return "active"
	case "D":
		return "deactivated"
	case "":
		return "unknown"
	default:
		return strings.ToLower(code)
	}
}

// Zip5 returns the first five characters of a postal code.
func Zip5(pc string) string {
	pc = strings.TrimSpace(pc)
	if len(pc) > 5 {
		return pc[:5]
	}
	return pc
}

// FlatRow is one row of a flattened record.
type FlatRow struct {
	NPI             string `json:"npi"`
	Type            string `json:"type"`
	Name            string `json:"name"`
	Status          string `json:"status"`
	TaxonomyCode    string `json:"taxonomy_code"`
	TaxonomyDesc    string `json:"taxonomy_desc"`
	TaxonomyPrimary bool   `json:"taxonomy_primary"`
	License         string `json:"license"`
	LicenseState    string `json:"license_state"`
	AddressPurpose  string `json:"address_purpose"`
	Address1        string `json:"address_1"`
	City            string `json:"city"`
	State           string `json:"state"`
	PostalCode      string `json:"postal_code"`
	Phone           string `json:"phone"`
}

// Flatten expands records into rows. by is "provider" (one row per record,
// primary taxonomy and location), "taxonomy" (one row per taxonomy), or
// "address" (one row per address and practice location).
func Flatten(ps []Provider, by string) ([]FlatRow, error) {
	rows := make([]FlatRow, 0, len(ps))
	for _, p := range ps {
		base := FlatRow{NPI: p.Number, Type: p.EnumerationType, Name: p.Name(), Status: StatusLabel(p.Basic.Status)}
		switch by {
		case "", "provider":
			r := base
			if t := p.PrimaryTaxonomy(); t != nil {
				fillTax(&r, *t)
			}
			if a := p.PrimaryLocation(); a != nil {
				fillAddr(&r, *a)
			}
			rows = append(rows, r)
		case "taxonomy":
			if len(p.Taxonomies) == 0 {
				rows = append(rows, base)
			}
			for _, t := range p.Taxonomies {
				r := base
				fillTax(&r, t)
				rows = append(rows, r)
			}
		case "address":
			all := append(append([]Address{}, p.Addresses...), p.PracticeLocation...)
			if len(all) == 0 {
				rows = append(rows, base)
			}
			for _, a := range all {
				r := base
				fillAddr(&r, a)
				rows = append(rows, r)
			}
		default:
			return nil, fmt.Errorf("unknown --by %q (use provider, taxonomy, or address)", by)
		}
	}
	return rows, nil
}

func fillTax(r *FlatRow, t Taxonomy) {
	r.TaxonomyCode, r.TaxonomyDesc, r.TaxonomyPrimary = t.Code, t.Desc, t.Primary
	r.License, r.LicenseState = deref(t.License), deref(t.State)
}

func fillAddr(r *FlatRow, a Address) {
	r.AddressPurpose, r.Address1, r.City, r.State, r.PostalCode, r.Phone = a.Purpose, a.Address1, a.City, a.State, Zip5(a.PostalCode), a.Phone
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// LicenseRow is one taxonomy row from the license audit.
type LicenseRow struct {
	NPI          string   `json:"npi"`
	Name         string   `json:"name"`
	TaxonomyCode string   `json:"taxonomy_code"`
	TaxonomyDesc string   `json:"taxonomy_desc"`
	Primary      bool     `json:"primary"`
	License      string   `json:"license"`
	LicenseState string   `json:"license_state"`
	Flags        []string `json:"flags"`
}

// AuditLicenses returns one row per taxonomy with consistency flags.
// Record-level problems (no taxonomy, zero or multiple primaries) are attached
// to every row of that record, or to a single placeholder row.
func AuditLicenses(p Provider) []LicenseRow {
	locStates := p.LocationStates()
	primaries := 0
	for _, t := range p.Taxonomies {
		if t.Primary {
			primaries++
		}
	}
	var recordFlags []string
	switch {
	case len(p.Taxonomies) == 0:
		recordFlags = append(recordFlags, "no-taxonomy")
	case primaries == 0:
		recordFlags = append(recordFlags, "no-primary-taxonomy")
	case primaries > 1:
		recordFlags = append(recordFlags, "multiple-primary-taxonomies")
	}
	rows := make([]LicenseRow, 0, len(p.Taxonomies))
	if len(p.Taxonomies) == 0 {
		return []LicenseRow{{NPI: p.Number, Name: p.Name(), Flags: recordFlags}}
	}
	for _, t := range p.Taxonomies {
		r := LicenseRow{NPI: p.Number, Name: p.Name(), TaxonomyCode: t.Code, TaxonomyDesc: t.Desc, Primary: t.Primary, License: deref(t.License), LicenseState: strings.ToUpper(deref(t.State))}
		flags := append([]string{}, recordFlags...)
		if !p.IsOrg() && strings.TrimSpace(r.License) == "" {
			flags = append(flags, "missing-license")
		}
		if r.LicenseState != "" && len(locStates) > 0 && !locStates[r.LicenseState] {
			flags = append(flags, "license-state-not-a-practice-state")
		}
		if flags == nil {
			flags = []string{}
		}
		r.Flags = flags
		rows = append(rows, r)
	}
	return rows
}

// MatchQuery is the partial context for name matching.
type MatchQuery struct {
	First      string
	Last       string
	State      string
	Zip        string
	Credential string
	Taxonomy   string
	// FirstSearched is true when every scored record came back from a
	// registry search filtered by First with alias matching on, so a record
	// whose first name is not a prefix match is a registry alias match.
	FirstSearched bool
}

// Candidate is a scored match.
type Candidate struct {
	Summary
	Score   int      `json:"score"`
	Reasons []string `json:"reasons"`
}

// Score ranks a provider against the query with a fixed weighting:
// last name 30, first name 20 (prefix or registry alias match 10), LOCATION zip5 15, practice state
// 10, credential 10, taxonomy 10, active 5.
func Score(p Provider, q MatchQuery) Candidate {
	c := Candidate{Summary: Summarize(p), Reasons: []string{}}
	add := func(n int, why string) { c.Score += n; c.Reasons = append(c.Reasons, why) }
	norm := func(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }
	if q.Last != "" && norm(p.Basic.LastName) == norm(q.Last) {
		add(30, "last name exact")
	}
	if norm(q.First) != "" {
		pf, qf := norm(p.Basic.FirstName), norm(q.First)
		switch {
		case pf == qf:
			add(20, "first name exact")
		case pf != "" && (strings.HasPrefix(pf, qf) || strings.HasPrefix(qf, pf)):
			add(10, "first name prefix")
		case q.FirstSearched:
			add(10, "first name alias (registry match)")
		}
	}
	if Zip5(q.Zip) != "" {
		for _, a := range append(append([]Address{}, p.Addresses...), p.PracticeLocation...) {
			if (a.Purpose == "" || strings.EqualFold(a.Purpose, "LOCATION")) && Zip5(a.PostalCode) == Zip5(q.Zip) {
				add(15, "practice zip match")
				break
			}
		}
	}
	if norm(q.State) != "" && p.LocationStates()[norm(q.State)] {
		add(10, "practices in state")
	}
	if q.Credential != "" {
		clean := func(s string) string { return strings.NewReplacer(".", "", " ", "", ",", "").Replace(norm(s)) }
		if strings.Contains(clean(p.Basic.Credential), clean(q.Credential)) && clean(q.Credential) != "" {
			add(10, "credential match")
		}
	}
	if q.Taxonomy != "" {
		want := strings.TrimSuffix(norm(q.Taxonomy), "*")
		for _, t := range p.Taxonomies {
			if want == "" {
				break
			}
			if strings.Contains(norm(t.Desc), want) || norm(t.Code) == want {
				add(10, "taxonomy match")
				break
			}
		}
	}
	if p.Active() {
		add(5, "active")
	}
	return c
}

// Rank scores and sorts providers, highest score first, ties by NPI.
func Rank(ps []Provider, q MatchQuery) []Candidate {
	out := make([]Candidate, 0, len(ps))
	seen := map[string]bool{}
	for _, p := range ps {
		if seen[p.Number] {
			continue
		}
		seen[p.Number] = true
		out = append(out, Score(p, q))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].NPI < out[j].NPI
	})
	return out
}

// Change is one field that differs between two snapshots.
type Change struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Diff compares the fields the drift report tracks.
func Diff(before, after Provider) []Change {
	out := []Change{}
	cmp := func(field, a, b string) {
		if a != b {
			out = append(out, Change{Field: field, Before: a, After: b})
		}
	}
	cmp("status", StatusLabel(before.Basic.Status), StatusLabel(after.Basic.Status))
	cmp("name", before.Name(), after.Name())
	cmp("credential", before.Basic.Credential, after.Basic.Credential)
	cmp("last_updated", before.Basic.LastUpdated, after.Basic.LastUpdated)
	cmp("practice_address", addrKey(before.PrimaryLocation()), addrKey(after.PrimaryLocation()))
	cmp("practice_phone", phone(before.PrimaryLocation()), phone(after.PrimaryLocation()))
	cmp("taxonomies", taxKey(before), taxKey(after))
	cmp("licenses", licKey(before), licKey(after))
	return out
}

func addrKey(a *Address) string {
	if a == nil {
		return ""
	}
	return strings.Join([]string{a.Address1, a.Address2, a.City, a.State, a.PostalCode}, ", ")
}

func phone(a *Address) string {
	if a == nil {
		return ""
	}
	return a.Phone
}

func taxKey(p Provider) string {
	keys := make([]string, 0, len(p.Taxonomies))
	for _, t := range p.Taxonomies {
		k := t.Code
		if t.Primary {
			k += "*"
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(uniq(keys), ",")
}

func licKey(p Provider) string {
	keys := make([]string, 0, len(p.Taxonomies))
	for _, t := range p.Taxonomies {
		if l := deref(t.License); l != "" {
			// Keyed by owning taxonomy so two taxonomies swapping licenses
			// still shows up as a change.
			keys = append(keys, t.Code+":"+strings.ToUpper(deref(t.State))+":"+l)
		}
	}
	sort.Strings(keys)
	return strings.Join(uniq(keys), ",")
}

func uniq(in []string) []string {
	out := make([]string, 0, len(in))
	for i, s := range in {
		if i == 0 || s != in[i-1] {
			out = append(out, s)
		}
	}
	return out
}
