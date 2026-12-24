// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the QuickGO novel commands (gene *, term *).

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/quickgo/internal/client"
	"github.com/mvanhorn/printing-press-library/library/health/quickgo/internal/cliutil"
)

// qgAnnotation is the subset of an annotation search row the novel commands use.
type qgAnnotation struct {
	GeneProductID string   `json:"geneProductId"`
	Symbol        string   `json:"symbol"`
	Qualifier     string   `json:"qualifier"`
	GoID          string   `json:"goId"`
	GoAspect      string   `json:"goAspect"`
	GoEvidence    string   `json:"goEvidence"`
	EvidenceCode  string   `json:"evidenceCode"`
	Reference     string   `json:"reference"`
	AssignedBy    string   `json:"assignedBy"`
	TaxonID       int      `json:"taxonId"`
	SlimmedIDs    []string `json:"slimmedIds"`
}

type qgAnnotationPage struct {
	NumberOfHits int            `json:"numberOfHits"`
	Results      []qgAnnotation `json:"results"`
	PageInfo     *struct {
		Current int `json:"current"`
		Total   int `json:"total"`
	} `json:"pageInfo"`
}

type qgTerm struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Aspect       string `json:"aspect"`
	IsObsolete   bool   `json:"isObsolete"`
	Replacements []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"replacements"`
	Ancestors []string `json:"ancestors"`
}

type qgTermPage struct {
	Results []qgTerm `json:"results"`
}

// qgPageSize is the largest page QuickGO annotation search accepts.
const qgPageSize = 200

// qgSplitIDs flattens positional args, comma lists and an optional --file
// (one ID per line, '#' comments allowed) into a de-duplicated, ordered list.
func qgSplitIDs(args []string, file string) ([]string, error) {
	var raw []string
	raw = append(raw, args...)
	if file != "" {
		// #nosec G304 -- --file is an ID list the user names on their own command line; reading it is the flag's purpose.
		b, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			return nil, fmt.Errorf("reading --file: %w", err)
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			raw = append(raw, strings.Fields(line)...)
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, r := range raw {
		for _, id := range strings.Split(r, ",") {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

// qgGeneKey strips the database prefix so UniProtKB:P04637 and P04637 match.
func qgGeneKey(id string) string {
	if i := strings.LastIndex(id, ":"); i >= 0 {
		return id[i+1:]
	}
	return id
}

// qgDedupeGenes drops gene IDs that name the same gene product once the
// database prefix and case are normalized, so P04637 and UniProtKB:P04637
// count as one gene. The first spelling wins and input order is kept.
func qgDedupeGenes(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		k := strings.ToUpper(qgGeneKey(id))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, id)
	}
	return out
}

// qgAnnotations pages /annotation/search until maxRows rows are collected or
// the result set is exhausted. It returns the rows and the server's total hit count.
func qgAnnotations(ctx context.Context, c *client.Client, params map[string]string, maxRows int) ([]qgAnnotation, int, error) {
	var rows []qgAnnotation
	total := 0
	// Live dogfood runs every command under a 30s budget; scan one page there.
	if cliutil.IsDogfoodEnv() && (maxRows == 0 || maxRows > qgPageSize) {
		maxRows = qgPageSize
	}
	for page := 1; ; page++ {
		p := map[string]string{}
		for k, v := range params {
			p[k] = v
		}
		// QuickGO offsets pages by (page-1)*limit, so keep limit constant
		// across pages and trim to maxRows afterwards.
		p["limit"] = strconv.Itoa(qgPageSize)
		p["page"] = strconv.Itoa(page)
		data, err := c.Get(ctx, "/annotation/search", p)
		if err != nil {
			return nil, 0, err
		}
		var pg qgAnnotationPage
		if err := json.Unmarshal(data, &pg); err != nil {
			return nil, 0, fmt.Errorf("parsing annotation search: %w", err)
		}
		total = pg.NumberOfHits
		rows = append(rows, pg.Results...)
		if maxRows > 0 && len(rows) > maxRows {
			rows = rows[:maxRows]
		}
		if len(pg.Results) == 0 || len(rows) >= total || (maxRows > 0 && len(rows) >= maxRows) || (pg.PageInfo != nil && pg.PageInfo.Total > 0 && pg.PageInfo.Current >= pg.PageInfo.Total) {
			break
		}
	}
	return rows, total, nil
}

// qgAnnotationCount returns numberOfHits for a filter without paging.
func qgAnnotationCount(ctx context.Context, c *client.Client, params map[string]string) (int, error) {
	p := map[string]string{"limit": "1"}
	for k, v := range params {
		p[k] = v
	}
	data, err := c.Get(ctx, "/annotation/search", p)
	if err != nil {
		return 0, err
	}
	var pg qgAnnotationPage
	if err := json.Unmarshal(data, &pg); err != nil {
		return 0, fmt.Errorf("parsing annotation search: %w", err)
	}
	return pg.NumberOfHits, nil
}

// qgTerms batch-fetches GO terms (50 ids per request) and returns them keyed by
// the ID the server reports. Unknown IDs are simply absent from the map.
func qgTerms(ctx context.Context, c *client.Client, ids []string, suffix string) ([]qgTerm, error) {
	var out []qgTerm
	for start := 0; start < len(ids); start += 50 {
		end := start + 50
		if end > len(ids) {
			end = len(ids)
		}
		path := "/ontology/go/terms/" + strings.Join(ids[start:end], ",") + suffix
		data, err := c.Get(ctx, path, nil)
		if err != nil {
			return nil, err
		}
		var pg qgTermPage
		if err := json.Unmarshal(data, &pg); err != nil {
			return nil, fmt.Errorf("parsing GO terms: %w", err)
		}
		out = append(out, pg.Results...)
	}
	return out, nil
}

// qgTermNames resolves GO IDs to names, used to fill the goName QuickGO leaves null.
func qgTermNames(ctx context.Context, c *client.Client, ids []string) (map[string]qgTerm, error) {
	uniq := qgUnique(ids)
	terms, err := qgTerms(ctx, c, uniq, "")
	if err != nil {
		return nil, err
	}
	m := make(map[string]qgTerm, len(terms))
	for _, t := range terms {
		m[t.ID] = t
	}
	return m, nil
}

func qgUnique(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// qgEmit prints rows as JSON (honouring --select/--compact/--agent) or as a
// human table when stdout is a terminal.
func qgEmit(cmd *cobra.Command, flags *rootFlags, rows any) error {
	if wantsHumanTable(cmd.OutOrStdout(), flags) {
		b, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		var items []map[string]any
		if json.Unmarshal(b, &items) == nil {
			if len(items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No results.")
				return nil
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		}
	}
	return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
}

// qgNoteTruncated tells the user on stderr when --max cut a scan short.
func qgNoteTruncated(cmd *cobra.Command, label string, scanned, total int) {
	if scanned < total {
		fmt.Fprintf(cmd.ErrOrStderr(), "note: %sscanned %d of %d annotations (raise --max or use --max 0 for all)\n", label, scanned, total)
	}
}

// qgCheckMax rejects a negative --max.
func qgCheckMax(max int) error {
	if max < 0 {
		return usageErr(fmt.Errorf("--max must be 0 (all) or a positive number"))
	}
	return nil
}

// qgIsNotQualifier reports NOT-qualified annotations (e.g. "not|enables").
func qgIsNotQualifier(q string) bool {
	return strings.HasPrefix(strings.ToLower(q), "not")
}

// qgRequireArgs returns a usage error when no IDs were supplied.
func qgRequireArgs(cmd *cobra.Command, ids []string, what string) error {
	if len(ids) == 0 {
		return usageErr(fmt.Errorf("at least one %s is required\nUsage: %s", what, cmd.UseLine()))
	}
	return nil
}
