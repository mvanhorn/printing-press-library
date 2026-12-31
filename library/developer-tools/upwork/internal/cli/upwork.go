// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"fmt"
	"sort"
	"strings"
)

func analyze(report string, p snapshot) (card, error) {
	if report != "connects" && p.Jobs == nil {
		return nil, fmt.Errorf("missing jobs")
	}
	switch report {
	case "verification":
		return partition(p.Jobs, func(j card) string {
			buyer := strings.ToLower(fieldText(j, "buyer"))
			if strings.Contains(buyer, "payment unverified") {
				return "unverified"
			}
			if strings.Contains(buyer, "payment verified") {
				return "verified"
			}
			return "unknown"
		}), nil
	case "contracts":
		return partition(p.Jobs, func(j card) string {
			terms := strings.ToLower(fieldText(j, "terms"))
			if strings.HasPrefix(terms, "hourly") {
				return "hourly"
			}
			if strings.HasPrefix(terms, "fixed") {
				return "fixed"
			}
			return "unknown"
		}), nil
	case "competition":
		ceilings := []int{}
		bands := map[string]int{}
		for _, j := range p.Jobs {
			label := fieldText(j, "proposals")
			if label == "" {
				label = "unknown"
			}
			bands[label]++
			if n, ok := upperBound(label); ok {
				ceilings = append(ceilings, n)
			}
		}
		sort.Ints(ceilings)
		n := len(ceilings)
		var median *float64
		if n > 0 {
			v := (float64(ceilings[(n-1)/2]) + float64(ceilings[n/2])) / 2
			median = &v
		}
		return card{"bands": bands, "bounded": n, "unknownOrOpenEnded": len(p.Jobs) - n, "medianBoundedCeiling": median}, nil
	case "repairs":
		return signals(p.Jobs, "(?i)\\b(fix(?:ing|es)?|repair|broken|migrat(?:e|ion)|debug|maintenance|troubleshoot|errors?|bugs?|restore|crash(?:es)?)\\b"), nil
	case "connects":
		result := card{"url": p.URL, "required": p.RequiredConnects, "available": p.AvailableConnects, "shortfall": nil, "sufficient": nil}
		if p.RequiredConnects != nil && p.AvailableConnects != nil {
			gap := *p.RequiredConnects - *p.AvailableConnects
			result["shortfall"] = max(0, gap)
			result["sufficient"] = gap <= 0
		}
		return result, nil
	}
	return nil, fmt.Errorf("unknown job report %s", report)
}
