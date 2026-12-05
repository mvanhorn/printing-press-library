// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Shared helpers for the hand-written ChEMBL composite commands.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/mvanhorn/printing-press-library/library/health/chembl/internal/client"
)

var (
	chemblIDPattern = regexp.MustCompile(`(?i)^CHEMBL[0-9]+$`)
	inchiKeyPattern = regexp.MustCompile(`^[A-Z]{14}-[A-Z]{10}-[A-Z]$`)
	uniprotPattern  = regexp.MustCompile(`^([OPQ][0-9][A-Z0-9]{3}[0-9]|[A-NR-Z][0-9]([A-Z][A-Z0-9]{2}[0-9]){1,2})$`)
)

// chemblPage fetches one page of a ChEMBL collection and returns the rows
// under collKey plus the server-reported total_count. A comma-separated
// order_by is sent as repeated order_by parameters, which is how ChEMBL
// accepts multi-key ordering (needed for a stable tiebreak across pages).
func chemblPage(ctx context.Context, c *client.Client, path, collKey string, params map[string]string) ([]map[string]any, int, error) {
	vals := url.Values{}
	for k, v := range params {
		if k == "order_by" {
			for _, o := range splitCSV(v) {
				vals.Add(k, o)
			}
			continue
		}
		vals.Set(k, v)
	}
	data, err := c.GetWithHeadersValues(ctx, path, vals, nil)
	if err != nil {
		return nil, 0, err
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, 0, fmt.Errorf("parsing %s response: %w", path, err)
	}
	rows := make([]map[string]any, 0)
	if raw, ok := env[collKey]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, 0, fmt.Errorf("parsing %s.%s: %w", path, collKey, err)
		}
	}
	total := len(rows)
	if raw, ok := env["page_meta"]; ok {
		var meta struct {
			TotalCount int `json:"total_count"`
		}
		if json.Unmarshal(raw, &meta) == nil {
			total = meta.TotalCount
		}
	}
	return rows, total, nil
}

// chemblScan pages a collection with limit/offset until maxPages pages were
// read or the collection is exhausted. It returns rows, rows scanned and the
// total server-side count.
func chemblScan(ctx context.Context, c *client.Client, path, collKey string, params map[string]string, pageSize, maxPages int) ([]map[string]any, int, int, error) {
	all := make([]map[string]any, 0)
	total := 0
	for page := 0; page < maxPages; page++ {
		p := make(map[string]string, len(params)+2)
		for k, v := range params {
			p[k] = v
		}
		p["limit"] = strconv.Itoa(pageSize)
		p["offset"] = strconv.Itoa(page * pageSize)
		rows, t, err := chemblPage(ctx, c, path, collKey, p)
		if err != nil {
			return all, len(all), total, err
		}
		total = t
		all = append(all, rows...)
		if len(rows) < pageSize || len(all) >= total {
			break
		}
	}
	return all, len(all), total, nil
}

// runParallel runs fns concurrently and waits for all of them.
func runParallel(fns ...func()) {
	var wg sync.WaitGroup
	for _, fn := range fns {
		wg.Add(1)
		go func(f func()) {
			defer wg.Done()
			f()
		}(fn)
	}
	wg.Wait()
}

// chemblScanUntil pages like chemblScan but stops early once done(rows)
// reports true, so potency-ordered scans can end after enough distinct hits.
func chemblScanUntil(ctx context.Context, c *client.Client, path, collKey string, params map[string]string, pageSize, maxPages int, done func([]map[string]any) bool) ([]map[string]any, int, int, error) {
	all := make([]map[string]any, 0)
	total := 0
	for page := 0; page < maxPages; page++ {
		p := make(map[string]string, len(params)+2)
		for k, v := range params {
			p[k] = v
		}
		p["limit"] = strconv.Itoa(pageSize)
		p["offset"] = strconv.Itoa(page * pageSize)
		rows, t, err := chemblPage(ctx, c, path, collKey, p)
		if err != nil {
			return all, len(all), total, err
		}
		total = t
		all = append(all, rows...)
		if len(rows) < pageSize || len(all) >= total || (done != nil && done(all)) {
			break
		}
	}
	return all, len(all), total, nil
}

// chemblGetObject fetches a single record.
func chemblGetObject(ctx context.Context, c *client.Client, path string, params map[string]string) (map[string]any, error) {
	data, err := c.Get(ctx, path, params)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parsing %s response: %w", path, err)
	}
	return out, nil
}

// chemblSetFetch fetches records by ID in batches through /<resource>/set/<a;b;c>
// and returns them keyed by idField.
func chemblSetFetch(ctx context.Context, c *client.Client, resource, collKey, idField string, ids []string, only string) (map[string]map[string]any, error) {
	out, _, err := chemblSetFetchTracked(ctx, c, resource, collKey, idField, ids, only)
	return out, err
}

// chemblSetFetchTracked behaves like chemblSetFetch and also returns the set of
// IDs whose batch succeeded, so callers can distinguish a genuinely missing or
// null field from an ID in a failed or unattempted batch.
func chemblSetFetchTracked(ctx context.Context, c *client.Client, resource, collKey, idField string, ids []string, only string) (map[string]map[string]any, map[string]bool, error) {
	out := map[string]map[string]any{}
	attemptedOK := map[string]bool{}
	const batch = 50
	for i := 0; i < len(ids); i += batch {
		end := i + batch
		if end > len(ids) {
			end = len(ids)
		}
		params := map[string]string{}
		if only != "" {
			params["only"] = only
		}
		rows, _, err := chemblPage(ctx, c, "/"+resource+"/set/"+strings.Join(ids[i:end], ";"), collKey, params)
		if err != nil {
			return out, attemptedOK, err
		}
		for _, id := range ids[i:end] {
			attemptedOK[id] = true
		}
		for _, r := range rows {
			if id := str(r[idField]); id != "" {
				out[id] = r
			}
		}
	}
	return out, attemptedOK, nil
}

// str renders a JSON scalar as a string ("" for nil).
func str(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

// num parses ChEMBL numeric fields, which arrive as strings or numbers.
func num(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case string:
		if t == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

// optNum converts a ChEMBL decimal field ("4.0", 4, "") to a number, or nil
// when the value is missing, so JSON output carries real numbers and nulls
// instead of decimal strings and empty strings.
func optNum(v any) *float64 {
	f, ok := num(v)
	if !ok {
		return nil
	}
	return &f
}

// fmtOptNum renders an optional number for human tables; missing is "".
func fmtOptNum(p *float64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', -1, 64)
}

func nested(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	return nil
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

func median(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	s := append([]float64(nil), vals...)
	sort.Float64s(s)
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid]) / 2
}

func splitCSV(s string) []string {
	out := []string{}
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func uniqueSorted(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// resolveMoleculeID turns a ChEMBL ID, InChIKey or name into a parent
// molecule ChEMBL ID. The second return value says how it matched.
func resolveMoleculeID(ctx context.Context, c *client.Client, term string) (string, string, error) {
	term = strings.TrimSpace(term)
	if chemblIDPattern.MatchString(term) {
		// Salt forms (imatinib mesylate CHEMBL1642) resolve to their parent so
		// parent-level activity, mechanism and indication filters see them.
		row, err := chemblGetObject(ctx, c, "/molecule/"+strings.ToUpper(term), map[string]string{"only": "molecule_chembl_id,molecule_hierarchy"})
		if err != nil {
			return "", "", err
		}
		return parentOf(row), "chembl_id", nil
	}
	only := map[string]string{"only": "molecule_chembl_id,pref_name,molecule_hierarchy", "limit": "5"}
	try := func(filter map[string]string, how string) (string, string, error) {
		p := map[string]string{}
		for k, v := range only {
			p[k] = v
		}
		for k, v := range filter {
			p[k] = v
		}
		rows, _, err := chemblPage(ctx, c, "/molecule", "molecules", p)
		if err != nil {
			return "", "", err
		}
		if len(rows) == 0 {
			return "", "", nil
		}
		return parentOf(rows[0]), how, nil
	}
	if inchiKeyPattern.MatchString(term) {
		return try(map[string]string{"molecule_structures__standard_inchi_key": term}, "inchi_key")
	}
	if id, how, err := try(map[string]string{"pref_name__iexact": term}, "pref_name"); err != nil || id != "" {
		return id, how, err
	}
	if id, how, err := try(map[string]string{"molecule_synonyms__molecule_synonym__iexact": term}, "synonym"); err != nil || id != "" {
		return id, how, err
	}
	rows, _, err := chemblPage(ctx, c, "/molecule/search", "molecules", map[string]string{"q": term, "limit": "5"})
	if err != nil {
		return "", "", err
	}
	if len(rows) > 0 {
		return parentOf(rows[0]), "search", nil
	}
	return "", "", nil
}

func parentOf(row map[string]any) string {
	if h := nested(row, "molecule_hierarchy"); h != nil {
		if p := str(h["parent_chembl_id"]); p != "" {
			return p
		}
	}
	return str(row["molecule_chembl_id"])
}

// resolveTargetID turns a target ChEMBL ID, UniProt accession or gene
// symbol/name into a target ChEMBL ID, preferring single-protein targets in
// the requested organism.
func resolveTargetID(ctx context.Context, c *client.Client, term, organism string) (string, string, error) {
	term = strings.TrimSpace(term)
	if chemblIDPattern.MatchString(term) {
		return strings.ToUpper(term), "chembl_id", nil
	}
	base := map[string]string{"only": "target_chembl_id,pref_name,organism,target_type", "limit": "5", "target_type": "SINGLE PROTEIN"}
	if organism != "" {
		base["organism"] = organism
	}
	try := func(key, how string) (string, string, error) {
		p := map[string]string{key: term}
		for k, v := range base {
			p[k] = v
		}
		if how == "uniprot_accession" {
			// An accession already names one organism's protein; filtering on
			// --organism would turn a mouse accession into a human ortholog.
			delete(p, "organism")
		}
		rows, _, err := chemblPage(ctx, c, "/target", "targets", p)
		if err != nil || len(rows) == 0 {
			return "", "", err
		}
		return str(rows[0]["target_chembl_id"]), how, nil
	}
	if uniprotPattern.MatchString(term) {
		if id, how, err := try("target_components__accession", "uniprot_accession"); err != nil || id != "" {
			return id, how, err
		}
	}
	if id, how, err := try("target_components__target_component_synonyms__component_synonym__iexact", "gene_symbol"); err != nil || id != "" {
		return id, how, err
	}
	if id, how, err := try("pref_name__iexact", "pref_name"); err != nil || id != "" {
		return id, how, err
	}
	rows, _, err := chemblPage(ctx, c, "/target/search", "targets", map[string]string{"q": term, "limit": "10"})
	if err != nil {
		return "", "", err
	}
	for _, r := range rows {
		if str(r["target_type"]) == "SINGLE PROTEIN" && (organism == "" || strings.EqualFold(str(r["organism"]), organism)) {
			return str(r["target_chembl_id"]), "search", nil
		}
	}
	if len(rows) > 0 {
		return str(rows[0]["target_chembl_id"]), "search", nil
	}
	return "", "", nil
}
