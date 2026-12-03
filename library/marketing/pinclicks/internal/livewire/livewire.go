package livewire

import (
	"bytes"
	"encoding/json"
	"fmt"
	xhtml "golang.org/x/net/html"
	stdhtml "html"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Call struct {
	Path, Method string
	Params       []any
}

var numRE = regexp.MustCompile(`^-?[0-9][0-9,]*(\.[0-9]+)?$`)
var drop = map[string]bool{"notifications": true, "mountedActions": true, "mountedActionsArguments": true, "mountedActionsData": true, "paginators": true, "data": true}

func doc(b []byte) (*xhtml.Node, error) { return xhtml.Parse(bytes.NewReader(b)) }
func walk(n *xhtml.Node, f func(*xhtml.Node) bool) *xhtml.Node {
	if f(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if x := walk(c, f); x != nil {
			return x
		}
	}
	return nil
}
func attr(n *xhtml.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}
func IsPage(b []byte) bool {
	n, e := doc(b)
	return e == nil && walk(n, func(x *xhtml.Node) bool { return attr(x, "wire:snapshot") != "" }) != nil
}

// IsPageComponent reports whether a Livewire component is a PinClicks page
// (Filament "app.domains.*" pages, or the Top Pins "top-pins" page) rather than
// a layout component such as a topbar that may render first.
func IsPageComponent(name string) bool {
	return strings.HasPrefix(name, "app.domains.") || name == "top-pins"
}

func ExtractSnapshot(b []byte) (string, error) {
	return ExtractSnapshotFor(b, IsPageComponent)
}
func ExtractSnapshotFor(b []byte, match func(string) bool) (string, error) {
	n, e := doc(b)
	if e != nil {
		return "", e
	}
	var first, chosen *xhtml.Node
	walk(n, func(x *xhtml.Node) bool {
		raw := attr(x, "wire:snapshot")
		if raw == "" {
			return false
		}
		if first == nil {
			first = x
		}
		if match != nil {
			var snap struct {
				Memo struct {
					Name string `json:"name"`
				} `json:"memo"`
			}
			if json.Unmarshal([]byte(raw), &snap) == nil && match(snap.Memo.Name) && chosen == nil {
				chosen = x
			}
		}
		return false
	})
	x := chosen
	if x == nil {
		x = first
	}
	if x == nil {
		return "", fmt.Errorf("livewire: snapshot not found")
	}
	// x/net/html already decoded the attribute's entities; decoding again would
	// corrupt literal "&quot;"/"&amp;" text inside the signed snapshot.
	return attr(x, "wire:snapshot"), nil
}
func ExtractCSRF(b []byte) (string, error) {
	n, e := doc(b)
	if e != nil {
		return "", e
	}
	x := walk(n, func(x *xhtml.Node) bool { return strings.EqualFold(x.Data, "meta") && attr(x, "name") == "csrf-token" })
	if x == nil || attr(x, "content") == "" {
		return "", fmt.Errorf("livewire: csrf token not found")
	}
	return attr(x, "content"), nil
}
func Unwrap(raw json.RawMessage) (json.RawMessage, error) {
	var v any
	if e := json.Unmarshal(raw, &v); e != nil {
		return nil, e
	}
	v = unwrap(v)
	b, e := json.Marshal(v)
	return b, e
}
func unwrap(v any) any {
	switch x := v.(type) {
	case []any:
		if len(x) == 2 {
			if m, ok := x[1].(map[string]any); ok {
				if _, ok = m["s"].(string); ok {
					return unwrap(x[0])
				}
			}
		}
		for i := range x {
			x[i] = unwrap(x[i])
		}
		return x
	case map[string]any:
		for k, a := range x {
			x[k] = unwrap(a)
		}
		return x
	}
	return v
}
func normalize(v any, source string) any {
	switch x := v.(type) {
	case []any:
		for i := range x {
			x[i] = normalize(x[i], source)
		}
	case map[string]any:
		// _debug carries ~30KB of raw upstream Pinterest payload per pin; never surface it.
		delete(x, "_debug")
		all := len(x) > 0
		arr := make([]any, 0, len(x))
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.SliceStable(keys, func(i, j int) bool {
			return strings.Index(source, `"`+keys[i]+`":`) < strings.Index(source, `"`+keys[j]+`":`)
		})
		for _, k := range keys {
			v := x[k]
			m, ok := v.(map[string]any)
			if !ok {
				all = false
			}
			if ok {
				if _, ok = m["id"]; !ok {
					all = false
				}
			}
			arr = append(arr, normalize(v, source))
		}
		if all {
			return arr
		}
		for k, v := range x {
			x[k] = normalize(v, source)
		}
	}
	return v
}
func Convert(b []byte) (json.RawMessage, error) {
	return ConvertFor(b, IsPageComponent)
}
func ConvertFor(b []byte, match func(string) bool) (json.RawMessage, error) {
	snap, e := ExtractSnapshotFor(b, match)
	if e != nil {
		return nil, e
	}
	var s struct {
		Data map[string]json.RawMessage `json:"data"`
		Memo struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"memo"`
	}
	if e = json.Unmarshal([]byte(snap), &s); e != nil {
		return nil, fmt.Errorf("livewire: decode snapshot: %w", e)
	}
	data := map[string]any{}
	for k, r := range s.Data {
		if drop[k] {
			continue
		}
		v, e := Unwrap(r)
		if e != nil {
			return nil, e
		}
		var q any
		_ = json.Unmarshal(v, &q)
		data[k] = normalize(q, snap)
	}
	rows, e := ParseTables(b)
	if e != nil {
		return nil, e
	}
	o, _ := json.Marshal(map[string]any{"component": s.Memo.Name, "path": s.Memo.Path, "data": data, "rows": rows})
	return o, nil
}
func text(n *xhtml.Node) string {
	var b strings.Builder
	var f func(*xhtml.Node)
	f = func(x *xhtml.Node) {
		if x.Type == xhtml.TextNode {
			b.WriteString(x.Data)
			b.WriteByte(' ')
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}
	f(n)
	return strings.Join(strings.Fields(b.String()), " ")
}
func key(s string) string {
	s = strings.TrimPrefix(s, "Sort by ")
	s = strings.TrimSuffix(s, " Ascending")
	s = strings.TrimSuffix(s, " Descending")
	var b strings.Builder
	under := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			under = false
		} else if !under && b.Len() > 0 {
			b.WriteByte('_')
			under = true
		}
	}
	return strings.Trim(b.String(), "_")
}
func descendants(n *xhtml.Node, tag string) []*xhtml.Node {
	var a []*xhtml.Node
	walk(n, func(x *xhtml.Node) bool {
		if x != n && x.Type == xhtml.ElementNode && x.Data == tag {
			a = append(a, x)
		}
		return false
	})
	return a
}
func ParseTables(b []byte) ([]map[string]any, error) {
	n, e := doc(b)
	if e != nil {
		return nil, e
	}
	out := []map[string]any{}
	walk(n, func(t *xhtml.Node) bool {
		if t.Type != xhtml.ElementNode || t.Data != "table" {
			return false
		}
		hs := descendants(t, "th")
		keys := []string{}
		for _, h := range hs {
			k := key(text(h))
			if strings.HasPrefix(k, "select_deselect") || k == "row_actions" {
				k = ""
			}
			keys = append(keys, k)
		}
		for _, tr := range descendants(t, "tr") {
			td := descendants(tr, "td")
			if len(td) == 0 {
				continue
			}
			// Real pages render exactly one <td> per <th> (including the
			// select column and an unlabeled toggle column), so align 1:1.
			var rowID string
			if first := text(td[0]); strings.Contains(first, "Select/deselect item ") {
				v := first[strings.Index(first, "Select/deselect item ")+len("Select/deselect item "):]
				rowID = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "for bulk actions."))
			}
			row := map[string]any{}
			non := 0
			if rowID != "" {
				row["id"] = rowID
			}
			for i, c := range td {
				if i >= len(keys) || keys[i] == "" {
					continue
				}
				v := text(c)
				if keys[i] == "pin" {
					// Pin cells render as "Open preview <title> <domain>"; keep the title text.
					v = strings.TrimSpace(strings.TrimPrefix(v, "Open preview"))
					if i := strings.Index(v, " Pin preview"); i >= 0 {
						v = strings.TrimSpace(v[:i])
					}
				}
				if keys[i] == "username" {
					v = strings.TrimPrefix(v, "@")
					v = strings.TrimSuffix(v, "Following")
					v = strings.TrimSpace(v)
				}
				if v != "" && v != "—" {
					non++
				}
				var val any
				if v == "" || v == "—" {
					val = nil
				} else if numRE.MatchString(v) {
					val, _ = strconv.ParseFloat(strings.ReplaceAll(v, ",", ""), 64)
				} else {
					val = v
				}
				row[keys[i]] = val
			}
			if non < 2 {
				continue
			}
			links := descendants(tr, "a")
			for _, a := range links {
				h := attr(a, "href")
				u, err := url.Parse(h)
				if err != nil || h == "" {
					continue
				}
				if !u.IsAbs() {
					if u, err = url.Parse("https://app.pinclicks.com" + h); err != nil {
						continue
					}
				}
				if u.IsAbs() && !strings.Contains(u.Host, "pinterest.com") && !strings.Contains(u.Host, "pinclicks.com") {
					if _, seen := row["link"]; !seen {
						row["link"] = u.String() // outbound article URL the pin points at
					}
				}
				if strings.Contains(u.String(), "pinterest.com/pin/") {
					if _, seen := row["pin_url"]; !seen {
						row["pin_url"] = u.String()
					}
					row["url"] = u.String()
				} else if _, hasPin := row["pin_url"]; !hasPin && strings.Contains(u.String(), "app.pinclicks.com/keyword/") {
					row["url"] = u.String()
				}
				if strings.Contains(u.String(), "app.pinclicks.com/keyword/") {
					row["keyword_url"] = u.String()
				}
			}
			out = append(out, row)
		}
		return false
	})
	return out, nil
}
func attrDeep(n *xhtml.Node, k string) string {
	x := walk(n, func(x *xhtml.Node) bool { return attr(x, k) != "" })
	if x == nil {
		return ""
	}
	return attr(x, k)
}
func BuildUpdateBody(csrf, raw string, updates map[string]any, calls []Call) ([]byte, error) {
	// Livewire rejects null updates/params (the server answers 404), so send empty values.
	if updates == nil {
		updates = map[string]any{}
	}
	cs := make([]map[string]any, len(calls))
	for i, c := range calls {
		params := c.Params
		if params == nil {
			params = []any{}
		}
		cs[i] = map[string]any{"path": c.Path, "method": c.Method, "params": params}
	}
	return json.Marshal(map[string]any{"_token": csrf, "components": []any{map[string]any{"snapshot": raw, "updates": updates, "calls": cs}}})
}
func ConvertUpdateResponse(b []byte) (json.RawMessage, error) {
	return ConvertUpdateResponseFor(b, IsPageComponent)
}
func ConvertUpdateResponseFor(b []byte, match func(string) bool) (json.RawMessage, error) {
	var r struct {
		Components []struct {
			Snapshot string `json:"snapshot"`
			Effects  struct {
				HTML string `json:"html"`
			} `json:"effects"`
		} `json:"components"`
	}
	if e := json.Unmarshal(b, &r); e != nil {
		return nil, e
	}
	if len(r.Components) == 0 {
		return nil, fmt.Errorf("livewire: update response has no components")
	}
	selected := 0
	for i, c := range r.Components {
		var s struct {
			Memo struct {
				Name string `json:"name"`
			} `json:"memo"`
		}
		if json.Unmarshal([]byte(c.Snapshot), &s) == nil && match != nil && match(s.Memo.Name) {
			selected = i
			break
		}
	}
	c := r.Components[selected]
	page := []byte(`<div wire:snapshot="` + stdhtml.EscapeString(c.Snapshot) + `">` + c.Effects.HTML + `</div>`)
	return ConvertFor(page, match)
}

// UpdateResponsePage rebuilds a page-shaped document (snapshot attribute plus
// rendered HTML) from an update response so callers can chain further calls.
func UpdateResponsePage(b []byte, match func(string) bool) ([]byte, error) {
	var r struct {
		Components []struct {
			Snapshot string `json:"snapshot"`
			Effects  struct {
				HTML string `json:"html"`
			} `json:"effects"`
		} `json:"components"`
	}
	if e := json.Unmarshal(b, &r); e != nil {
		return nil, e
	}
	if len(r.Components) == 0 {
		return nil, fmt.Errorf("livewire: update response has no components")
	}
	selected := 0
	for i, c := range r.Components {
		var s struct {
			Memo struct {
				Name string `json:"name"`
			} `json:"memo"`
		}
		if json.Unmarshal([]byte(c.Snapshot), &s) == nil && match != nil && match(s.Memo.Name) {
			selected = i
			break
		}
	}
	c := r.Components[selected]
	return []byte(`<div wire:snapshot="` + stdhtml.EscapeString(c.Snapshot) + `">` + c.Effects.HTML + `</div>`), nil
}

var initRE = regexp.MustCompile(`wire:init="\s*([A-Za-z_][A-Za-z0-9_]*)\s*(?:\(\s*\))?\s*"`)

// ExtractInits returns the argument-free wire:init methods a page asks the
// browser to call after load, in document order without duplicates.
func ExtractInits(b []byte) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, m := range initRE.FindAllSubmatch(b, -1) {
		name := string(m[1])
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}
