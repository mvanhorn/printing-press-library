package cli

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
)

func analysisNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case *int64:
		if n != nil {
			return float64(*n), true
		}
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(n, 64)
		return f, err == nil
	}
	return 0, false
}

func median(values []float64) any {
	if len(values) == 0 {
		return nil
	}
	sort.Float64s(values)
	m := len(values) / 2
	if len(values)%2 == 1 {
		return values[m]
	}
	return (values[m-1] + values[m]) / 2
}
func annotationKey(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}
func annotationStrings(v any) []string {
	out := make([]string, 0)
	switch a := v.(type) {
	case []string:
		return append(out, a...)
	case []any:
		for _, x := range a {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
	}
	return out
}
func aggregateAnnotations(keywords []string, datasets [][]map[string]any, weight string, limit int) []map[string]any {
	type agg struct {
		display  string
		pins     int
		kws      map[string]bool
		cases    map[string]int
		examples []string
		score    float64
	}
	all := map[string]*agg{}
	for i, pins := range datasets {
		kw := ""
		if i < len(keywords) {
			kw = keywords[i]
		}
		for _, p := range pins {
			seen := map[string]bool{}
			for _, label := range annotationStrings(p["visual_annotation"]) {
				k := annotationKey(label)
				if k == "" || seen[k] {
					continue
				}
				seen[k] = true
				a := all[k]
				if a == nil {
					a = &agg{kws: map[string]bool{}, cases: map[string]int{}}
					all[k] = a
				}
				a.pins++
				a.kws[kw] = true
				a.cases[strings.TrimSpace(label)]++
				score := 1.0
				switch weight {
				case "position":
					if n, ok := analysisNumber(p["position"]); ok {
						score = math.Max(.04, math.Min(1, (26-n)/25))
					} else {
						score = 0
					}
				case "saves":
					if n, ok := analysisNumber(p["total_saves"]); ok {
						score = n
					} else {
						score = 0
					}
				}
				a.score += score
			}
		}
	}
	rows := make([]map[string]any, 0, len(all))
	totalPins := 0
	for _, pins := range datasets {
		totalPins += len(pins)
	}
	for k, a := range all {
		for label, n := range a.cases {
			if n > a.cases[a.display] || a.display == "" {
				a.display = label
			}
		}
		// Deterministic tie break for casing variants.
		for label, n := range a.cases {
			if n == a.cases[a.display] && label < a.display {
				a.display = label
			}
		}
		for kw := range a.kws {
			a.examples = append(a.examples, kw)
		}
		sort.Strings(a.examples)
		if len(a.examples) > 3 {
			a.examples = a.examples[:3]
		}
		rows = append(rows, map[string]any{"annotation": a.display, "pins": a.pins, "keywords": len(a.kws), "share": float64(a.pins) / float64(max(1, totalPins)), "score": a.score, "example_keywords": a.examples, "_key": k})
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a["score"].(float64) != b["score"].(float64) {
			return a["score"].(float64) > b["score"].(float64)
		}
		if a["pins"].(int) != b["pins"].(int) {
			return a["pins"].(int) > b["pins"].(int)
		}
		return a["_key"].(string) < b["_key"].(string)
	})
	if limit >= 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	for _, r := range rows {
		delete(r, "_key")
	}
	return rows
}
func domainMatches(pinDomain, filter string) bool {
	p := strings.ToLower(strings.TrimSpace(pinDomain))
	p = strings.TrimPrefix(p, "www.")
	f := strings.ToLower(strings.TrimSpace(filter))
	if i := strings.Index(f, "://"); i >= 0 {
		f = f[i+3:]
	}
	f = strings.SplitN(f, "/", 2)[0]
	f = strings.TrimPrefix(f, "www.")
	if p == "uploaded by user" || f == "" {
		return false
	}
	return p == f || strings.HasSuffix(p, "."+f) || (!strings.Contains(f, ".") && strings.Contains(p, f))
}
func rankingsHistory(rows []map[string]any, keyword string) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		kw, _ := r["keyword"].(string)
		if keyword != "" && !strings.EqualFold(kw, keyword) {
			continue
		}
		out = append(out, r)
	}
	return out
}
func positionChange(before, now any) any {
	b, bok := rankPosition(before)
	n, nok := rankPosition(now)
	if bok && nok {
		return b - n
	}
	if !bok && nok {
		return "entered"
	}
	if bok && !nok {
		return "dropped"
	}
	return nil
}
func rankPosition(v any) (float64, bool) {
	if s, ok := v.(string); ok && strings.EqualFold(s, "Not Ranking") {
		return 0, false
	}
	return analysisNumber(v)
}
func opportunityMetrics(pins []map[string]any, volume any) map[string]any {
	saves, scores, grades := make([]float64, 0), make([]float64, 0), make([]float64, 0)
	for _, p := range pins {
		if n, ok := analysisNumber(p["total_saves"]); ok {
			saves = append(saves, n)
		}
		if n, ok := analysisNumber(p["pin_score"]); ok {
			scores = append(scores, n)
		}
		if n, ok := analysisNumber(p["pin_grade"]); ok {
			grades = append(grades, n)
		}
	}
	ms, mp := median(saves), median(scores)
	strong := any(nil)
	if len(grades) > 0 {
		n := 0
		for _, g := range grades {
			if g >= 80 {
				n++
			}
		}
		strong = float64(n) / float64(len(grades))
	}
	var score any
	if v, ok := analysisNumber(volume); ok && ms != nil {
		score = math.Round((v/(1+ms.(float64)))*100) / 100
	}
	return map[string]any{"median_saves": ms, "median_pin_score": mp, "strong_pin_share": strong, "pins_considered": len(pins), "opportunity_score": score}
}
func pinAnnotationsGap(pinLabels []string, shares []map[string]any, minShare float64) (shared, missing []map[string]any) {
	present := map[string]bool{}
	for _, s := range pinLabels {
		present[annotationKey(s)] = true
	}
	shared = make([]map[string]any, 0)
	missing = make([]map[string]any, 0)
	for _, r := range shares {
		k := annotationKey(asString(r["annotation"]))
		share, _ := analysisNumber(r["share"])
		if present[k] {
			shared = append(shared, map[string]any{"annotation": r["annotation"], "share": share})
		} else if share >= minShare {
			missing = append(missing, map[string]any{"annotation": r["annotation"], "share": share, "pins": r["pins"]})
		}
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i]["share"].(float64) > missing[j]["share"].(float64) })
	return
}
func asString(v any) string { s, _ := v.(string); return s }

func accountPerformanceDelta(before, current map[string]any) map[string]any {
	out := make(map[string]any)
	for _, k := range []string{"keywords", "first", "top", "ranking", "newTop25", "lostTop25", "improved", "declined"} {
		b, bok := analysisNumber(before[k])
		c, cok := analysisNumber(current[k])
		if bok && cok {
			out[k] = c - b
		} else {
			out[k] = nil
		}
	}
	return out
}

func sortOpportunityRows(rows []map[string]any) {
	sort.Slice(rows, func(i, j int) bool {
		a, aok := analysisNumber(rows[i]["opportunity_score"])
		b, bok := analysisNumber(rows[j]["opportunity_score"])
		if aok != bok {
			return aok
		}
		if aok && a != b {
			return a > b
		}
		return asString(rows[i]["keyword"]) < asString(rows[j]["keyword"])
	})
}

func briefMetrics(pins []map[string]any) map[string]any {
	saves, scores, lengths := make([]float64, 0), make([]float64, 0), make([]float64, 0)
	grades := map[string]int{"90-100": 0, "80-89": 0, "60-79": 0, "<60": 0, "unknown": 0}
	promoted, uploaded, empty := 0, 0, 0
	domains, colors, pinners := map[string]int{}, map[string]int{}, map[string]int{}
	for _, p := range pins {
		if n, ok := analysisNumber(p["total_saves"]); ok {
			saves = append(saves, n)
		}
		if n, ok := analysisNumber(p["pin_score"]); ok {
			scores = append(scores, n)
		}
		title := asString(p["title"])
		if title == "" {
			empty++
		} else {
			lengths = append(lengths, float64(len([]rune(title))))
		}
		g, ok := analysisNumber(p["pin_grade"])
		if !ok {
			grades["unknown"]++
		} else if g >= 90 {
			grades["90-100"]++
		} else if g >= 80 {
			grades["80-89"]++
		} else if g >= 60 {
			grades["60-79"]++
		} else {
			grades["<60"]++
		}
		if p["is_promoted"] == true {
			promoted++
		}
		d := asString(p["domain"])
		if strings.EqualFold(d, "Uploaded by user") {
			uploaded++
		} else if d != "" {
			domains[d]++
		}
		if v := asString(p["dominant_color"]); v != "" {
			colors[v]++
		}
		if v := asString(p["pinner_username"]); v != "" {
			pinners[v]++
		}
	}
	total := len(pins)
	ratio := func(n int) float64 {
		if total == 0 {
			return 0
		}
		return float64(n) / float64(total)
	}
	return map[string]any{"median_saves": median(saves), "median_pin_score": median(scores), "grade_distribution": grades, "promoted_share": ratio(promoted), "uploaded_share": ratio(uploaded), "title_length": map[string]any{"min": minValue(lengths), "median": median(lengths), "max": maxValue(lengths), "empty_titles": empty}, "top_domains": countRows(domains, "domain", 5), "dominant_colors": countRows(colors, "color", 5), "top_pinners": countRows(pinners, "username", 5)}
}

func minValue(a []float64) any {
	if len(a) == 0 {
		return nil
	}
	sort.Float64s(a)
	return a[0]
}
func maxValue(a []float64) any {
	if len(a) == 0 {
		return nil
	}
	sort.Float64s(a)
	return a[len(a)-1]
}
func countRows(m map[string]int, key string, limit int) []map[string]any {
	out := make([]map[string]any, 0, len(m))
	for k, n := range m {
		out = append(out, map[string]any{key: k, "pins": n})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i]["pins"].(int), out[j]["pins"].(int)
		if a != b {
			return a > b
		}
		return asString(out[i][key]) < asString(out[j][key])
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func buildRankMovers(before, current []map[string]any, singleSnapshot bool) []map[string]any {
	previous := make(map[string]map[string]any, len(before))
	for _, row := range before {
		previous[strings.ToLower(asString(row["keyword"]))] = row
	}
	out := make([]map[string]any, 0, len(current)+len(before))
	currentKeys := make(map[string]bool, len(current))
	for _, row := range current {
		kw := asString(row["keyword"])
		currentKeys[strings.ToLower(kw)] = true
		var prior any
		if old := previous[strings.ToLower(kw)]; old != nil {
			prior = old["position"]
		}
		var change any
		if !singleSnapshot {
			change = positionChange(prior, row["position"])
		} else {
			prior = nil
		}
		out = append(out, map[string]any{"keyword": kw, "position_now": row["position"], "position_before": prior, "change": change, "volume": row["volume"]})
	}
	if !singleSnapshot {
		for key, row := range previous {
			if !currentKeys[key] {
				out = append(out, map[string]any{"keyword": row["keyword"], "position_now": nil, "position_before": row["position"], "change": "missing", "volume": row["volume"]})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, aok := analysisNumber(out[i]["change"])
		b, bok := analysisNumber(out[j]["change"])
		if aok != bok {
			return aok
		}
		if aok && math.Abs(a) != math.Abs(b) {
			return math.Abs(a) > math.Abs(b)
		}
		return asString(out[i]["keyword"]) < asString(out[j]["keyword"])
	})
	return out
}
func accountHistoryValues(before, current map[string]any, hasBaseline bool) (any, any) {
	if !hasBaseline {
		return nil, nil
	}
	return before, accountPerformanceDelta(before, current)
}

func rankingsHistoryNote(snapshotCount int) any {
	if snapshotCount == 1 {
		return "only one rankings snapshot in the window; run this again later to see movement"
	}
	return nil
}
