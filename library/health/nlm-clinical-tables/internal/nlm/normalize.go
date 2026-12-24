// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package nlm

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Item is one named search hit.
type Item map[string]any

// Result is the named form of a search response.
type Result struct {
	Table    string `json:"table"`
	Total    int    `json:"total"`
	Returned int    `json:"returned"`
	// TotalCapped is true when the service reports exactly its 10,000 total
	// cap, meaning the real match count may be higher.
	TotalCapped bool   `json:"total_capped,omitempty"`
	Items       []Item `json:"items"`
}

// DisplayCodeColumnKey holds a "code" display column whose value differs
// from the item code (the caller passed a cf other than code).
const DisplayCodeColumnKey = "code_column"

// TotalCap is the maximum total the service reports.
const TotalCap = 10000

// WindowCap is the maximum offset+count the service will page through.
const WindowCap = 7500

// PrepareParams returns a copy of params with the table's default display
// fields filled in when the caller did not pass df, so the positional display
// columns can be labeled with field names. Non-search paths are returned as-is.
func PrepareParams(path string, params map[string]string) map[string]string {
	t, ok := TableForPath(path)
	if !ok {
		return params
	}
	out := make(map[string]string, len(params)+1)
	for k, v := range params {
		out[k] = v
	}
	if strings.TrimSpace(out["df"]) == "" {
		out["df"] = strings.Join(t.Display, ",")
	}
	// The documented sf default for some tables (icd10cm) only searches the
	// code, so a word like "diab" finds nothing. Search the registry's fields.
	if strings.TrimSpace(out["sf"]) == "" && len(t.Search) > 0 {
		out["sf"] = strings.Join(t.Search, ",")
	}
	return out
}

// FieldKey turns an API field name into a JSON key that works with dotted
// --select paths ("name.full" becomes "name_full").
func FieldKey(field string) string {
	field = strings.TrimSpace(field)
	if i := strings.IndexByte(field, ':'); i >= 0 {
		field = field[i+1:]
	}
	return strings.ReplaceAll(field, ".", "_")
}

func splitFields(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Normalize converts a positional search response
// [total, codes, extra, display, code_systems?] into a named Result.
// It returns ok=false (and leaves the caller to keep the raw body) when the
// body is not a positional search response.
func Normalize(table string, params map[string]string, raw []byte) (Result, bool) {
	var parts []json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil || len(parts) < 4 {
		return Result{}, false
	}
	var total float64
	if err := json.Unmarshal(parts[0], &total); err != nil {
		return Result{}, false
	}
	var codes []any
	if err := json.Unmarshal(parts[1], &codes); err != nil {
		return Result{}, false
	}
	var extra map[string][]any
	_ = json.Unmarshal(parts[2], &extra)
	var display [][]any
	_ = json.Unmarshal(parts[3], &display)
	var systems []any
	if len(parts) > 4 {
		_ = json.Unmarshal(parts[4], &systems)
	}
	df := splitFields(params["df"])
	if len(df) == 0 {
		if t, ok := Lookup(table); ok {
			df = t.Display
		}
	}
	res := Result{Table: table, Total: int(total), Returned: len(codes), TotalCapped: int(total) == TotalCap, Items: make([]Item, 0, len(codes))}
	for i, code := range codes {
		it := Item{"code": codeString(code)}
		if i < len(display) {
			for j, v := range display[i] {
				key := "display_" + strconv.Itoa(j)
				if j < len(df) {
					key = FieldKey(df[j])
				}
				if key == "code" {
					// A requested "code" display column normally repeats the
					// item code. With a custom cf the item code holds another
					// field, so keep the display column under its own key.
					if c, ok := v.(string); ok && c == it.Code() {
						continue
					}
					key = DisplayCodeColumnKey
				}
				it[key] = v
			}
		}
		for k, vals := range extra {
			if i < len(vals) {
				it[FieldKey(k)] = vals[i]
			}
		}
		if i < len(systems) && systems[i] != nil {
			it["code_system"] = systems[i]
		}
		res.Items = append(res.Items, it)
	}
	return res, true
}

func codeString(v any) string {
	switch c := v.(type) {
	case string:
		return c
	case float64:
		return strconv.FormatFloat(c, 'f', -1, 64)
	case nil:
		return ""
	default:
		b, _ := json.Marshal(c)
		return string(b)
	}
}

// NormalizeBody normalizes a raw response body for an API path. Bodies that
// are not positional search responses are returned unchanged.
func NormalizeBody(path string, params map[string]string, raw []byte) []byte {
	t, ok := TableForPath(path)
	if !ok {
		return raw
	}
	res, ok := Normalize(t.Command, params, raw)
	if !ok {
		return raw
	}
	b, err := json.Marshal(res)
	if err != nil {
		return raw
	}
	return b
}

// Name returns the most readable name string for an item.
func (it Item) Name(t Table) string {
	for _, k := range []string{FieldKey(t.NameField), "name", "title", "text", "display", "consumer_name", "long_name", "DISPLAY_NAME"} {
		if v, ok := it[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Code returns the item code.
func (it Item) Code() string {
	s, _ := it["code"].(string)
	return s
}

// DisplayCode returns the human form of the item code: the dotted form for
// ICD-9-CM rows (which the service codes undotted, e.g. 25000 -> 250.00),
// otherwise the code itself.
func (it Item) DisplayCode() string {
	if d, ok := it["code_dotted"].(string); ok && strings.TrimSpace(d) != "" {
		return strings.TrimSpace(d)
	}
	return it.Code()
}
