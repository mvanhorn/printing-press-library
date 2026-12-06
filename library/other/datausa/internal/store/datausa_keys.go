// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written Data USA storage key helpers so Tesseract data rows are keyed
// by their query and drilldown values rather than measure values.

package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
)

// MergePathQueryParams combines any query string embedded on rawPath (such as
// ?filters=... appended by array query helpers) with the explicit params map.
func MergePathQueryParams(rawPath string, params map[string]string) map[string]string {
	var merged map[string]string
	if _, rawQuery, ok := strings.Cut(rawPath, "?"); ok && rawQuery != "" {
		if parsed, err := url.ParseQuery(rawQuery); err == nil && len(parsed) > 0 {
			merged = make(map[string]string, len(parsed)+len(params))
			for k, vals := range parsed {
				cleaned := make([]string, 0, len(vals))
				for _, v := range vals {
					if trimmed := strings.TrimSpace(v); trimmed != "" {
						cleaned = append(cleaned, trimmed)
					}
				}
				if len(cleaned) == 0 {
					continue
				}
				sort.Strings(cleaned)
				merged[k] = strings.Join(cleaned, ",")
			}
		}
	}
	if len(params) == 0 {
		return merged
	}
	if merged == nil {
		merged = make(map[string]string, len(params))
	}
	for k, v := range params {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			merged[k] = trimmed
		}
	}
	return merged
}

// ResolveDataStorageID computes a deterministic storage key for a Tesseract
// data.jsonrecords row using the normalized query identity and the row's
// drilldown/dimension values, deliberately excluding measure values so API
// revisions update the existing stored row instead of creating duplicates.
func ResolveDataStorageID(queryParams map[string]string, obj map[string]any) string {
	if len(obj) == 0 {
		return ""
	}
	queryKey := canonicalDataQueryParams(queryParams)
	drilldownCols := dataDrilldownColumns(queryParams)
	measureCols, hasDerived := dataMeasureColumns(queryParams)
	rowKey := dataRowIdentityFields(obj, drilldownCols, measureCols, hasDerived)
	if len(queryKey) == 0 && len(rowKey) == 0 {
		return parameterSnapshotID(obj)
	}
	var payload map[string]any
	if len(queryKey) > 0 {
		payload = map[string]any{
			"query": queryKey,
			"row":   rowKey,
		}
	} else {
		payload = map[string]any{
			"row": rowKey,
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil || len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "pp:data:" + hex.EncodeToString(sum[:16])
}

func canonicalDataQueryParams(params map[string]string) map[string]string {
	if len(params) == 0 {
		return nil
	}
	out := make(map[string]string, len(params))
	for rawKey, rawVal := range params {
		k := strings.ToLower(strings.TrimSpace(rawKey))
		v := strings.TrimSpace(rawVal)
		if k == "" || v == "" {
			continue
		}
		switch k {
		case "limit", "sort", "offset", "page", "cursor", "after", "before":
			// Pagination and ordering do not change the identity of a row.
			continue
		case "filters", "properties":
			if v == "[]" {
				continue
			}
		case "sparse":
			if strings.EqualFold(v, "true") {
				continue
			}
		case "parents":
			if strings.EqualFold(v, "false") {
				continue
			}
		case "drilldowns", "measures":
			v = normalizeCSVParam(v)
			if v == "" {
				continue
			}
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeCSVParam(v string) string {
	parts := strings.Split(v, ",")
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return ""
	}
	sort.Strings(cleaned)
	return strings.Join(cleaned, ",")
}

func dataMeasureColumns(params map[string]string) (map[string]bool, bool) {
	if len(params) == 0 {
		return nil, false
	}
	cols := map[string]bool{}
	var base []string
	addMeasure := func(name string) {
		m := strings.ToLower(strings.TrimSpace(name))
		if m == "" {
			return
		}
		if !cols[m] {
			cols[m] = true
			base = append(base, m)
		}
	}
	for k, v := range params {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "measures":
			for _, part := range strings.Split(v, ",") {
				addMeasure(part)
			}
		}
	}
	hasDerived := false
	for k, v := range params {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "growth":
			if strings.TrimSpace(v) != "" {
				hasDerived = true
				for _, part := range strings.Split(v, ",") {
					if _, m, ok := strings.Cut(strings.TrimSpace(part), "."); ok {
						addMeasure(m)
					}
				}
			}
		case "ranking":
			if strings.TrimSpace(v) != "" {
				hasDerived = true
				for _, part := range strings.Split(v, ",") {
					addMeasure(part)
				}
			}
		case "alias":
			for _, part := range strings.Split(v, ",") {
				part = strings.TrimSpace(part)
				orig, aliased, ok := strings.Cut(part, ":")
				if !ok {
					orig, aliased, ok = strings.Cut(part, "=")
				}
				if ok && cols[strings.ToLower(strings.TrimSpace(orig))] {
					addMeasure(aliased)
				}
			}
		}
	}
	for _, m := range base {
		cols[m+" growth"] = true
		cols[m+" growth value"] = true
		cols[m+" growth pct"] = true
		cols[m+" ranking"] = true
		cols[m+" moe"] = true
	}
	return cols, hasDerived
}

func dataDrilldownColumns(params map[string]string) map[string]bool {
	if len(params) == 0 {
		return nil
	}
	cols := map[string]bool{}
	addDrilldown := func(name string) {
		d := strings.ToLower(strings.TrimSpace(name))
		if d == "" {
			return
		}
		cols[d] = true
		cols[d+" id"] = true
		cols["id "+d] = true
		if idx := strings.LastIndex(d, "."); idx >= 0 && idx+1 < len(d) {
			if leaf := strings.TrimSpace(d[idx+1:]); leaf != "" {
				cols[leaf] = true
				cols[leaf+" id"] = true
				cols["id "+leaf] = true
			}
		}
	}
	for k, v := range params {
		if strings.EqualFold(strings.TrimSpace(k), "drilldowns") {
			for _, part := range strings.Split(v, ",") {
				addDrilldown(part)
			}
		}
	}
	if len(cols) == 0 {
		return nil
	}
	for k, v := range params {
		if strings.EqualFold(strings.TrimSpace(k), "alias") {
			for _, part := range strings.Split(v, ",") {
				part = strings.TrimSpace(part)
				orig, aliased, ok := strings.Cut(part, ":")
				if !ok {
					orig, aliased, ok = strings.Cut(part, "=")
				}
				if ok && cols[strings.ToLower(strings.TrimSpace(orig))] {
					addDrilldown(aliased)
				}
			}
		}
	}
	return cols
}

func dataRowIdentityFields(obj map[string]any, drilldownCols, measureCols map[string]bool, hasDerived bool) map[string]any {
	out := make(map[string]any, len(obj))
	for k, v := range obj {
		lk := strings.ToLower(strings.TrimSpace(k))
		// Requested drilldown columns (including aliases such as Year:observed_at
		// or Year:timestamp) identify the row and must never be stripped by the
		// generic volatile-key filter.
		if drilldownCols[lk] {
			if scalar, ok := fingerprintScalar(v); ok {
				out[k] = scalar
			}
			continue
		}
		if isVolatileParameterKey(k) {
			continue
		}
		if len(measureCols) > 0 {
			if measureCols[lk] {
				continue
			}
			if hasDerived && (strings.HasSuffix(lk, " growth") || strings.HasSuffix(lk, " growth value") || strings.HasSuffix(lk, " ranking")) {
				continue
			}
			if scalar, ok := fingerprintScalar(v); ok {
				out[k] = scalar
			}
			continue
		}
		if !isDataDimensionField(k, v) {
			continue
		}
		if scalar, ok := fingerprintScalar(v); ok {
			out[k] = scalar
		}
	}
	return out
}

func isDataDimensionField(key string, value any) bool {
	lk := strings.ToLower(strings.TrimSpace(key))
	if lk == "" {
		return false
	}
	if lk == "id" || strings.HasSuffix(lk, " id") || strings.HasSuffix(lk, "_id") || strings.HasPrefix(lk, "id ") {
		return true
	}
	switch lk {
	case "year", "quarter", "month", "date", "time", "week", "day":
		return true
	}
	switch t := value.(type) {
	case string:
		return strings.TrimSpace(t) != ""
	case bool:
		return true
	default:
		return false
	}
}
