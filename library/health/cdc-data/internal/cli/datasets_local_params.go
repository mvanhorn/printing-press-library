package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// datasetLocalScope holds the Discovery API scope filters for a local
// catalog read. The local table mixes records saved by different searches
// (other asset types, other portals), so a local read must apply the same
// scope the API would, against each saved record's own resource.type and
// metadata.domain, before paging.
//
// search_context does not filter records. As in the API, it only chooses
// which category and tag fields --category and --tag match: the context
// domain's own classification.domain_category / domain_tags when set, the
// Socrata-wide classification.categories / tags otherwise.
type datasetLocalScope struct {
	domains       map[string]bool
	searchContext string
	types         map[string]bool
	categories    map[string]bool
	tags          map[string]bool
	limit         int
	offset        int
}

// validateDatasetPaging rejects paging values the API cannot serve, so both
// live and local reads fail with a usage error instead of a server error or a
// silently ignored flag.
func validateDatasetPaging(limit int, offset string) error {
	if limit < 0 {
		return fmt.Errorf("--limit must be 0 or greater, got %d", limit)
	}
	if offset = strings.TrimSpace(offset); offset != "" {
		if n, err := strconv.Atoi(offset); err != nil || n < 0 {
			return fmt.Errorf("--offset must be a whole number 0 or greater, got %q", offset)
		}
	}
	return nil
}

// datasetLocalParams splits catalog scope and paging params out of a local
// read so they are applied by datasetLocalScope after the generic local
// filters run. Live reads are returned unchanged with a nil scope.
func datasetLocalParams(dataSource string, params map[string]string) (map[string]string, *datasetLocalScope, error) {
	if dataSource != "local" {
		return params, nil, nil
	}
	scope := &datasetLocalScope{limit: -1}
	out := make(map[string]string, len(params))
	for k, v := range params {
		switch k {
		case "domains":
			scope.domains = splitScopeList(v, false)
		case "search_context":
			scope.searchContext = strings.ToLower(strings.TrimSpace(v))
		case "only":
			scope.types = splitScopeList(v, true)
		case "categories":
			scope.categories = splitScopeList(v, false)
		case "tags":
			scope.tags = splitScopeList(v, false)
		case "limit", "offset":
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || n < 0 {
				return nil, nil, fmt.Errorf("--%s must be a whole number 0 or greater, got %q", k, v)
			}
			if k == "limit" {
				scope.limit = n
			} else {
				scope.offset = n
			}
		default:
			out[k] = v
		}
	}
	return out, scope, nil
}

func splitScopeList(v string, assetType bool) map[string]bool {
	set := map[string]bool{}
	for _, part := range strings.Split(v, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if assetType {
			p = strings.TrimSuffix(p, "s") // the API accepts "datasets" and "dataset"
		}
		if p != "" {
			set[p] = true
		}
	}
	return set
}

// keep reports whether a saved Discovery record is inside the scope. A record
// without resource.type or metadata.domain fails closed when that filter is set.
func (s *datasetLocalScope) keep(item map[string]any) bool {
	var typ, domain string
	if r, ok := item["resource"].(map[string]any); ok {
		typ, _ = r["type"].(string)
	}
	if m, ok := item["metadata"].(map[string]any); ok {
		domain, _ = m["domain"].(string)
	}
	typ, domain = strings.ToLower(typ), strings.ToLower(domain)
	if len(s.types) > 0 && !s.types[typ] {
		return false
	}
	if len(s.domains) > 0 && !s.domains[domain] {
		return false
	}
	cls, _ := item["classification"].(map[string]any)
	catField, tagField := "categories", "tags"
	if s.searchContext != "" {
		catField, tagField = "domain_category", "domain_tags"
	}
	if len(s.categories) > 0 && !anyScopeMatch(cls[catField], s.categories) {
		return false
	}
	if len(s.tags) > 0 && !anyScopeMatch(cls[tagField], s.tags) {
		return false
	}
	return true
}

// anyScopeMatch reports whether a classification value (a string or a list
// of strings) contains any wanted value, case-insensitively like the API.
func anyScopeMatch(v any, want map[string]bool) bool {
	switch t := v.(type) {
	case string:
		return want[strings.ToLower(strings.TrimSpace(t))]
	case []any:
		for _, e := range t {
			if s, ok := e.(string); ok && want[strings.ToLower(strings.TrimSpace(s))] {
				return true
			}
		}
	}
	return false
}

// apply filters a local result array by scope, then applies offset and limit.
func (s *datasetLocalScope) apply(data json.RawMessage) (json.RawMessage, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf("reading local datasets: %w", err)
	}
	kept := make([]json.RawMessage, 0, len(items))
	for _, raw := range items {
		var obj map[string]any
		if json.Unmarshal(raw, &obj) != nil || !s.keep(obj) {
			continue
		}
		kept = append(kept, raw)
	}
	if s.offset >= len(kept) {
		kept = kept[:0]
	} else {
		kept = kept[s.offset:]
	}
	if s.limit >= 0 && len(kept) > s.limit {
		kept = kept[:s.limit]
	}
	return json.Marshal(kept)
}
