// Package ops computes read-only operational views from scoped observations.
package ops

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
)

type Result struct {
	Meta    map[string]any   `json:"meta"`
	Results []map[string]any `json:"results"`
}

type WindowOptions struct {
	ProfileIDs []string
	From, To   string
	Timezone   string
	Limit      int
}

func Empty(reason string) Result {
	return Result{Meta: map[string]any{"source": "local", "complete": false, "reason": reason, "freshness": "unavailable"}, Results: make([]map[string]any, 0)}
}

func begin(reason string, inputs ...*snapshots.Snapshot) Result {
	r := Empty(reason)
	observations := make([]map[string]any, 0, len(inputs))
	complete := true
	for _, s := range inputs {
		if s == nil {
			complete = false
			continue
		}
		scope := s.Scope
		if scope == nil {
			scope = map[string]any{}
		}
		observations = append(observations, map[string]any{"id": s.ID, "operation": s.Operation, "scope": scope, "projection": append([]string{}, s.Projection...), "fetched_at": s.FetchedAt, "complete": s.Complete})
		complete = complete && s.Complete
	}
	r.Meta["observations"] = observations
	if len(observations) > 0 {
		r.Meta["freshness"] = "observed"
	}
	r.Meta["complete"] = complete && len(observations) > 0
	return r
}

func finish(r Result, limit int) Result {
	r.Meta["matched_observed"] = len(r.Results)
	if limit > 0 && len(r.Results) > limit {
		r.Results = r.Results[:limit]
		r.Meta["output_truncated"] = true
	}
	if len(r.Results) > 0 && r.Meta["reason"] == "no_matching_observed_records" {
		r.Meta["reason"] = "observed_matches"
	}
	return r
}

func Text(v any) string {
	if v == nil {
		return ""
	}
	switch n := v.(type) {
	case json.Number:
		return n.String()
	case float64:
		return fmt.Sprintf("%v", n)
	default:
		return fmt.Sprint(v)
	}
}

func Strings(v any) []string {
	out := make([]string, 0)
	switch a := v.(type) {
	case []any:
		for _, v := range a {
			out = append(out, Text(v))
		}
	case []string:
		out = append(out, a...)
	case string:
		if a != "" {
			out = append(out, a)
		}
	}
	return out
}

func member(values []string, x string) bool {
	for _, v := range values {
		if v == x {
			return true
		}
	}
	return false
}
func selected(ids []string, row map[string]any) bool {
	return len(ids) == 0 || member(ids, Text(row["profile_id"]))
}

func at(v any) (time.Time, bool) {
	s := Text(v)
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, e := time.Parse(layout, s); e == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func location(name string) (*time.Location, error) {
	if name == "" {
		name = "America/Monterrey"
	}
	return time.LoadLocation(name)
}

func dateWindow(w WindowOptions) (*time.Location, time.Time, time.Time, error) {
	loc, e := location(w.Timezone)
	if e != nil {
		return nil, time.Time{}, time.Time{}, fmt.Errorf("--timezone must name an IANA timezone: %w", e)
	}
	var a, b time.Time
	if w.From != "" {
		a, e = time.ParseInLocation("2006-01-02", w.From, loc)
		if e != nil {
			return nil, a, b, fmt.Errorf("--from must use YYYY-MM-DD")
		}
	}
	if w.To != "" {
		b, e = time.ParseInLocation("2006-01-02", w.To, loc)
		if e != nil {
			return nil, a, b, fmt.Errorf("--to must use YYYY-MM-DD")
		}
		b = b.AddDate(0, 0, 1)
	}
	if !a.IsZero() && !b.IsZero() && !a.Before(b) {
		return nil, a, b, fmt.Errorf("--to must be on or after --from")
	}
	return loc, a, b, nil
}

func inside(t, a, b time.Time) bool {
	return (a.IsZero() || !t.Before(a)) && (b.IsZero() || t.Before(b))
}

func profileRows(s *snapshots.Snapshot) map[string]map[string]any {
	out := map[string]map[string]any{}
	if s != nil {
		for _, r := range s.Rows {
			if id := Text(r["id"]); id != "" {
				out[id] = r
			}
		}
	}
	return out
}

func scopesMatch(a, b *snapshots.Snapshot) bool {
	if a == nil || b == nil {
		return true
	}
	return Text(a.Meta["auth_scope"]) == Text(b.Meta["auth_scope"])
}

func uniqueRows(s *snapshots.Snapshot) []map[string]any {
	out := make([]map[string]any, 0)
	seen := map[string]bool{}
	if s != nil {
		for _, r := range s.Rows {
			id := snapshots.StableID(r)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, r)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sourceProfiles(posts, profiles *snapshots.Snapshot, explicit []string) []string {
	if len(explicit) > 0 {
		return dedup(explicit)
	}
	if posts != nil {
		if ids := Strings(posts.Scope["profile_ids"]); len(ids) > 0 {
			return dedup(ids)
		}
	}
	return sortedKeys(profileRows(profiles))
}

func dedup(in []string) []string {
	m := map[string]bool{}
	for _, v := range in {
		if v != "" {
			m[v] = true
		}
	}
	return sortedKeys(m)
}

func unexpectedScope(s map[string]any, allowed ...string) bool {
	for k := range s {
		if !member(allowed, k) {
			return true
		}
	}
	return false
}

func hasStatuses(s *snapshots.Snapshot, statuses []string) bool {
	if s == nil {
		return false
	}
	stored := Strings(s.Scope["status"])
	for _, v := range statuses {
		if !member(stored, v) {
			return false
		}
	}
	return true
}

func health(v string) string {
	switch v {
	case "ok", "access_blocked", "error", "warning", "suspended", "initializing":
		return v
	default:
		return "unknown"
	}
}

func copyFields(row map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, k := range keys {
		if v, ok := row[k]; ok {
			out[k] = v
		}
	}
	return out
}

func stringEqual(a, b any) bool {
	aa, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(aa) == string(bb)
}
func nonempty(v any) bool { return strings.TrimSpace(Text(v)) != "" }
