// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lt

import (
	"bufio"
	"regexp"
	"strconv"
	"strings"
)

// LineRange is an inclusive range of new-file line numbers.
type LineRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

var reHunk = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// ParseDiffHunks parses `git diff --unified=0` output into added/modified
// line ranges per new-file path. Deleted files and pure deletions are skipped.
func ParseDiffHunks(diff string) map[string][]LineRange {
	out := map[string][]LineRange{}
	file := ""
	sc := bufio.NewScanner(strings.NewReader(diff))
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "+++ "):
			file = diffPath(strings.TrimPrefix(line, "+++ "))
		case strings.HasPrefix(line, "@@"):
			if file == "" {
				continue
			}
			m := reHunk.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			start, _ := strconv.Atoi(m[1])
			count := 1
			if m[2] != "" {
				count, _ = strconv.Atoi(m[2])
			}
			if count == 0 {
				continue
			}
			out[file] = append(out[file], LineRange{Start: start, End: start + count - 1})
		}
	}
	return out
}

// diffPath normalizes a "+++ " header path: git appends a tab when the name
// contains spaces and C-quotes names with unusual characters. Callers run git
// with --dst-prefix=b/ so the prefix is predictable.
func diffPath(p string) string {
	p = strings.TrimSuffix(p, "\t")
	if strings.HasPrefix(p, "\"") {
		if u, err := strconv.Unquote(p); err == nil {
			p = u
		}
	}
	if p == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(p, "b/")
}

// InRanges reports whether line falls inside any range.
func InRanges(line int, rs []LineRange) bool {
	for _, r := range rs {
		if line >= r.Start && line <= r.End {
			return true
		}
	}
	return false
}

// IsProseFile reports whether a path is a prose file worth checking.
func IsProseFile(path string) bool {
	l := strings.ToLower(path)
	for _, ext := range []string{".md", ".markdown", ".mdx", ".txt", ".rst", ".adoc"} {
		if strings.HasSuffix(l, ext) {
			return true
		}
	}
	return false
}

// IsMarkdownFile reports whether a path should use Markdown annotation.
func IsMarkdownFile(path string) bool {
	l := strings.ToLower(path)
	return strings.HasSuffix(l, ".md") || strings.HasSuffix(l, ".markdown") || strings.HasSuffix(l, ".mdx")
}
