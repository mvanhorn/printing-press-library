// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Shared helpers for the hand-written postcodes.io novel commands
// (enrich, check, distance, closest, rollup, locate).

package cli

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/maps/postcodes-io/internal/client"
)

// utf8BOM is stripped from the first CSV header cell (Excel exports add it).
const utf8BOM = "\xef\xbb\xbf"

// pcioBulkLimit is the documented per-request cap for POST /postcodes.
const pcioBulkLimit = 100

// pcioPostcodeRe matches a well-formed UK postcode (outward + inward code)
// after normalization to upper case with a single space.
var pcioPostcodeRe = regexp.MustCompile(`^[A-Z]{1,2}[0-9][A-Z0-9]? [0-9][A-Z]{2}$`)

// pcioOutwardRe matches a UK outward code such as SW1A, M1 or EH12.
var pcioOutwardRe = regexp.MustCompile(`^[A-Z]{1,2}[0-9][A-Z0-9]?$`)

// normalizePostcode upper-cases, strips all whitespace, then re-inserts the
// single space before the 3-character inward code. Inputs shorter than 5
// characters are returned upper-cased and compacted without a space.
func normalizePostcode(raw string) string {
	compact := strings.ToUpper(strings.Join(strings.Fields(raw), ""))
	if len(compact) < 5 {
		return compact
	}
	return compact[:len(compact)-3] + " " + compact[len(compact)-3:]
}

// compactPostcode is the normalized postcode without spaces; postcodes.io
// accepts both forms in paths.
func compactPostcode(raw string) string {
	return strings.ReplaceAll(normalizePostcode(raw), " ", "")
}

// isWellFormedPostcode reports whether raw matches the UK postcode format.
func isWellFormedPostcode(raw string) bool {
	return pcioPostcodeRe.MatchString(normalizePostcode(raw))
}

// haversineKm returns the great-circle distance in kilometres.
func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKm = 6371.0088
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return earthRadiusKm * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

const kmPerMile = 1.609344

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// parseDistance parses "15mi", "10km", "800m" or a bare number (km) into km.
func parseDistance(s string) (float64, error) {
	orig := s
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, nil
	}
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "km"):
		s = strings.TrimSuffix(s, "km")
	case strings.HasSuffix(s, "mi"):
		s, mult = strings.TrimSuffix(s, "mi"), kmPerMile
	case strings.HasSuffix(s, "m"):
		s, mult = strings.TrimSuffix(s, "m"), 0.001
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid distance %q (use e.g. 15mi, 10km, 800m)", orig)
	}
	return v * mult, nil
}

// isNotFound reports whether err is an upstream HTTP 404.
func isNotFound(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == 404
}

// pcioEnvelope is the {status, result} wrapper every postcodes.io response uses.
type pcioEnvelope struct {
	Status int             `json:"status"`
	Result json.RawMessage `json:"result"`
}

// getResult issues a GET and unwraps the result field. A 404 returns
// (nil, nil, true) so callers can treat "not found" as data.
func getResult(ctx context.Context, c *client.Client, path string, params map[string]string) (json.RawMessage, bool, error) {
	data, err := c.Get(ctx, path, params)
	if err != nil {
		if isNotFound(err) {
			return nil, true, nil
		}
		return nil, false, err
	}
	var env pcioEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, false, fmt.Errorf("decoding %s response: %w", path, err)
	}
	if len(env.Result) == 0 || string(env.Result) == "null" {
		return nil, true, nil
	}
	return env.Result, false, nil
}

// bulkLookup resolves postcodes through POST /postcodes in chunks of 100.
// The returned map is keyed by the caller's original input string; a nil
// value means postcodes.io did not recognise that postcode.
func bulkLookup(ctx context.Context, c *client.Client, inputs []string) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(inputs))
	unique := make([]string, 0, len(inputs))
	seen := map[string]bool{}
	for _, in := range inputs {
		if seen[in] {
			continue
		}
		seen[in] = true
		unique = append(unique, in)
	}
	for start := 0; start < len(unique); start += pcioBulkLimit {
		end := start + pcioBulkLimit
		if end > len(unique) {
			end = len(unique)
		}
		chunk := unique[start:end]
		data, _, err := c.PostQueryWithParams(ctx, "/postcodes", nil, map[string]any{"postcodes": chunk})
		if err != nil {
			return nil, fmt.Errorf("bulk lookup of postcodes %d-%d: %w", start+1, end, err)
		}
		var env struct {
			Result []struct {
				Query  string         `json:"query"`
				Result map[string]any `json:"result"`
			} `json:"result"`
		}
		if err := json.Unmarshal(data, &env); err != nil {
			return nil, fmt.Errorf("decoding bulk lookup response: %w", err)
		}
		// postcodes.io echoes each query in request order; align by index so
		// inputs that differ only in spacing/case still map back correctly.
		for i, item := range env.Result {
			key := item.Query
			if i < len(chunk) {
				key = chunk[i]
			}
			out[key] = item.Result
		}
		for _, in := range chunk {
			if _, ok := out[in]; !ok {
				out[in] = nil
			}
		}
	}
	return out, nil
}

// floatField reads a numeric field from a decoded postcode record.
func floatField(rec map[string]any, key string) (float64, bool) {
	switch v := rec[key].(type) {
	case float64:
		return v, true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	}
	return 0, false
}

// fieldString renders a record field (including dotted paths into nested
// objects such as codes.admin_district) as a flat string for CSV output.
func fieldString(rec map[string]any, path string) string {
	switch v := fieldValue(rec, path).(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

// openInput opens a file path, or stdin for "-".
func openInput(path string) (io.ReadCloser, error) {
	if path == "-" {
		return io.NopCloser(os.Stdin), nil
	}
	// The path is the operator-supplied input file this command exists to read.
	f, err := os.Open(filepath.Clean(path)) // #nosec G304 -- reading the user-named input file is the command's purpose
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	return f, nil
}

// readCSVTable reads all CSV records from path ("-" for stdin).
func readCSVTable(path string) ([][]string, error) {
	r, err := openInput(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	br := bufio.NewReader(r)
	if head, err := br.Peek(len(utf8BOM)); err == nil && string(head) == utf8BOM {
		_, _ = br.Discard(len(utf8BOM))
	}
	cr := csv.NewReader(br)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("reading CSV %s: %w", path, err)
	}
	return rows, nil
}

// columnIndex finds a header column case-insensitively; -1 when absent.
func columnIndex(header []string, name string) int {
	for i, h := range header {
		if strings.EqualFold(strings.TrimSpace(h), name) {
			return i
		}
	}
	return -1
}

// readPostcodeList reads postcodes from a CSV with a header column, or from
// a plain one-postcode-per-line file. Blank values are skipped.
func readPostcodeList(path, column string) ([]string, error) {
	rows, err := readCSVTable(path)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	idx := columnIndex(rows[0], column)
	start := 1
	if idx < 0 {
		if len(rows[0]) > 1 {
			return nil, usageErr(fmt.Errorf("column %q not found in %s header %v; pass --column", column, path, rows[0]))
		}
		idx, start = 0, firstDataRow(rows, column)
	}
	var out []string
	for _, row := range rows[start:] {
		if idx < len(row) && strings.TrimSpace(row[idx]) != "" {
			out = append(out, strings.TrimSpace(row[idx]))
		}
	}
	return out, nil
}

// pcioHeaderNames are first-row values treated as a header in one-column
// files, in addition to the caller's --column name.
var pcioHeaderNames = []string{"postcode", "postcodes", "post code", "post_code", "postal code", "postal_code", "pc", "pcd", "pcds", "zip"}

// firstDataRow returns 1 when a one-column file starts with a recognised
// header (the --column name or a common postcode header) followed by more
// rows, else 0. Any other first value is kept as data so malformed inputs
// still show up in reports.
func firstDataRow(rows [][]string, column string) int {
	if len(rows) < 2 || len(rows[0]) == 0 {
		return 0
	}
	first := strings.TrimSpace(rows[0][0])
	if column != "" && strings.EqualFold(first, column) {
		return 1
	}
	for _, h := range pcioHeaderNames {
		if strings.EqualFold(first, h) {
			return 1
		}
	}
	return 0
}

// validLatLon reports whether lat/lon are finite and in WGS84 range.
func validLatLon(lat, lon float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lon) && lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180
}

// outwardCode extracts a plausible outward code from free-form input:
// the whole compact string when it looks like an outcode, else everything
// before the 3-character inward code. Returns "" when nothing plausible.
func outwardCode(raw string) string {
	if parts := strings.Fields(strings.ToUpper(raw)); len(parts) > 1 {
		if pcioOutwardRe.MatchString(parts[0]) {
			return parts[0]
		}
		return ""
	}
	compact := strings.ToUpper(strings.Join(strings.Fields(raw), ""))
	if pcioOutwardRe.MatchString(compact) {
		return compact
	}
	if len(compact) > 3 && pcioOutwardRe.MatchString(compact[:len(compact)-3]) {
		return compact[:len(compact)-3]
	}
	return ""
}

// splitList splits a comma-separated flag value, dropping blanks.
func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// sortedKeys returns map keys in ascending order (deterministic output).
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// fieldValue returns a (possibly nested) field value for JSON output.
func fieldValue(rec map[string]any, path string) any {
	var cur any = rec
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[part]
	}
	return cur
}
