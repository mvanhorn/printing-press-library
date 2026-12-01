package snapshots

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
)

type Page struct {
	Rows     []map[string]any
	Meta     map[string]any
	Complete bool
	Total    *int
	HasMore  *bool
}

func decode(raw []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return errors.New("response must contain exactly one JSON value")
	}
	return nil
}

// Normalize handles the vendor's object arrays, items envelopes, columnar
// tables and single objects. A short page without an explicit end marker does
// not prove completeness.
func Normalize(raw json.RawMessage) (Page, error) {
	return normalizeOperation("", raw)
}

// NormalizeOperation extracts only the documented primary collection of a
// known read operation. Report arrays and nested resource details stay intact.
func NormalizeOperation(operation string, raw json.RawMessage) (Page, error) {
	return normalizeOperation(operation, raw)
}

func normalizeOperation(operation string, raw json.RawMessage) (Page, error) {
	p := Page{Rows: make([]map[string]any, 0), Meta: map[string]any{}}
	var value any
	if err := decode(raw, &value); err != nil {
		return p, err
	}
	if obj, ok := value.(map[string]any); ok {
		if success, exists := obj["ok"]; exists {
			if success != true {
				return p, errors.New("upstream returned an unsuccessful response")
			}
			data, exists := obj["data"]
			if !exists {
				return p, errors.New("successful upstream envelope has no data")
			}
			value = data
		}
	}
	switch v := value.(type) {
	case []any:
		rows, err := objectRows(v)
		if err != nil {
			return p, err
		}
		p.Rows = rows
	case map[string]any:
		if extracted, ok, err := documentedCollection(operation, v); err != nil {
			return p, err
		} else if ok {
			v = extracted
		}
		if m, ok := v["meta"].(map[string]any); ok {
			for k, x := range m {
				p.Meta[k] = x
			}
		}
		if columns, ok := v["columns"].([]any); ok {
			items, ok := v["rows"].([]any)
			if !ok {
				return p, errors.New("columnar response requires rows array")
			}
			names := make([]string, len(columns))
			seen := map[string]bool{}
			for i, c := range columns {
				name, ok := c.(string)
				if !ok || name == "" || seen[name] {
					return p, errors.New("column names must be unique nonempty strings")
				}
				names[i] = name
				seen[name] = true
			}
			for i, item := range items {
				cells, ok := item.([]any)
				if !ok || len(cells) != len(names) {
					return p, fmt.Errorf("columnar row %d has a different width than columns", i)
				}
				row := map[string]any{}
				for j, name := range names {
					row[name] = cells[j]
				}
				p.Rows = append(p.Rows, row)
			}
			p.Meta["columns"] = names
			for k, value := range v {
				if k != "columns" && k != "rows" && k != "meta" {
					p.Meta[k] = value
				}
			}
		} else {
			collection := ""
			for _, key := range []string{"items", "rows", "results"} {
				if _, ok := v[key].([]any); ok {
					collection = key
					break
				}
			}
			if collection != "" {
				var err error
				p.Rows, err = objectRows(v[collection].([]any))
				if err != nil {
					return p, err
				}
				for k, x := range v {
					if k != collection && k != "meta" {
						p.Meta[k] = x
					}
				}
			} else {
				p.Rows = append(p.Rows, v)
				p.Meta["single_object"] = true
			}
		}
	default:
		return p, fmt.Errorf("unsupported snapshot data shape %T; expected object or object array", value)
	}
	for _, k := range []string{"matched_count", "total", "total_count"} {
		if n, ok := integer(p.Meta[k]); ok && n >= 0 {
			p.Total = &n
			break
		}
	}
	for _, key := range []string{"has_more", "hasNextPage", "has_next_page"} {
		if more, ok := p.Meta[key].(bool); ok {
			if p.HasMore != nil && *p.HasMore != more {
				return p, errors.New("upstream pagination markers disagree")
			}
			value := more
			p.HasMore = &value
			p.Complete = !more
		}
	}
	if p.Total != nil && *p.Total == len(p.Rows) {
		p.Complete = true
	}
	if p.Total != nil && *p.Total < len(p.Rows) {
		return p, errors.New("upstream total is smaller than returned row count")
	}
	if p.HasMore != nil && *p.HasMore {
		p.Complete = false
	}
	return p, nil
}

// Explicit paths prevent summary/report arrays from becoming resource rows.
func documentedCollection(operation string, envelope map[string]any) (map[string]any, bool, error) {
	paths := map[string][]string{
		"automationsSearch": {"automations"}, "ideasSearch": {"ideas"},
		"projectsList": {"projects"}, "tasksSearch": {"tasks"},
		"sharedCalendarsList": {"data"}, "macrosList": {"data"},
		"trendListenersList": {"data", "listeners"}, "mediaSearch": {"data"},
		"boostsList": {"data"}, "knowledgeList": {"knowledge"},
		"networksList": {"networks"}, "queuesList": {"queues"},
		"usersGroupsList": {"user_groups"}, "calendarsList": {"external_calendars"},
		"trendsSearch": {"data", "trends"}, "trendListenersMatches": {"data", "matches"},
		"devicesList": {"devices_by_entity"}, "tasksMy": {"groups"},
	}
	path, known := paths[operation]
	if !known {
		return nil, false, nil
	}
	// Preserve every sibling (folders, totals, summaries and response context)
	// in the same hierarchy while exposing traversal metadata at the top level.
	metadata := map[string]any{}
	var walk func(map[string]any, int) ([]any, map[string]any, error)
	walk = func(node map[string]any, depth int) ([]any, map[string]any, error) {
		remaining := map[string]any{}
		for k, value := range node {
			if k != path[depth] {
				remaining[k] = value
				if k == "meta" {
					if m, ok := value.(map[string]any); ok {
						for mk, mv := range m {
							metadata[mk] = mv
						}
					}
				} else {
					metadata[k] = value
				}
			}
		}
		value, exists := node[path[depth]]
		if !exists {
			return nil, nil, fmt.Errorf("%s response lacks documented collection %s", operation, path[depth])
		}
		if depth+1 < len(path) {
			child, ok := value.(map[string]any)
			if !ok {
				return nil, nil, fmt.Errorf("%s collection envelope %s must be an object", operation, path[depth])
			}
			rows, siblings, err := walk(child, depth+1)
			if err != nil {
				return nil, nil, err
			}
			if len(siblings) > 0 {
				remaining[path[depth]] = siblings
			}
			return rows, remaining, nil
		}
		if operation == "devicesList" || operation == "tasksMy" {
			groups, ok := value.(map[string]any)
			if !ok {
				return nil, nil, fmt.Errorf("%s grouped collection must be an object", operation)
			}
			keys := make([]string, 0, len(groups))
			for key := range groups {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			rows := make([]any, 0)
			memberships := map[string]any{}
			for _, key := range keys {
				items, ok := groups[key].([]any)
				if !ok {
					return nil, nil, fmt.Errorf("%s collection group must be an array", operation)
				}
				indices := make([]int, 0, len(items))
				for _, item := range items {
					indices = append(indices, len(rows))
					rows = append(rows, item)
				}
				memberships[key] = indices
			}
			metadata["collection_groups"] = memberships
			return rows, remaining, nil
		}
		rows, ok := value.([]any)
		if !ok {
			return nil, nil, fmt.Errorf("%s documented collection %s must be an array", operation, path[depth])
		}
		return rows, remaining, nil
	}
	rows, siblings, err := walk(envelope, 0)
	if err != nil {
		return nil, false, err
	}
	metadata["response_envelope"] = siblings
	return map[string]any{"items": rows, "meta": metadata}, true, nil
}

func objectRows(values []any) ([]map[string]any, error) {
	rows := make([]map[string]any, 0, len(values))
	for i, value := range values {
		m, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("collection row %d is not an object", i)
		}
		rows = append(rows, m)
	}
	return rows, nil
}

func integer(value any) (int, bool) {
	switch v := value.(type) {
	case json.Number:
		n, e := v.Int64()
		return int(n), e == nil
	case float64:
		n := int(v)
		return n, v == float64(n)
	case int:
		return v, true
	case int64:
		return int(v), true
	}
	return 0, false
}

// SelectionScope omits traversal and projection controls from selection while
// returning projection separately. JSON numbers preserve their exact identity.
func SelectionScope(input map[string]any) (map[string]any, []string, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, nil, err
	}
	var scope map[string]any
	if err := decode(raw, &scope); err != nil {
		return nil, nil, err
	}
	if scope == nil {
		scope = map[string]any{}
	}
	projection := make([]string, 0)
	if fields, ok := scope["fields"].([]any); ok {
		for _, field := range fields {
			s, ok := field.(string)
			if !ok {
				return nil, nil, errors.New("fields must be an array of strings")
			}
			projection = append(projection, s)
		}
	}
	if fields, exists := scope["fields"]; exists {
		if _, ok := fields.([]any); !ok {
			return nil, nil, errors.New("fields must be an array of strings")
		}
	}
	if fields, ok := scope["fields"].([]string); ok {
		projection = append(projection, fields...)
	}
	for _, k := range []string{"limit", "skip", "offset", "cursor", "page", "fields"} {
		delete(scope, k)
	}
	sort.Strings(projection)
	return scope, projection, nil
}

// Compatible requires identical endpoint, filters and projected fields. It does
// not infer that records leaving a filtered selection were deleted.
func Compatible(a, b Snapshot) bool {
	if a.Operation != b.Operation {
		return false
	}
	aa, _ := json.Marshal(a.Scope)
	bb, _ := json.Marshal(b.Scope)
	if !bytes.Equal(aa, bb) {
		return false
	}
	ap := append([]string{}, a.Projection...)
	bp := append([]string{}, b.Projection...)
	sort.Strings(ap)
	sort.Strings(bp)
	aa, _ = json.Marshal(ap)
	bb, _ = json.Marshal(bp)
	return bytes.Equal(aa, bb)
}
