// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/other/socrata-discovery/internal/cliutil"
)

// catalogMaxWindow is the Discovery API hard limit: offset+limit may not
// exceed 10000 for a single query.
const catalogMaxWindow = 10000

// catalogPageSize is the per-request page size used by the novel commands.
const catalogPageSize = 100

type catalogPageViews struct {
	LastWeek  float64 `json:"page_views_last_week"`
	LastMonth float64 `json:"page_views_last_month"`
	Total     float64 `json:"page_views_total"`
}

type catalogResource struct {
	Name              string           `json:"name"`
	ID                string           `json:"id"`
	Type              string           `json:"type"`
	Attribution       string           `json:"attribution"`
	ParentFxf         []string         `json:"parent_fxf"`
	UpdatedAt         string           `json:"updatedAt"`
	CreatedAt         string           `json:"createdAt"`
	DataUpdatedAt     string           `json:"data_updated_at"`
	MetadataUpdatedAt string           `json:"metadata_updated_at"`
	PageViews         catalogPageViews `json:"page_views"`
	ColumnsName       []string         `json:"columns_name"`
	ColumnsFieldName  []string         `json:"columns_field_name"`
	ColumnsDatatype   []string         `json:"columns_datatype"`
	DownloadCount     float64          `json:"download_count"`
	Provenance        string           `json:"provenance"`
}

type catalogResult struct {
	Resource       catalogResource `json:"resource"`
	Classification struct {
		DomainCategory string   `json:"domain_category"`
		DomainTags     []string `json:"domain_tags"`
	} `json:"classification"`
	Metadata struct {
		Domain  string `json:"domain"`
		License string `json:"license"`
	} `json:"metadata"`
	Permalink string `json:"permalink"`
	Link      string `json:"link"`
	Owner     struct {
		DisplayName string `json:"display_name"`
	} `json:"owner"`
}

type catalogPage struct {
	Results       []catalogResult `json:"results"`
	ResultSetSize int             `json:"resultSetSize"`
	Error         string          `json:"error"`
}

// catalogGetter is the slice of the generated client the novel commands use.
type catalogGetter interface {
	Get(ctx context.Context, path string, params map[string]string) (json.RawMessage, error)
}

// fetchCatalogPage runs one catalog search request.
func fetchCatalogPage(ctx context.Context, c catalogGetter, params map[string]string) (catalogPage, error) {
	var page catalogPage
	raw, err := c.Get(ctx, "/v1", params)
	if err != nil {
		return page, err
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		return page, fmt.Errorf("decoding catalog response: %w", err)
	}
	if page.Error != "" {
		return page, fmt.Errorf("catalog API error: %s", cliutil.EscapeTerminalControls(page.Error))
	}
	return page, nil
}

// fetchCatalog pages a catalog search until max results, the last page, or
// the API's 10000-result window. It returns the results, the reported
// resultSetSize of the first page, and whether more matches were left unread.
func fetchCatalog(ctx context.Context, c catalogGetter, base map[string]string, max int) ([]catalogResult, int, bool, error) {
	return fetchCatalogSized(ctx, c, base, max, catalogPageSize)
}

// fetchCatalogSized is fetchCatalog with an explicit page size.
func fetchCatalogSized(ctx context.Context, c catalogGetter, base map[string]string, max, pageSize int) ([]catalogResult, int, bool, error) {
	if pageSize <= 0 {
		pageSize = catalogPageSize
	}
	if max <= 0 {
		max = pageSize
	}
	if max > catalogMaxWindow {
		max = catalogMaxWindow
	}
	var out []catalogResult
	total := 0
	for offset := 0; offset < max; {
		limit := pageSize
		if remaining := max - offset; remaining < limit {
			limit = remaining
		}
		params := make(map[string]string, len(base)+2)
		for k, v := range base {
			params[k] = v
		}
		params["offset"] = strconv.Itoa(offset)
		params["limit"] = strconv.Itoa(limit)
		page, err := fetchCatalogPage(ctx, c, params)
		if err != nil {
			return out, total, false, err
		}
		if offset == 0 {
			total = page.ResultSetSize
		}
		out = append(out, page.Results...)
		if len(page.Results) < limit {
			return out, total, false, nil
		}
		offset += len(page.Results)
	}
	// resultSetSize is capped at catalogMaxWindow, so a full read of 10000
	// rows can still leave matches unread.
	return out, total, total > len(out) || totalIsLowerBound(total), nil
}

// totalIsLowerBound reports whether a resultSetSize hit the API's cap, which
// means the real match count may be higher.
func totalIsLowerBound(total int) bool {
	return total >= catalogMaxWindow
}

// totalLabel renders a match count, marking capped counts with "+".
func totalLabel(total int) string {
	if totalIsLowerBound(total) {
		return strconv.Itoa(total) + "+"
	}
	return strconv.Itoa(total)
}

// emitRows handles the shared non-JSON format flags for the novel commands:
// --quiet prints nothing, --csv and --plain print rows. It returns false when
// the caller should render JSON or the human view itself.
func emitRows(cmd *cobra.Command, flags *rootFlags, rows any) (bool, error) {
	if flags.asJSON {
		return false, nil
	}
	if flags.quiet {
		return true, nil
	}
	if !flags.csv && !flags.plain {
		return false, nil
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return true, err
	}
	return true, printOutputWithFlags(cmd.OutOrStdout(), raw, flags)
}

// fetchCatalogByIDs looks up assets by 4x4 id, preserving request order.
func fetchCatalogByIDs(ctx context.Context, c catalogGetter, ids []string) ([]catalogResult, []string, error) {
	page, err := fetchCatalogPage(ctx, c, map[string]string{"ids": strings.Join(ids, ","), "limit": strconv.Itoa(len(ids) + 10)})
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[string]catalogResult, len(page.Results))
	for _, r := range page.Results {
		if _, ok := byID[r.Resource.ID]; !ok {
			byID[r.Resource.ID] = r
		}
	}
	var found []catalogResult
	var missing []string
	for _, id := range ids {
		if r, ok := byID[id]; ok {
			found = append(found, r)
		} else {
			missing = append(missing, id)
		}
	}
	return found, missing, nil
}

var fourByFourRe = func(s string) bool {
	if len(s) != 9 || s[4] != '-' {
		return false
	}
	for i, ch := range s {
		if i == 4 {
			continue
		}
		if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9') {
			return false
		}
	}
	return true
}

// maxIDsPerLookup bounds one ids= lookup so the URL and window stay small.
const maxIDsPerLookup = 100

// validateMax rejects scan sizes the API window cannot serve.
func validateMax(name string, v int) error {
	if v < 1 || v > catalogMaxWindow {
		return usageErr(fmt.Errorf("%s must be between 1 and %d (the Discovery API window)", name, catalogMaxWindow))
	}
	return nil
}

// moreHint explains how to see more results after a truncated scan. Past the
// API's 10000-result window, raising --max cannot help.
func moreHint(total int) string {
	if totalIsLowerBound(total) {
		return "the Discovery API serves at most 10000 results per query; narrow with --domains or --only"
	}
	return "raise --max to scan more"
}

// normalizeAssetIDs lowercases, trims and validates 4x4 ids, dropping duplicates.
func normalizeAssetIDs(args []string) ([]string, error) {
	seen := map[string]bool{}
	var ids []string
	for _, a := range args {
		for _, part := range strings.Split(a, ",") {
			id := strings.ToLower(strings.TrimSpace(part))
			if id == "" {
				continue
			}
			if !fourByFourRe(id) {
				return nil, fmt.Errorf("%q is not a Socrata 4x4 id (expected form abcd-1234)", part)
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

// normalizeDomain strips scheme, path and case from a portal domain argument.
func normalizeDomain(s string) (string, error) {
	d := strings.TrimSpace(strings.ToLower(s))
	if strings.Contains(d, "://") {
		u, err := url.Parse(d)
		if err != nil || u.Host == "" {
			return "", fmt.Errorf("%q is not a portal domain", s)
		}
		d = u.Host
	}
	d = strings.TrimSuffix(strings.SplitN(d, "/", 2)[0], ".")
	if d == "" || !strings.Contains(d, ".") || strings.ContainsAny(d, " ?#&=") {
		return "", fmt.Errorf("%q is not a portal domain (expected e.g. data.cityofchicago.org)", s)
	}
	return d, nil
}

// parseAge parses durations such as 365d, 2w, 36h or 90m.
func parseAge(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, fmt.Errorf("empty duration")
	}
	unit := s[len(s)-1]
	if unit == 'd' || unit == 'w' || unit == 'y' {
		n, err := strconv.ParseFloat(s[:len(s)-1], 64)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("invalid duration %q (use e.g. 365d, 8w, 1y, 36h)", s)
		}
		day := 24 * time.Hour
		switch unit {
		case 'w':
			return time.Duration(n * float64(7*day)), nil
		case 'y':
			return time.Duration(n * float64(365*day)), nil
		}
		return time.Duration(n * float64(day)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid duration %q (use e.g. 365d, 8w, 1y, 36h)", s)
	}
	return d, nil
}

// dataUpdated returns the best timestamp for when an asset's data last changed.
func dataUpdated(r catalogResult) (time.Time, bool) {
	for _, s := range []string{r.Resource.DataUpdatedAt, r.Resource.UpdatedAt} {
		if s == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func assetLink(r catalogResult) string {
	if r.Permalink != "" {
		return r.Permalink
	}
	return r.Link
}

// assetSummary is the compact asset shape the novel commands emit.
type assetSummary struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	Domain        string `json:"domain"`
	DataUpdatedAt string `json:"data_updated_at,omitempty"`
	ViewsTotal    int64  `json:"views_total"`
	Link          string `json:"link,omitempty"`
}

func summarize(r catalogResult) assetSummary {
	s := assetSummary{
		ID:         r.Resource.ID,
		Name:       r.Resource.Name,
		Type:       r.Resource.Type,
		Domain:     r.Metadata.Domain,
		ViewsTotal: int64(r.Resource.PageViews.Total),
		Link:       assetLink(r),
	}
	if t, ok := dataUpdated(r); ok {
		s.DataUpdatedAt = t.UTC().Format(time.RFC3339)
	}
	return s
}

// wantsJSONOutput mirrors the generated commands: JSON for --json/--agent or
// when stdout is not a terminal, unless another explicit format was asked for.
func wantsJSONOutput(cmd *cobra.Command, flags *rootFlags) bool {
	return flags.asJSON || (!isTerminal(cmd.OutOrStdout()) && !flags.csv && !flags.quiet && !flags.plain)
}

// requireArgsOrHelp prints help for a bare interactive call and returns a
// usage error for machine callers.
func requireArgsOrHelp(cmd *cobra.Command, flags *rootFlags, args []string, min int, what string) (bool, error) {
	if len(args) >= min {
		return false, nil
	}
	if len(args) == 0 && !flags.asJSON {
		return true, cmd.Help()
	}
	return true, usageErr(fmt.Errorf("%s requires %s; run %q for usage", cmd.CommandPath(), what, cmd.CommandPath()+" --help"))
}

// sortedCounts turns a count map into a descending, name-tiebroken slice.
type nameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func sortedCounts(m map[string]int, limit int) []nameCount {
	out := make([]nameCount, 0, len(m))
	for k, v := range m {
		out = append(out, nameCount{Name: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func catalogFilterParams(only, domains string) (map[string]string, error) {
	params := map[string]string{}
	if strings.TrimSpace(only) != "" {
		params["only"] = strings.TrimSpace(only)
	}
	if strings.TrimSpace(domains) != "" {
		var ds []string
		for _, d := range strings.Split(domains, ",") {
			if strings.TrimSpace(d) == "" {
				continue
			}
			nd, err := normalizeDomain(d)
			if err != nil {
				return nil, usageErr(err)
			}
			ds = append(ds, nd)
		}
		if len(ds) > 0 {
			params["domains"] = strings.Join(ds, ",")
		}
	}
	return params, nil
}
