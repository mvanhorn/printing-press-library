// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lt

import (
	"sort"
	"strings"
)

// Filter keeps or drops diagnostics client-side. Empty lists keep all.
type Filter struct {
	Rules      []string
	Categories []string
	IssueTypes []string
	// Words are accepted spellings; misspelling matches on them are dropped.
	Words map[string]bool
}

// SplitCSV splits a comma-separated flag into trimmed, non-empty values.
func SplitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

// IsSpelling reports whether a diagnostic is a spelling match.
func IsSpelling(d Diag) bool {
	return strings.EqualFold(d.Rule.IssueType, "misspelling") || strings.EqualFold(d.Rule.Category.ID, "TYPOS")
}

// Apply returns the diagnostics that pass the filter and how many the word
// list suppressed.
func (f Filter) Apply(in []Diag) ([]Diag, int) {
	out := make([]Diag, 0, len(in))
	suppressed := 0
	for _, d := range in {
		if len(f.Rules) > 0 && !contains(f.Rules, d.Rule.ID) {
			continue
		}
		if len(f.Categories) > 0 && !contains(f.Categories, d.Rule.Category.ID) {
			continue
		}
		if len(f.IssueTypes) > 0 && !contains(f.IssueTypes, d.Rule.IssueType) {
			continue
		}
		if len(f.Words) > 0 && IsSpelling(d) && f.Words[strings.ToLower(strings.TrimSpace(d.MatchedText))] {
			suppressed++
			continue
		}
		out = append(out, d)
	}
	return out, suppressed
}

// Edit is one applied replacement.
type Edit struct {
	Line       int    `json:"line"`
	Column     int    `json:"column"`
	RuleID     string `json:"rule_id"`
	From       string `json:"from"`
	To         string `json:"to"`
	ByteOffset int    `json:"byte_offset"`
}

// ApplyFixes applies the first replacement of each diagnostic to doc,
// skipping overlapping matches and matches without suggestions.
func ApplyFixes(doc string, diags []Diag) (string, []Edit) {
	cands := make([]Diag, 0, len(diags))
	for _, d := range diags {
		if len(d.Replacements) == 0 || d.ByteOffset < 0 || d.ByteOffset+d.ByteLength > len(doc) {
			continue
		}
		cands = append(cands, d)
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].ByteOffset < cands[j].ByteOffset })
	var keep []Diag
	end := -1
	for _, d := range cands {
		if d.ByteOffset < end {
			continue
		}
		keep = append(keep, d)
		end = d.ByteOffset + d.ByteLength
	}
	edits := make([]Edit, 0, len(keep))
	var b strings.Builder
	pos := 0
	for _, d := range keep {
		b.WriteString(doc[pos:d.ByteOffset])
		b.WriteString(d.Replacements[0])
		edits = append(edits, Edit{Line: d.Line, Column: d.Column, RuleID: d.Rule.ID, From: doc[d.ByteOffset : d.ByteOffset+d.ByteLength], To: d.Replacements[0], ByteOffset: d.ByteOffset})
		pos = d.ByteOffset + d.ByteLength
	}
	b.WriteString(doc[pos:])
	return b.String(), edits
}
