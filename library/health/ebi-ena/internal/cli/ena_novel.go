// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Shared helpers for the hand-written ENA novel commands (runs-for, tally,
// fields check, resolve, audit). Every helper calls the live ENA Portal API
// through the generated client; nothing here reads or writes the local store.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/ebi-ena/internal/client"
)

// enaRows decodes a JSON array response into rows of string-ish values.
func enaRows(data json.RawMessage) ([]map[string]any, error) {
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("decoding ENA response: %w", err)
	}
	return rows, nil
}

func enaGetRows(ctx context.Context, c *client.Client, path string, params map[string]string) ([]map[string]any, error) {
	data, err := c.Get(ctx, path, params)
	if err != nil {
		return nil, err
	}
	rows, err := enaRows(data)
	if err != nil || len(rows) > 0 || c.NoCache {
		return rows, err
	}
	// An empty body can be a cached transient ENA failure. Empty answers are
	// cheap, so confirm against the wire before reporting "no records".
	return enaGetRowsFresh(ctx, c, path, params)
}

// enaGetRowsFresh skips the response-cache read for this call.
func enaGetRowsFresh(ctx context.Context, c *client.Client, path string, params map[string]string) ([]map[string]any, error) {
	data, err := c.GetNoCache(ctx, path, params)
	if err != nil {
		return nil, err
	}
	return enaRows(data)
}

// enaCount calls /count and parses the string count ENA returns.
func enaCount(ctx context.Context, c *client.Client, result, query string) (int64, error) {
	params := map[string]string{"result": result}
	if query != "" {
		params["query"] = query
	}
	data, err := c.Get(ctx, "/count", params)
	if err != nil {
		return 0, err
	}
	var out struct {
		Count json.RawMessage `json:"count"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return 0, fmt.Errorf("decoding count: %w", err)
	}
	s := strings.Trim(string(out.Count), `"`)
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("unexpected count value %q", s)
	}
	return n, nil
}

func rowString(row map[string]any, key string) string {
	v, ok := row[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

// splitCSVArg splits a comma-separated flag value, dropping blanks.
func splitCSVArg(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// accessionKind maps an INSDC accession to the ENA result type that holds
// it and the field that names it. Prefixes follow the INSDC conventions
// shared by ENA (E), NCBI (S/N) and DDBJ (D).
type accessionKind struct {
	Kind   string `json:"kind"`
	Result string `json:"result"`
	Field  string `json:"field"`
}

var accessionRules = []struct {
	re   *regexp.Regexp
	kind accessionKind
}{
	{regexp.MustCompile(`^PRJ[EDN][A-Z][0-9]+$`), accessionKind{"study (project)", "study", "study_accession"}},
	{regexp.MustCompile(`^[EDS]RP[0-9]{6,}$`), accessionKind{"study (secondary)", "study", "secondary_study_accession"}},
	{regexp.MustCompile(`^SAM[EDN][A-Z]?[0-9]+$`), accessionKind{"sample (biosample)", "sample", "sample_accession"}},
	{regexp.MustCompile(`^[EDS]RS[0-9]{6,}$`), accessionKind{"sample (secondary)", "sample", "secondary_sample_accession"}},
	{regexp.MustCompile(`^[EDS]RX[0-9]{6,}$`), accessionKind{"experiment", "read_experiment", "experiment_accession"}},
	{regexp.MustCompile(`^[EDS]RR[0-9]{6,}$`), accessionKind{"run", "read_run", "run_accession"}},
	{regexp.MustCompile(`^ERZ[0-9]{6,}$`), accessionKind{"analysis", "analysis", "analysis_accession"}},
	{regexp.MustCompile(`^GC[AF]_[0-9]{9}(\.[0-9]+)?$`), accessionKind{"assembly", "assembly", "accession"}},
	{regexp.MustCompile(`^[0-9]+$`), accessionKind{"taxon", "taxon", "tax_id"}},
}

func classifyAccession(acc string) (accessionKind, bool) {
	up := strings.ToUpper(strings.TrimSpace(acc))
	for _, r := range accessionRules {
		if r.re.MatchString(up) {
			return r.kind, true
		}
	}
	return accessionKind{}, false
}

// queryFieldRe finds `field <op>` terms in ENA query language. Function
// calls such as tax_tree(9606) are not followed by an operator, so they do
// not match.
var queryFieldRe = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*(!=|>=|<=|=|>|<)\s*("([^"]*)"|[^\s()]+)?`)

type queryTerm struct {
	Field string
	Value string
	Quote bool
}

func parseQueryTerms(q string) []queryTerm {
	var out []queryTerm
	for _, m := range queryFieldRe.FindAllStringSubmatch(q, -1) {
		t := queryTerm{Field: m[1]}
		if strings.HasPrefix(m[3], `"`) {
			t.Value, t.Quote = m[4], true
		} else {
			t.Value = m[3]
		}
		out = append(out, t)
	}
	return out
}

// nearestNames returns up to three catalog names closest to name.
func nearestNames(name string, catalog []string) []string {
	type cand struct {
		n string
		d int
	}
	var cs []cand
	for _, c := range catalog {
		d := levenshteinDistance(strings.ToLower(name), strings.ToLower(c))
		if strings.Contains(c, name) || strings.Contains(name, c) {
			d = d / 2
		}
		if d <= len(name)/2+2 {
			cs = append(cs, cand{c, d})
		}
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].d != cs[j].d {
			return cs[i].d < cs[j].d
		}
		return cs[i].n < cs[j].n
	})
	var out []string
	for i := 0; i < len(cs) && i < 3; i++ {
		out = append(out, cs[i].n)
	}
	return out
}

// enaFTPURL adds a scheme to the bare host/path links ENA returns.
func enaFTPURL(link, protocol string) string {
	link = strings.TrimSpace(link)
	if link == "" || strings.Contains(link, "://") {
		return link
	}
	return protocol + "://" + link
}

// splitSemi splits a semicolon-joined ENA cell. Blank parts are kept so the
// parallel fastq_ftp/fastq_md5/fastq_bytes cells stay index-aligned.
func splitSemi(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ";")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// enaFieldNameRe guards field names spliced into ENA query terms.
var enaFieldNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// isHTTPStatus reports whether err is an API error with the given status.
func isHTTPStatus(err error, status int) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == status
}
