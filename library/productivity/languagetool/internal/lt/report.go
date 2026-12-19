// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lt

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"sort"
	"strings"
)

// ReportFormats lists the formats Render accepts.
var ReportFormats = []string{"github", "sarif", "junit", "checkstyle", "lint"}

func escapeGitHubData(s string) string {
	s = strings.ReplaceAll(s, "%", "%25")
	s = strings.ReplaceAll(s, "\r", "%0D")
	return strings.ReplaceAll(s, "\n", "%0A")
}

func escapeGitHubProp(s string) string {
	s = escapeGitHubData(s)
	s = strings.ReplaceAll(s, ":", "%3A")
	return strings.ReplaceAll(s, ",", "%2C")
}

// joinReplacements renders suggestions for display; an empty replacement
// means "delete the matched text" and is shown as (remove).
func joinReplacements(reps []string) string {
	out := make([]string, len(reps))
	for i, r := range reps {
		if r == "" {
			r = "(remove)"
		}
		out[i] = r
	}
	return strings.Join(out, ", ")
}

// LintLine formats a diagnostic in compiler style: file:line:col: [RULE] msg.
func LintLine(d Diag) string {
	file := d.File
	if file == "" {
		file = "<text>"
	}
	s := fmt.Sprintf("%s:%d:%d: [%s] %s", file, d.Line, d.Column, d.Rule.ID, d.Message)
	if len(d.Replacements) > 0 {
		s += fmt.Sprintf(" (suggest: %s)", joinReplacements(d.Replacements))
	}
	return s
}

func severity(d Diag) string {
	switch strings.ToLower(d.Rule.IssueType) {
	case "misspelling", "grammar":
		return "error"
	default:
		return "warning"
	}
}

// Render renders diagnostics in the requested CI format.
func Render(format string, diags []Diag) (string, error) {
	sorted := append([]Diag(nil), diags...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].File != sorted[j].File {
			return sorted[i].File < sorted[j].File
		}
		if sorted[i].Line != sorted[j].Line {
			return sorted[i].Line < sorted[j].Line
		}
		return sorted[i].Column < sorted[j].Column
	})
	switch strings.ToLower(format) {
	case "lint":
		var b strings.Builder
		for _, d := range sorted {
			b.WriteString(LintLine(d) + "\n")
		}
		return b.String(), nil
	case "github":
		var b strings.Builder
		if len(sorted) == 0 {
			// Keep CI logs explicit when a run is clean.
			return "::notice title=LanguageTool::No LanguageTool matches in this run\n", nil
		}
		for _, d := range sorted {
			lvl := "warning"
			if severity(d) == "error" {
				lvl = "error"
			}
			msg := d.Message
			if len(d.Replacements) > 0 {
				msg += " Suggestion: " + joinReplacements(d.Replacements)
			}
			if IsPseudoFile(d.File) {
				fmt.Fprintf(&b, "::%s title=%s::%s\n", lvl, escapeGitHubProp("LanguageTool "+d.Rule.ID), escapeGitHubData(msg))
				continue
			}
			fmt.Fprintf(&b, "::%s file=%s,line=%d,col=%d,title=%s::%s\n", lvl,
				escapeGitHubProp(d.File), d.Line, d.Column, escapeGitHubProp("LanguageTool "+d.Rule.ID), escapeGitHubData(msg))
		}
		return b.String(), nil
	case "sarif":
		return renderSARIF(sorted)
	case "junit":
		return renderJUnit(sorted)
	case "checkstyle":
		return renderCheckstyle(sorted)
	}
	return "", fmt.Errorf("unknown report format %q (want one of %s)", format, strings.Join(ReportFormats, ", "))
}

func renderSARIF(diags []Diag) (string, error) {
	type rule struct {
		ID               string            `json:"id"`
		ShortDescription map[string]string `json:"shortDescription"`
		Properties       map[string]string `json:"properties,omitempty"`
	}
	rules := []rule{}
	seen := map[string]bool{}
	results := []map[string]any{}
	for _, d := range diags {
		if !seen[d.Rule.ID] {
			seen[d.Rule.ID] = true
			rules = append(rules, rule{ID: d.Rule.ID, ShortDescription: map[string]string{"text": d.Rule.Description},
				Properties: map[string]string{"category": d.Rule.Category.ID, "issueType": d.Rule.IssueType}})
		}
		lvl := "warning"
		if severity(d) == "error" {
			lvl = "error"
		}
		res := map[string]any{
			"ruleId":              d.Rule.ID,
			"level":               lvl,
			"message":             map[string]string{"text": d.Message},
			"partialFingerprints": map[string]string{"languagetool/v1": d.Fingerprint},
		}
		if !IsPseudoFile(d.File) {
			res["locations"] = []any{map[string]any{"physicalLocation": map[string]any{
				"artifactLocation": map[string]string{"uri": d.File},
				"region":           map[string]int{"startLine": d.Line, "startColumn": d.Column},
			}}}
		}
		results = append(results, res)
	}
	doc := map[string]any{
		"version": "2.1.0",
		"runs": []any{map[string]any{
			"tool":       map[string]any{"driver": map[string]any{"name": "LanguageTool", "informationUri": "https://languagetool.org", "rules": rules}},
			"columnKind": "unicodeCodePoints",
			"results":    results,
		}},
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	return string(b) + "\n", err
}

func renderJUnit(diags []Diag) (string, error) {
	type failure struct {
		Message string `xml:"message,attr"`
		Type    string `xml:"type,attr"`
		Body    string `xml:",chardata"`
	}
	type testcase struct {
		Name      string   `xml:"name,attr"`
		Classname string   `xml:"classname,attr"`
		Failure   *failure `xml:"failure,omitempty"`
	}
	type suite struct {
		XMLName  xml.Name   `xml:"testsuite"`
		Name     string     `xml:"name,attr"`
		Tests    int        `xml:"tests,attr"`
		Failures int        `xml:"failures,attr"`
		Cases    []testcase `xml:"testcase"`
	}
	s := suite{Name: "languagetool", Tests: len(diags), Failures: len(diags), Cases: []testcase{}}
	for _, d := range diags {
		s.Cases = append(s.Cases, testcase{
			Name:      fmt.Sprintf("%s:%d:%d %s", d.File, d.Line, d.Column, d.Rule.ID),
			Classname: d.File,
			Failure:   &failure{Message: d.Message, Type: d.Rule.ID, Body: LintLine(d)},
		})
	}
	b, err := xml.MarshalIndent(s, "", "  ")
	return xml.Header + string(b) + "\n", err
}

func renderCheckstyle(diags []Diag) (string, error) {
	type errEl struct {
		Line     int    `xml:"line,attr"`
		Column   int    `xml:"column,attr"`
		Severity string `xml:"severity,attr"`
		Message  string `xml:"message,attr"`
		Source   string `xml:"source,attr"`
	}
	type fileEl struct {
		Name   string  `xml:"name,attr"`
		Errors []errEl `xml:"error"`
	}
	type root struct {
		XMLName xml.Name `xml:"checkstyle"`
		Version string   `xml:"version,attr"`
		Files   []fileEl `xml:"file"`
	}
	r := root{Version: "8.0"}
	idx := map[string]int{}
	for _, d := range diags {
		i, ok := idx[d.File]
		if !ok {
			i = len(r.Files)
			idx[d.File] = i
			r.Files = append(r.Files, fileEl{Name: d.File})
		}
		r.Files[i].Errors = append(r.Files[i].Errors, errEl{Line: d.Line, Column: d.Column, Severity: severity(d), Message: d.Message, Source: "languagetool." + d.Rule.ID})
	}
	b, err := xml.MarshalIndent(r, "", "  ")
	return xml.Header + string(b) + "\n", err
}

// IsPseudoFile reports whether name is a placeholder such as "<text>" or
// "<stdin>" rather than a real path, so CI formats can omit file locations.
func IsPseudoFile(name string) bool {
	return strings.HasPrefix(name, "<")
}
