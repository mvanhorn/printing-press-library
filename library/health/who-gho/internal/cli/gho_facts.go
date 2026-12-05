// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Shared helpers for the hand-built WHO GHO analysis commands (facts, rank,
// compare, country, benchmark, describe, sex-gap, movers). They fetch one
// indicator's fact table through the generated client, compile friendly
// country/region/year/sex flags into OData $filter expressions, and reduce
// rows to one series per country.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/health/who-gho/internal/client"
)

// ghoFactSelect is the projection used for analysis reads. It keeps every
// field the commands need and drops the heavy display/time-range columns.
// ghoMaxTop is the largest $top the GHO OData service accepts.
const ghoMaxTop = 1000

const ghoFactSelect = "SpatialDimType,SpatialDim,ParentLocationCode,ParentLocation,TimeDim,Dim1Type,Dim1,Dim2Type,Dim2,Dim3Type,Dim3,Value,NumericValue,Low,High,Date"

// ghoFact is one row of an indicator's fact table.
type ghoFact struct {
	SpatialDimType     string   `json:"SpatialDimType"`
	SpatialDim         string   `json:"SpatialDim"`
	ParentLocationCode string   `json:"ParentLocationCode"`
	ParentLocation     string   `json:"ParentLocation"`
	TimeDim            int      `json:"TimeDim"`
	Dim1Type           string   `json:"Dim1Type"`
	Dim1               string   `json:"Dim1"`
	Dim2Type           string   `json:"Dim2Type"`
	Dim2               string   `json:"Dim2"`
	Dim3Type           string   `json:"Dim3Type"`
	Dim3               string   `json:"Dim3"`
	Value              string   `json:"Value"`
	NumericValue       *float64 `json:"NumericValue"`
	Low                *float64 `json:"Low"`
	High               *float64 `json:"High"`
	Date               string   `json:"Date"`
}

// seriesKey identifies one disaggregation series (sex/age/etc.) of an indicator.
func (f ghoFact) seriesKey() string {
	parts := []string{}
	for _, d := range []string{f.Dim1, f.Dim2, f.Dim3} {
		if d != "" {
			parts = append(parts, d)
		}
	}
	if len(parts) == 0 {
		return "(total)"
	}
	return strings.Join(parts, "/")
}

var (
	ghoCodePattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.\-]*$`)
	ghoSpatialPattern = regexp.MustCompile(`^[A-Za-z0-9_\-]+$`)
)

// validateIndicatorCode rejects codes that would change the request path.
func validateIndicatorCode(code string) error {
	if code == "" {
		return fmt.Errorf("indicator code is required (find one with: who-gho-pp-cli search \"life expectancy\")")
	}
	if !ghoCodePattern.MatchString(code) || strings.Contains(code, "..") {
		return fmt.Errorf("invalid indicator code %q: use letters, digits, '_', '-' or '.' (e.g. WHOSIS_000001)", code)
	}
	return nil
}

// odataQuote quotes a string literal for an OData filter.
func odataQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// odataAnyEq builds (field eq 'a' or field eq 'b').
func odataAnyEq(field string, values []string) string {
	if len(values) == 0 {
		return ""
	}
	parts := make([]string, 0, len(values))
	for _, v := range values {
		parts = append(parts, field+" eq "+odataQuote(v))
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return "(" + strings.Join(parts, " or ") + ")"
}

// odataAnd joins non-empty clauses with "and".
func odataAnd(clauses ...string) string {
	kept := []string{}
	for _, c := range clauses {
		if strings.TrimSpace(c) != "" {
			kept = append(kept, c)
		}
	}
	return strings.Join(kept, " and ")
}

// splitList splits a comma list, trimming blanks.
func splitList(s string) []string {
	out := []string{}
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// normalizeSex maps friendly sex names to GHO SEX dimension codes.
func normalizeSex(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return "", nil
	case "both", "btsx", "total", "all", "sex_btsx":
		return "SEX_BTSX", nil
	case "male", "m", "men", "mle", "sex_mle":
		return "SEX_MLE", nil
	case "female", "f", "women", "fmle", "sex_fmle":
		return "SEX_FMLE", nil
	}
	return "", fmt.Errorf("invalid --sex %q: use both, male or female (or SEX_BTSX, SEX_MLE, SEX_FMLE)", s)
}

// normalizeRegion upper-cases and validates a WHO region code.
func normalizeRegion(s string) (string, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return "", nil
	}
	if !ghoSpatialPattern.MatchString(s) {
		return "", fmt.Errorf("invalid --region %q: use a WHO region code such as AFR, AMR, SEAR, EUR, EMR, WPR", s)
	}
	return s, nil
}

// decodeODataRows accepts either an OData envelope {"value": [...]} or a bare array.
func decodeODataRows(data json.RawMessage, out any) error {
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "[") {
		return json.Unmarshal(data, out)
	}
	var env struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return fmt.Errorf("decoding GHO response: %w", err)
	}
	if len(env.Value) == 0 {
		return json.Unmarshal([]byte("[]"), out)
	}
	return json.Unmarshal(env.Value, out)
}

// fetchFacts reads one indicator's fact rows with an optional OData filter.
func fetchFacts(ctx context.Context, c *client.Client, code, filter string, top int) ([]ghoFact, error) {
	return fetchFactsPage(ctx, c, code, filter, top, 0)
}

// fetchFactsPage is fetchFacts with an OData $skip offset for paged scans.
func fetchFactsPage(ctx context.Context, c *client.Client, code, filter string, top, skip int) ([]ghoFact, error) {
	if err := validateIndicatorCode(code); err != nil {
		return nil, err
	}
	params := map[string]string{"$select": ghoFactSelect}
	if filter != "" {
		params["$filter"] = filter
	}
	if top > 0 {
		params["$top"] = strconv.Itoa(top)
	}
	if skip > 0 {
		params["$skip"] = strconv.Itoa(skip)
	}
	data, err := c.Get(ctx, "/"+code, params)
	if err != nil {
		if strings.Contains(err.Error(), "HTTP 404") {
			return nil, fmt.Errorf("indicator %s not found (find codes with: who-gho-pp-cli search \"<keyword>\" or who-gho-pp-cli indicators --filter \"contains(IndicatorName,'<keyword>')\"): %w", code, err)
		}
		return nil, fmt.Errorf("fetching indicator %s: %w", code, err)
	}
	var rows []ghoFact
	if err := decodeODataRows(data, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// fetchCountryNames returns ISO3 -> country name from the COUNTRY dimension.
func fetchCountryNames(ctx context.Context, c *client.Client) (map[string]string, error) {
	data, err := c.Get(ctx, "/DIMENSION/COUNTRY/DimensionValues", map[string]string{"$select": "Code,Title"})
	if err != nil {
		return nil, fmt.Errorf("fetching country list: %w", err)
	}
	var rows []struct {
		Code  string `json:"Code"`
		Title string `json:"Title"`
	}
	if err := decodeODataRows(data, &rows); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Code] = r.Title
	}
	return out, nil
}

// fetchIndicatorNames returns code -> name for the given indicator codes.
func fetchIndicatorNames(ctx context.Context, c *client.Client, codes []string) (map[string]string, error) {
	out := map[string]string{}
	if len(codes) == 0 {
		return out, nil
	}
	data, err := c.Get(ctx, "/Indicator", map[string]string{"$filter": strings.Trim(odataAnyEq("IndicatorCode", codes), "()")})
	if err != nil {
		return nil, fmt.Errorf("fetching indicator names: %w", err)
	}
	var rows []struct {
		IndicatorCode string `json:"IndicatorCode"`
		IndicatorName string `json:"IndicatorName"`
	}
	if err := decodeODataRows(data, &rows); err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.IndicatorCode] = r.IndicatorName
	}
	return out, nil
}

// resolveCountries turns ISO3 codes or country names into ISO3 codes.
// Three-letter tokens are taken as codes without a lookup.
func resolveCountries(ctx context.Context, c *client.Client, tokens []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	var names map[string]string
	for _, tok := range tokens {
		if names == nil {
			var err error
			if names, err = fetchCountryNames(ctx, c); err != nil {
				return nil, err
			}
		}
		up := strings.ToUpper(tok)
		if _, ok := names[up]; ok {
			if !seen[up] {
				out = append(out, up)
			}
			seen[up] = true
			continue
		}
		code, candidates := matchCountryNameCandidates(names, tok)
		if code == "" && len(candidates) > 1 {
			return nil, usageErr(fmt.Errorf("ambiguous country %q matches %s; use an ISO3 code", tok, strings.Join(candidates, ", ")))
		}
		if code == "" {
			return nil, usageErr(fmt.Errorf("unknown country %q: use an ISO3 code (e.g. USA) or a WHO country name; list them with: who-gho-pp-cli dimensions values COUNTRY", tok))
		}
		if !seen[code] {
			out = append(out, code)
		}
		seen[code] = true
		continue
	}
	return out, nil
}

// matchCountryName finds an ISO3 code for a name: exact (case-insensitive)
// first, then a unique substring match.
func matchCountryName(names map[string]string, query string) string {
	code, _ := matchCountryNameCandidates(names, query)
	return code
}

// matchCountryNameCandidates is matchCountryName that also returns the
// candidate list ("ISO3 (Name)") when a substring matches several countries.
func matchCountryNameCandidates(names map[string]string, query string) (string, []string) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return "", nil
	}
	codes := make([]string, 0, len(names))
	for code := range names {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		if strings.ToLower(names[code]) == q || strings.ToLower(code) == q {
			return code, nil
		}
	}
	matches := []string{}
	for _, code := range codes {
		if strings.Contains(strings.ToLower(names[code]), q) {
			matches = append(matches, code+" ("+names[code]+")")
		}
	}
	if len(matches) == 1 {
		return strings.SplitN(matches[0], " ", 2)[0], matches
	}
	return "", matches
}

// checkSexFilter returns a usage error when --sex was given for an indicator
// whose rows are not split by sex, instead of silently matching nothing.
func checkSexFilter(rows []ghoFact, sex, code string) error {
	if sex == "" || len(rows) == 0 {
		return nil
	}
	for _, r := range rows {
		if r.Dim1Type == "SEX" {
			return nil
		}
	}
	return usageErr(fmt.Errorf("indicator %s is not disaggregated by sex; drop --sex (see: who-gho-pp-cli describe %s)", code, code))
}

// probeSexFilter checks, before a --sex filter is pushed into the API query,
// that the indicator has sex-disaggregated rows at all. Without this check a
// server-side Dim1 filter on an unsplit indicator returns zero rows, which
// looks the same as "no data". It returns checkSexFilter's usage error when
// the indicator has rows but none are split by sex.
func probeSexFilter(ctx context.Context, c *client.Client, code, sex string) error {
	if sex == "" {
		return nil
	}
	split, err := fetchFacts(ctx, c, code, "Dim1Type eq 'SEX'", 1)
	if err != nil {
		return err
	}
	if len(split) > 0 {
		return nil
	}
	sample, err := fetchFacts(ctx, c, code, "", 1)
	if err != nil {
		return err
	}
	return checkSexFilter(sample, sex, code)
}

// seriesSelection describes which disaggregation series a command analyzed.
type seriesSelection struct {
	Series      string   `json:"series"`
	Alternative []string `json:"other_series,omitempty"`
}

// selectSeries keeps rows matching an explicit sex filter, then picks one
// disaggregation series so each country has one value per year. When no sex
// is given and both-sexes rows exist, it prefers SEX_BTSX. Among the remaining
// series it picks the one covering the most spatial units.
func selectSeries(rows []ghoFact, sex string) ([]ghoFact, seriesSelection) {
	filtered := rows
	if sex != "" {
		filtered = filtered[:0:0]
		for _, r := range rows {
			if r.Dim1 == sex {
				filtered = append(filtered, r)
			}
		}
	} else {
		hasBoth := false
		for _, r := range rows {
			if r.Dim1 == "SEX_BTSX" {
				hasBoth = true
				break
			}
		}
		if hasBoth {
			kept := rows[:0:0]
			for _, r := range rows {
				if r.Dim1Type != "SEX" || r.Dim1 == "SEX_BTSX" {
					kept = append(kept, r)
				}
			}
			filtered = kept
		}
	}
	coverage := map[string]map[string]bool{}
	for _, r := range filtered {
		k := r.seriesKey()
		if coverage[k] == nil {
			coverage[k] = map[string]bool{}
		}
		coverage[k][r.SpatialDim] = true
	}
	keys := make([]string, 0, len(coverage))
	for k := range coverage {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(coverage[keys[i]]) != len(coverage[keys[j]]) {
			return len(coverage[keys[i]]) > len(coverage[keys[j]])
		}
		return keys[i] < keys[j]
	})
	if len(keys) == 0 {
		return nil, seriesSelection{}
	}
	chosen := keys[0]
	out := filtered[:0:0]
	for _, r := range filtered {
		if r.seriesKey() == chosen {
			out = append(out, r)
		}
	}
	sel := seriesSelection{Series: chosen}
	if len(keys) > 1 {
		sel.Alternative = keys[1:]
		if len(sel.Alternative) > 10 {
			sel.Alternative = sel.Alternative[:10]
		}
	}
	return out, sel
}

// latestPerSpatial keeps the most recent row with a numeric value per spatial unit.
func latestPerSpatial(rows []ghoFact) map[string]ghoFact {
	out := map[string]ghoFact{}
	for _, r := range rows {
		if r.NumericValue == nil {
			continue
		}
		cur, ok := out[r.SpatialDim]
		if !ok || r.TimeDim > cur.TimeDim {
			out[r.SpatialDim] = r
		}
	}
	return out
}

// valueNearYear returns the row closest to target within maxGap years,
// preferring the earlier year on ties.
func valueNearYear(rows []ghoFact, target, maxGap int) (ghoFact, bool) {
	best := ghoFact{}
	bestGap := maxGap + 1
	found := false
	for _, r := range rows {
		if r.NumericValue == nil {
			continue
		}
		gap := r.TimeDim - target
		if gap < 0 {
			gap = -gap
		}
		if gap < bestGap || (gap == bestGap && found && r.TimeDim < best.TimeDim) {
			best, bestGap, found = r, gap, true
		}
	}
	return best, found
}

// defaultLookbackYears bounds latest-value scans: GHO indicators are
// published with a lag, and whole country tables can take over a minute.
const defaultLookbackYears = 12

// sinceClause returns the TimeDim lower bound for a latest-value scan.
// since > 0 is an explicit year; since == 0 uses the default lookback;
// since < 0 disables the bound.
func sinceClause(since int) (string, int) {
	switch {
	case since < 0:
		return "", 0
	case since == 0:
		since = time.Now().Year() - defaultLookbackYears
	}
	return "TimeDim ge " + strconv.Itoa(since), since
}

// round2 rounds for display without losing JSON numeric type.
func round2(v float64) float64 {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// wantsRowExport reports whether --csv or --plain was requested. Those
// formats need one record per row, not the nested answer object.
func wantsRowExport(flags *rootFlags) bool {
	return flags != nil && (flags.csv || flags.plain)
}

// emitRows prints the condensed display rows as a human table, the caller's
// export rows for --csv/--plain, or the full answer object as filtered JSON.
// export is a slice of full records (never the display rows) so CSV/plain
// keep every field and --select resolves against the exported field names.
func emitRows(w io.Writer, flags *rootFlags, payload any, rows []map[string]any, export any) error {
	if wantsRowExport(flags) {
		if v := reflect.ValueOf(export); !v.IsValid() || (v.Kind() == reflect.Slice && v.IsNil()) {
			export = []map[string]any{}
		}
		return printJSONFiltered(w, export, flags)
	}
	if wantsHumanTable(w, flags) {
		if len(rows) == 0 {
			_, err := fmt.Fprintln(w, "no matching rows")
			return err
		}
		return printAutoTable(w, rows)
	}
	return printJSONFiltered(w, payload, flags)
}

// floatOrNil dereferences an optional float.
func floatOrNil(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}
