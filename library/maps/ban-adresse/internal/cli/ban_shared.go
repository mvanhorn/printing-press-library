// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the BAN novel commands (validate, crosscheck,
// triage, dedupe, batch geocode).

package cli

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/maps/ban-adresse/internal/client"
)

// banFeature is the subset of a BAN GeoJSON feature the novel commands use.
type banFeature struct {
	Geometry struct {
		Coordinates []float64 `json:"coordinates"`
	} `json:"geometry"`
	Properties struct {
		Label       string  `json:"label"`
		Score       float64 `json:"score"`
		Type        string  `json:"type"`
		ID          string  `json:"id"`
		BanID       string  `json:"banId"`
		HouseNumber string  `json:"housenumber"`
		Street      string  `json:"street"`
		Postcode    string  `json:"postcode"`
		Citycode    string  `json:"citycode"`
		City        string  `json:"city"`
		Context     string  `json:"context"`
	} `json:"properties"`
}

type banFeatureCollection struct {
	Features []banFeature `json:"features"`
}

// banMatch is the flattened match shape the novel commands print.
type banMatch struct {
	Label       string  `json:"label"`
	Score       float64 `json:"score"`
	Type        string  `json:"type"`
	ID          string  `json:"id,omitempty"`
	BanID       string  `json:"ban_id,omitempty"`
	HouseNumber string  `json:"housenumber,omitempty"`
	Street      string  `json:"street,omitempty"`
	Postcode    string  `json:"postcode,omitempty"`
	Citycode    string  `json:"citycode,omitempty"`
	City        string  `json:"city,omitempty"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
}

func (f banFeature) match() banMatch {
	m := banMatch{
		Label:       f.Properties.Label,
		Score:       f.Properties.Score,
		Type:        f.Properties.Type,
		ID:          f.Properties.ID,
		BanID:       f.Properties.BanID,
		HouseNumber: f.Properties.HouseNumber,
		Street:      f.Properties.Street,
		Postcode:    f.Properties.Postcode,
		Citycode:    f.Properties.Citycode,
		City:        f.Properties.City,
	}
	if len(f.Geometry.Coordinates) >= 2 {
		m.Lon = f.Geometry.Coordinates[0]
		m.Lat = f.Geometry.Coordinates[1]
	}
	return m
}

// banSearch runs GET /search on the address index and decodes the features.
func banSearch(ctx context.Context, c *client.Client, q string, limit int, filters map[string]string) ([]banFeature, error) {
	params := map[string]string{
		"q":     q,
		"index": "address",
		"limit": strconv.Itoa(limit),
	}
	for k, v := range filters {
		if strings.TrimSpace(v) != "" {
			params[k] = strings.TrimSpace(v)
		}
	}
	raw, err := c.Get(ctx, "/search", params)
	if err != nil {
		return nil, err
	}
	var fc banFeatureCollection
	if err := json.Unmarshal(raw, &fc); err != nil {
		return nil, fmt.Errorf("decoding /search response: %w", err)
	}
	return fc.Features, nil
}

// haversineMeters returns the great-circle distance between two WGS84 points.
func haversineMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadius = 6371008.8
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadius * math.Asin(math.Min(1, math.Sqrt(a)))
}

// splitList turns "a,b" or `["a","b"]` into a clean string slice.
func splitList(v string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if strings.HasPrefix(v, "[") {
		var arr []string
		if err := json.Unmarshal([]byte(v), &arr); err == nil {
			return arr
		}
	}
	out := make([]string, 0)
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// normalizeListFlag accepts comma-separated or JSON-array input and returns a
// JSON array string, which the multipart encoder expands into repeated parts.
func normalizeListFlag(v string) string {
	items := splitList(v)
	if items == nil {
		// Empty input becomes an empty array, which the multipart encoder
		// expands to zero parts instead of failing JSON validation.
		return "[]"
	}
	b, _ := json.Marshal(items)
	return string(b)
}

// csvTable is a parsed CSV file: header plus rows.
type csvTable struct {
	Header []string
	Rows   [][]string
	// Lines holds the 1-based physical line where each row starts, so
	// quoted multi-line fields do not skew reported line numbers.
	Lines []int
	// Comma is the detected field delimiter (',' when unset).
	Comma rune
}

// lineOf returns the source line of row i.
func (t csvTable) lineOf(i int) int {
	if i >= 0 && i < len(t.Lines) {
		return t.Lines[i]
	}
	return i + 2
}

// detectDelimiter picks the most frequent of ; , tab | on the header line.
func detectDelimiter(header []byte) rune {
	if i := bytes.IndexByte(header, '\n'); i >= 0 {
		header = header[:i]
	}
	// Count separators outside double-quoted cells only.
	counts := map[rune]int{}
	inQuotes := false
	for _, r := range string(header) {
		switch {
		case r == '"':
			inQuotes = !inQuotes
		case !inQuotes:
			counts[r]++
		}
	}
	best, bestN := ',', 0
	for _, d := range []rune{',', ';', '\t', '|'} {
		if counts[d] > bestN {
			best, bestN = d, counts[d]
		}
	}
	return best
}

func (t csvTable) index(col string) int {
	for i, h := range t.Header {
		if strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")), col) {
			return i
		}
	}
	return -1
}

func (t csvTable) get(row []string, col string) string {
	i := t.index(col)
	if i < 0 || i >= len(row) {
		return ""
	}
	return row[i]
}

func readCSVTable(r io.Reader) (csvTable, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return csvTable{}, fmt.Errorf("reading CSV: %w", err)
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	comma := detectDelimiter(data)
	cr := csv.NewReader(bytes.NewReader(data))
	cr.Comma = comma
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	t := csvTable{Comma: comma, Rows: make([][]string, 0), Lines: make([]int, 0)}
	first := true
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return csvTable{}, fmt.Errorf("reading CSV: %w", err)
		}
		if first {
			t.Header = rec
			first = false
			continue
		}
		line, _ := cr.FieldPos(0)
		t.Rows = append(t.Rows, rec)
		t.Lines = append(t.Lines, line)
	}
	if first {
		return csvTable{}, fmt.Errorf("CSV is empty: a header row is required")
	}
	return t, nil
}

func readCSVFile(path string) (csvTable, error) {
	f, err := os.Open(path) // #nosec G304 -- path is the user-supplied input CSV
	if err != nil {
		return csvTable{}, err
	}
	defer f.Close()
	return readCSVTable(f)
}

func writeCSVTable(w io.Writer, t csvTable) error {
	cw := csv.NewWriter(w)
	if t.Comma != 0 {
		cw.Comma = t.Comma
	}
	if err := cw.Write(t.Header); err != nil {
		return err
	}
	if err := cw.WriteAll(t.Rows); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}

// tableRecords converts rows into header-keyed maps for JSON output.
func tableRecords(t csvTable) []map[string]string {
	out := make([]map[string]string, 0, len(t.Rows))
	for _, row := range t.Rows {
		rec := make(map[string]string, len(t.Header))
		for i, h := range t.Header {
			if i < len(row) {
				rec[h] = row[i]
			} else {
				rec[h] = ""
			}
		}
		out = append(out, rec)
	}
	return out
}

// csvGeocodeOptions configures a /search/csv batch run.
type csvGeocodeOptions struct {
	Columns        []string
	PostcodeColumn string
	CitycodeColumn string
	ChunkSize      int
}

// geocodeCSVChunked posts the table to /search/csv in chunks of ChunkSize data
// rows and returns the merged enriched table plus the number of chunks sent.
func geocodeCSVChunked(ctx context.Context, c *client.Client, in csvTable, opts csvGeocodeOptions) (csvTable, int, error) {
	for _, col := range append(append([]string{}, opts.Columns...), opts.PostcodeColumn, opts.CitycodeColumn) {
		if col != "" && in.index(col) < 0 {
			return csvTable{}, 0, usageErr(fmt.Errorf("column %q is not in the CSV header (%s)", col, strings.Join(in.Header, ", ")))
		}
	}
	size := opts.ChunkSize
	if size <= 0 {
		size = 2000
	}
	fields := map[string]string{}
	if len(opts.Columns) > 0 {
		b, _ := json.Marshal(opts.Columns)
		fields["columns"] = string(b)
	}
	if opts.PostcodeColumn != "" {
		fields["postcode"] = opts.PostcodeColumn
	}
	if opts.CitycodeColumn != "" {
		fields["citycode"] = opts.CitycodeColumn
	}
	headers := map[string]string{"X-Printing-Press-Binary-Response": "true"}

	var merged csvTable
	chunks := 0
	for start := 0; start < len(in.Rows) || (start == 0 && len(in.Rows) == 0); start += size {
		end := start + size
		if end > len(in.Rows) {
			end = len(in.Rows)
		}
		// A UTF-8 BOM on every chunk stops the server from guessing a legacy
		// encoding for small chunks, which mangles accented addresses. Chunks
		// are always re-encoded comma-delimited: the server's own delimiter
		// sniffing fails on small semicolon chunks ("column name is unknown").
		var buf bytes.Buffer
		buf.WriteString("\ufeff")
		if err := writeCSVTable(&buf, csvTable{Header: in.Header, Rows: in.Rows[start:end], Comma: ','}); err != nil {
			return csvTable{}, chunks, err
		}
		tmp, err := os.CreateTemp("", "ban-adresse-chunk-*.csv")
		if err != nil {
			return csvTable{}, chunks, err
		}
		tmpPath := tmp.Name()
		_, werr := tmp.Write(buf.Bytes())
		cerr := tmp.Close()
		if werr != nil || cerr != nil {
			_ = os.Remove(tmpPath)
			return csvTable{}, chunks, fmt.Errorf("writing chunk file: %v %v", werr, cerr)
		}
		data, _, err := c.PostMultipartWithParamsAndHeaders(ctx, "/search/csv", nil, fields, map[string]string{"data": tmpPath}, headers)
		_ = os.Remove(tmpPath)
		if err != nil {
			return csvTable{}, chunks, fmt.Errorf("chunk %d (rows %d-%d): %w", chunks+1, start+1, end, err)
		}
		chunks++
		part, err := readCSVTable(bytes.NewReader(data))
		if err != nil {
			return csvTable{}, chunks, fmt.Errorf("chunk %d: %w", chunks, err)
		}
		// Rows are merged positionally and later mapped back to source lines,
		// so every chunk must echo the same header and exactly one output row
		// per input row. Anything else would misplace values or line numbers.
		if want := end - start; len(part.Rows) != want {
			return csvTable{}, chunks, fmt.Errorf("chunk %d (rows %d-%d): geocoder returned %d rows, want %d", chunks, start+1, end, len(part.Rows), want)
		}
		if merged.Header == nil {
			merged.Header = part.Header
			merged.Comma = part.Comma
		} else if !slices.Equal(merged.Header, part.Header) {
			return csvTable{}, chunks, fmt.Errorf("chunk %d (rows %d-%d): geocoder returned a different column header than chunk 1", chunks, start+1, end)
		}
		merged.Rows = append(merged.Rows, part.Rows...)
		if len(in.Rows) == 0 {
			break
		}
	}
	merged.Lines = in.Lines
	return merged, chunks, nil
}

func parseFloatOr(s string, def float64) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	// NaN and Inf parse cleanly but compare false against every threshold,
	// so an unreadable score would pass as trusted. Treat them as missing.
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f
}

// requireFiniteFlags rejects NaN/Inf float flags. NaN compares false against
// every threshold, so "--min-score NaN" would silently accept every match.
func requireFiniteFlags(vals map[string]float64) error {
	names := make([]string, 0, len(vals))
	for n := range vals {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		if v := vals[n]; math.IsNaN(v) || math.IsInf(v, 0) {
			return usageErr(fmt.Errorf("--%s must be a finite number", n))
		}
	}
	return nil
}
