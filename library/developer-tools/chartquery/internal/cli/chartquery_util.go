// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Small helpers shared by the hand-written ChartQuery commands: output,
// worker pools, flag parsing and tabular input.

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/cliutil"
)

// invalidInputErr is exit code 6: the command ran, and the input it checked
// is invalid (label lint).
func invalidInputErr(err error) error { return &cliError{code: 6, err: err} }

// emitResult prints v as JSON for machine callers, or rows as a table.
func emitResult(cmd *cobra.Command, flags *rootFlags, v any, rows []map[string]any, cols []string, empty string) error {
	w := cmd.OutOrStdout()
	if flags.csv && rows != nil && flags.selectFields == "" {
		if len(rows) == 0 {
			writeCSVRow(w, cols)
			return nil
		}
		return writeCSVRows(w, projectRows(rows, cols))
	}
	if rows != nil && wantsHumanTable(w, flags) {
		if len(rows) == 0 {
			if empty != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), empty)
			}
			return nil
		}
		return printColumns(w, rows, cols)
	}
	return printJSONFiltered(w, v, flags)
}

func projectRows(rows []map[string]any, cols []string) []map[string]any {
	if len(cols) == 0 {
		return rows
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		m := map[string]any{}
		for _, c := range cols {
			m[c] = r[c]
		}
		out = append(out, m)
	}
	return out
}

// printColumns prints rows as an aligned table in column order.
func printColumns(w io.Writer, rows []map[string]any, cols []string) error {
	if len(cols) == 0 {
		return printAutoTable(w, rows)
	}
	widths := make([]int, len(cols))
	cells := make([][]string, len(rows))
	for i, c := range cols {
		widths[i] = len(c)
	}
	for r, row := range rows {
		cells[r] = make([]string, len(cols))
		for i, c := range cols {
			s := cellText(row[c])
			cells[r][i] = s
			if n := utf8.RuneCountInString(s); n > widths[i] {
				widths[i] = min(n, 80)
			}
		}
	}
	line := func(vals []string) {
		var b strings.Builder
		for i, v := range vals {
			if i > 0 {
				b.WriteString("  ")
			}
			v = truncate(v, 80)
			b.WriteString(v)
			if i < len(vals)-1 {
				b.WriteString(strings.Repeat(" ", max(0, widths[i]-utf8.RuneCountInString(v))))
			}
		}
		fmt.Fprintln(w, terminalText(w, b.String()))
	}
	upper := make([]string, len(cols))
	for i, c := range cols {
		upper[i] = strings.ToUpper(c)
	}
	line(upper)
	for _, r := range cells {
		line(r)
	}
	return nil
}

func cellText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// workCtx bounds hand-written work by --timeout only when the operator set
// it, so a long build or batch is not cut by the default per-call timeout.
func workCtx(cmd *cobra.Command, flags *rootFlags) (context.Context, context.CancelFunc) {
	if cmd.Flags().Changed("timeout") || (cmd.Root() != nil && cmd.Root().PersistentFlags().Changed("timeout")) {
		return boundCtx(cmd.Context(), flags)
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithCancel(ctx)
}

// runPool runs fn(i) for i in [0,n) on up to workers goroutines; stop is
// checked before each item is handed out.
func runPool(workers, n int, stop func() bool, fn func(i int)) {
	if workers < 1 {
		workers = 1
	}
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(workers, n); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				fn(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		if stop != nil && stop() {
			break
		}
		next <- i
	}
	close(next)
	wg.Wait()
}

// parseParamFlags turns ["format=svg", "size=300"] into a map.
func parseParamFlags(in []string) (map[string]string, error) {
	out := map[string]string{}
	for _, kv := range in {
		k, v, ok := strings.Cut(kv, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, usageErr(fmt.Errorf("invalid --param %q: use name=value", kv))
		}
		out[k] = v
	}
	return out, nil
}

// paramValue turns a --param value into a JSON body value: numbers, true,
// false, null, objects and arrays are decoded; anything else stays a string.
func paramValue(v string) any {
	t := strings.TrimSpace(v)
	if t == "" {
		return v
	}
	if t == "true" || t == "false" || t == "null" || t[0] == '{' || t[0] == '[' || (t[0] >= '0' && t[0] <= '9') || t[0] == '-' {
		var out any
		if json.Unmarshal([]byte(t), &out) == nil {
			return out
		}
	}
	return v
}

// readInputArg reads inline text, @file, or - (stdin).
func readInputArg(cmd *cobra.Command, name, v string) ([]byte, error) {
	switch {
	case v == "-":
		b, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), 32<<20))
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading --%s from stdin: %w", name, err))
		}
		return b, nil
	case strings.HasPrefix(v, "@"):
		b, err := os.ReadFile(filepath.Clean(strings.TrimPrefix(v, "@")))
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading --%s file: %w", name, err))
		}
		return b, nil
	}
	return []byte(v), nil
}

// splitList splits a comma-separated flag value, trimming blanks.
func splitList(v string) []string {
	out := make([]string, 0)
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseSinceFlag turns 30d, 12h, a date or an RFC 3339 time into a
// timestamp lower bound.
func parseSinceFlag(name, v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return tsOf(t), nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return tsOf(t), nil
	}
	d, err := cliutil.ParseDurationLoose(v)
	if err != nil || d < 0 {
		return "", usageErr(fmt.Errorf("invalid --%s %q: use 30d, 12h, 2w, a date (2026-12-01) or an RFC 3339 time", name, v))
	}
	return tsBefore(d), nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ---------------------------------------------------------------------------
// Tabular input (CSV, TSV, JSON array of objects)

type table struct {
	Header []string
	Rows   [][]string
}

// parseTable reads CSV, TSV or a JSON array of objects (or arrays).
func parseTable(name string, data []byte) (table, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")))
	if len(trimmed) == 0 {
		return table{}, usageErr(fmt.Errorf("%s is empty", name))
	}
	if trimmed[0] == '[' {
		return parseJSONTable(name, trimmed)
	}
	firstLine := string(trimmed)
	if i := strings.IndexByte(firstLine, '\n'); i >= 0 {
		firstLine = firstLine[:i]
	}
	r := csv.NewReader(bytes.NewReader(trimmed))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case ext == ".tsv" || ext == ".tab" || (strings.Count(firstLine, "\t") > strings.Count(firstLine, ",") && strings.Count(firstLine, "\t") > 0):
		r.Comma = '\t'
	case strings.Count(firstLine, ";") > strings.Count(firstLine, ","):
		r.Comma = ';'
	}
	recs, err := r.ReadAll()
	if err != nil {
		return table{}, usageErr(fmt.Errorf("reading %s: %w", name, err))
	}
	if len(recs) < 2 {
		return table{}, usageErr(fmt.Errorf("%s needs a header row and at least one data row", name))
	}
	t := table{Header: recs[0]}
	for i := range t.Header {
		t.Header[i] = strings.TrimSpace(t.Header[i])
	}
	for _, rec := range recs[1:] {
		if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
			continue
		}
		row := make([]string, len(t.Header))
		for i := range row {
			if i < len(rec) {
				row[i] = strings.TrimSpace(rec[i])
			}
		}
		t.Rows = append(t.Rows, row)
	}
	return t, nil
}

func parseJSONTable(name string, data []byte) (table, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil {
		return table{}, usageErr(fmt.Errorf("%s is not a JSON array: %v", name, err))
	}
	if len(items) == 0 {
		return table{}, usageErr(fmt.Errorf("%s has no rows", name))
	}
	t := table{}
	first := bytes.TrimSpace(items[0])
	if len(first) > 0 && first[0] == '[' {
		// Array of arrays: first row is the header.
		var rows [][]any
		if err := json.Unmarshal(data, &rows); err != nil {
			return table{}, usageErr(fmt.Errorf("%s: %v", name, err))
		}
		for _, h := range rows[0] {
			t.Header = append(t.Header, cellText(h))
		}
		for _, r := range rows[1:] {
			row := make([]string, len(t.Header))
			for i := range row {
				if i < len(r) {
					row[i] = cellText(r[i])
				}
			}
			t.Rows = append(t.Rows, row)
		}
		return t, nil
	}
	keys, err := orderedKeys(first)
	if err != nil {
		return table{}, usageErr(fmt.Errorf("%s: rows must be JSON objects: %v", name, err))
	}
	t.Header = keys
	for _, raw := range items {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			return table{}, usageErr(fmt.Errorf("%s: rows must be JSON objects: %v", name, err))
		}
		row := make([]string, len(keys))
		for i, k := range keys {
			row[i] = cellText(m[k])
		}
		t.Rows = append(t.Rows, row)
	}
	return t, nil
}

// orderedKeys returns the keys of a JSON object in document order.
func orderedKeys(obj []byte) ([]string, error) {
	dec := json.NewDecoder(bytes.NewReader(obj))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("not an object")
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k, _ := tok.(string)
		keys = append(keys, k)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// columnIndex finds a column by name (case-insensitive) or 1-based number.
func columnIndex(t table, want string) (int, error) {
	want = strings.TrimSpace(want)
	for i, h := range t.Header {
		if strings.EqualFold(h, want) {
			return i, nil
		}
	}
	if n, err := strconv.Atoi(want); err == nil && n >= 1 && n <= len(t.Header) {
		return n - 1, nil
	}
	return -1, usageErr(fmt.Errorf("column %q not found; columns are: %s", want, strings.Join(t.Header, ", ")))
}

// parseNumber reads a number cell, tolerating spaces, thousands separators
// written as "_" or " ", a trailing % and a leading currency sign.
func parseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "$€£¥")
	s = strings.TrimSuffix(s, "%")
	s = strings.NewReplacer("_", "", " ", "", " ", "").Replace(s)
	if strings.Count(s, ",") > 0 && !strings.Contains(s, ".") && strings.Count(s, ",") == 1 && len(s)-strings.IndexByte(s, ',') != 4 {
		s = strings.Replace(s, ",", ".", 1) // decimal comma (12,5)
	} else {
		s = strings.ReplaceAll(s, ",", "")
	}
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// parseFinite parses an inline number and rejects NaN and Inf, which JSON
// cannot carry.
func parseFinite(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// numericColumn reports whether every non-empty cell of column i is a number
// (and at least one is).
func numericColumn(t table, i int) bool {
	seen := false
	for _, r := range t.Rows {
		if strings.TrimSpace(r[i]) == "" {
			continue
		}
		if _, ok := parseNumber(r[i]); !ok {
			return false
		}
		seen = true
	}
	return seen
}
