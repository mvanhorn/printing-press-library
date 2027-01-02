// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/client"
)

// odsField is one column of an Opendatasoft dataset schema.
type odsField struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Label string `json:"label,omitempty"`
}

// odsDataset is the subset of dataset metadata the novel commands use.
type odsDataset struct {
	DatasetID    string     `json:"dataset_id"`
	Title        string     `json:"title,omitempty"`
	Publisher    string     `json:"publisher,omitempty"`
	Modified     string     `json:"modified,omitempty"`
	RecordsCount int64      `json:"records_count"`
	License      string     `json:"license,omitempty"`
	Fields       []odsField `json:"fields"`
}

// parseODSDataset decodes one dataset object as returned by
// GET /catalog/datasets/{id} or one element of GET /catalog/datasets results.
func parseODSDataset(raw json.RawMessage) (odsDataset, error) {
	var wire struct {
		DatasetID string     `json:"dataset_id"`
		Fields    []odsField `json:"fields"`
		Metas     struct {
			Default map[string]json.RawMessage `json:"default"`
		} `json:"metas"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return odsDataset{}, fmt.Errorf("decoding dataset: %w", err)
	}
	ds := odsDataset{DatasetID: wire.DatasetID, Fields: wire.Fields}
	if ds.Fields == nil {
		ds.Fields = make([]odsField, 0)
	}
	m := wire.Metas.Default
	ds.Title = metaString(m["title"])
	ds.Publisher = metaString(m["publisher"])
	ds.Modified = metaString(m["modified"])
	ds.License = metaString(m["license"])
	if v, ok := m["records_count"]; ok {
		var n float64
		if json.Unmarshal(v, &n) == nil {
			ds.RecordsCount = int64(n)
		}
	}
	return ds, nil
}

func metaString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return strings.Join(list, ", ")
	}
	return ""
}

func datasetPath(id string) string {
	return "/catalog/datasets/" + url.PathEscape(id)
}

// fetchODSDataset loads dataset metadata and schema from the live API.
// A 404 becomes a not-found error (exit 3).
func fetchODSDataset(ctx context.Context, c *client.Client, id string) (odsDataset, error) {
	data, err := c.Get(ctx, datasetPath(id), nil)
	if err != nil {
		var apiErr *client.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
			return odsDataset{}, notFoundErr(fmt.Errorf("dataset %q not found on this portal", id))
		}
		return odsDataset{}, classifyAPIErrorOnly(err)
	}
	return parseODSDataset(data)
}

// odsAPIError extracts the {error_code, message} body Opendatasoft returns.
type odsAPIError struct {
	Status    int    `json:"status"`
	ErrorCode string `json:"error_code"`
	Message   string `json:"message"`
}

func parseODSError(err error) (odsAPIError, bool) {
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		return odsAPIError{}, false
	}
	out := odsAPIError{Status: apiErr.StatusCode}
	for _, body := range []string{apiErr.RawBody, apiErr.Body} {
		if strings.TrimSpace(body) == "" {
			continue
		}
		var wire struct {
			ErrorCode string `json:"error_code"`
			Message   string `json:"message"`
		}
		if json.Unmarshal([]byte(body), &wire) == nil && (wire.ErrorCode != "" || wire.Message != "") {
			out.ErrorCode = wire.ErrorCode
			out.Message = wire.Message
			return out, true
		}
	}
	out.Message = apiErr.Body
	return out, true
}

var unknownFieldRe = regexp.MustCompile(`Unknown field: ([^\s.,]+)`)

// unknownFieldsFromMessage returns every field name an ODSQLError message
// reports as unknown.
func unknownFieldsFromMessage(msg string) []string {
	out := make([]string, 0)
	for _, m := range unknownFieldRe.FindAllStringSubmatch(msg, -1) {
		out = append(out, strings.Trim(m[1], "`'\""))
	}
	return out
}

// odsqlKeywords are ODSQL operators, literals, and keywords that look like
// identifiers but are not field names.
var odsqlKeywords = map[string]bool{
	"and": true, "or": true, "not": true, "in": true, "is": true, "null": true,
	"like": true, "as": true, "asc": true, "desc": true, "by": true, "true": true,
	"false": true, "geom": true, "date": true, "distinct": true, "all": true,
}

// odsqlIdentifiers returns candidate field names referenced by an ODSQL
// clause: bare identifiers that are not keywords, not function names (an
// identifier followed by "("), not inside string literals, and not aliases
// introduced by "as". Backquoted identifiers are returned verbatim.
func odsqlIdentifiers(clause string) []string {
	out := make([]string, 0)
	seen := map[string]bool{}
	add := func(s string) {
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	rs := []rune(clause)
	prevWord := ""
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case r == '"' || r == '\'':
			j := i + 1
			for j < len(rs) && rs[j] != r {
				if rs[j] == '\\' {
					j++
				}
				j++
			}
			i = j + 1
			prevWord = ""
		case r == '`':
			j := i + 1
			for j < len(rs) && rs[j] != '`' {
				j++
			}
			add(string(rs[i+1 : min(j, len(rs))]))
			i = j + 1
			prevWord = ""
		case unicode.IsLetter(r) || r == '_':
			j := i
			for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.IsDigit(rs[j]) || rs[j] == '_' || rs[j] == '.') {
				j++
			}
			word := string(rs[i:j])
			k := j
			for k < len(rs) && unicode.IsSpace(rs[k]) {
				k++
			}
			isCall := k < len(rs) && rs[k] == '('
			isGeomLiteral := k < len(rs) && rs[k] == '\'' && strings.EqualFold(word, "geom")
			lower := strings.ToLower(word)
			if !isCall && !isGeomLiteral && !odsqlKeywords[lower] && !strings.EqualFold(prevWord, "as") && !strings.Contains(word, ".") {
				add(word)
			}
			prevWord = word
			i = j
		case unicode.IsDigit(r):
			j := i
			for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.IsDigit(rs[j]) || rs[j] == '.') {
				j++
			}
			i = j
			prevWord = ""
		default:
			if !unicode.IsSpace(r) {
				prevWord = ""
			}
			i++
		}
	}
	return out
}

// odsqlAliases returns the aliases introduced with "as" in a select clause,
// so later clauses (order_by) can reference them without being flagged.
func odsqlAliases(selectClause string) map[string]bool {
	out := map[string]bool{}
	re := regexp.MustCompile(`(?i)\bas\s+([A-Za-z_][A-Za-z0-9_]*)`)
	for _, m := range re.FindAllStringSubmatch(selectClause, -1) {
		out[strings.ToLower(m[1])] = true
	}
	return out
}

// levenshtein returns the edit distance between a and b (case-insensitive).
func levenshtein(a, b string) int {
	ar, br := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(br)]
}

// suggestFields ranks schema fields by similarity to name (field name or
// label) and returns up to n names within a plausible edit distance.
func suggestFields(name string, fields []odsField, n int) []string {
	type scored struct {
		name string
		d    int
	}
	lname := strings.ToLower(name)
	list := make([]scored, 0, len(fields))
	for _, f := range fields {
		d := levenshtein(name, f.Name)
		if f.Label != "" {
			if ld := levenshtein(name, f.Label); ld < d {
				d = ld
			}
		}
		lf := strings.ToLower(f.Name)
		if lname != "" && (strings.Contains(lf, lname) || strings.Contains(lname, lf)) {
			d = min(d, 1)
		}
		limit := max(2, len([]rune(name))/2)
		if d <= limit {
			list = append(list, scored{f.Name, d})
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].d != list[j].d {
			return list[i].d < list[j].d
		}
		return list[i].name < list[j].name
	})
	out := make([]string, 0, n)
	for _, s := range list {
		if len(out) >= n {
			break
		}
		out = append(out, s.name)
	}
	return out
}

// isGeoType reports whether an ODS field type holds geometry.
func isGeoType(t string) bool {
	return t == "geo_point_2d" || t == "geo_shape"
}

// isRangeType reports whether min/max aggregates are meaningful for t.
func isRangeType(t string) bool {
	switch t {
	case "int", "double", "date", "datetime":
		return true
	}
	return false
}

// normalizePortalBaseURL turns "opendata.paris.fr", "https://opendata.paris.fr",
// or a full Explore API URL into https://<host>/api/explore/v2.1.
func normalizePortalBaseURL(portal string) (string, error) {
	p := strings.TrimSpace(portal)
	if p == "" {
		return "", fmt.Errorf("empty portal")
	}
	if !strings.Contains(p, "://") {
		p = "https://" + p
	}
	u, err := url.Parse(p)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid portal %q", portal)
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("portal %q must use https", portal)
	}
	return "https://" + u.Host + "/api/explore/v2.1", nil
}
