// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"fmt"
	"regexp"
	"strings"
)

func analyze(report string, p snapshot) (card, error) {
	switch report {
	case "questions":
		if p.Comments == nil {
			return nil, fmt.Errorf("missing visible comments")
		}
		result := partition(p.Comments, func(c card) string {
			if strings.Contains(fieldText(c, "text"), "?") {
				return "questionMark"
			}
			return "other"
		})
		result["coverage"] = p.Coverage
		return result, nil
	case "restrictions":
		re := regexp.MustCompile("(?i)\\b(promot\\w*|ads?|advertis\\w*|spam|solicit\\w*|links?|dm[s]?|inbox|messag\\w*|contact|selling|sales)\\b")
		hits := []string{}
		for _, line := range strings.Split(p.Rules, "\n") {
			if re.MatchString(line) {
				hits = append(hits, line)
			}
		}
		return card{"rules": p.Rules, "reference": p.RulesReference, "highlighted": hits, "rulesVisible": p.Rules != "", "caution": "Missing keywords do not imply permission."}, nil
	case "audience":
		if p.Groups == nil {
			return nil, fmt.Errorf("missing groups")
		}
		return partition(p.Groups, func(g card) string {
			s := strings.ToLower(fieldText(g, "summary"))
			for _, label := range []string{"public", "private"} {
				if strings.HasPrefix(s, label) {
					return label
				}
			}
			return "unknown"
		}), nil
	case "requests", "recurring":
		if p.Posts == nil {
			return nil, fmt.Errorf("missing posts")
		}
		if report == "requests" {
			return signals(p.Posts, "(?i)\\b(help|need|looking for|how (?:can|do|to)|anyone|recommend\\w*|stuck|issue|problem)\\b|\\?"), nil
		}
		d := digest(p.Posts)
		linked := d["linked"].([]map[string]any)
		topics := map[string][]string{}
		re := regexp.MustCompile("(?i)\\b(elementor|woocommerce|hosting|plugins?|themes?|security|backups?|migration|performance|errors?)\\b")
		for _, post := range linked {
			seen := map[string]bool{}
			for _, match := range re.FindAllString(fieldText(post, "text"), -1) {
				key := strings.TrimSuffix(strings.ToLower(match), "s")
				if !seen[key] {
					topics[key] = append(topics[key], fieldText(post, "url"))
					seen[key] = true
				}
			}
		}
		repeated := map[string]int{}
		for k, links := range topics {
			if len(links) > 1 {
				repeated[k] = len(links)
			}
		}
		return card{"linked": len(linked), "excluded": len(p.Posts) - len(linked), "topics": topics, "recurring": repeated}, nil
	}
	return nil, fmt.Errorf("unknown group report %s", report)
}
