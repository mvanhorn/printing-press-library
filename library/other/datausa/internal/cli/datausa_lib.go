// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written helpers shared by the Data USA novel commands (place, rank, measure).

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/other/datausa/internal/client"
)

// headlineMeasure maps a friendly measure key to the ACS 5-year cube that
// carries it. Live probes (2026-12-05) showed "Household Income" in
// acs_yg_household_income_5 is a household COUNT, so median household income
// comes from acs_ygr_median_household_income_race_5 without a Race drilldown.
type headlineMeasure struct {
	Key     string
	Cube    string
	Measure string
	Label   string
	// TopCode is the ACS ceiling value ("$250,000+" is published as 250001);
	// values at or above it are capped, not exact. Zero means no top-code.
	TopCode float64
}

var headlineMeasures = []headlineMeasure{
	{Key: "population", Cube: "acs_yg_total_population_5", Measure: "Population", Label: "Population"},
	{Key: "median_household_income", Cube: "acs_ygr_median_household_income_race_5", Measure: "Household Income by Race", Label: "Median household income (USD)", TopCode: 250001},
	{Key: "median_property_value", Cube: "acs_yg_housing_median_value_5", Measure: "Property Value", Label: "Median property value (USD)", TopCode: 2000001},
	{Key: "wage_gini", Cube: "acs_yg_gini_5", Measure: "Wage GINI", Label: "Wage Gini coefficient"},
}

var headlineAliases = map[string]string{
	"population": "population", "pop": "population",
	"income": "median_household_income", "median-income": "median_household_income", "median_income": "median_household_income",
	"median-household-income": "median_household_income", "median_household_income": "median_household_income", "household-income": "median_household_income",
	"property-value": "median_property_value", "property_value": "median_property_value", "home-value": "median_property_value",
	"median-property-value": "median_property_value", "median_property_value": "median_property_value",
	"gini": "wage_gini", "wage-gini": "wage_gini", "wage_gini": "wage_gini",
}

func headlineKeys() string {
	keys := make([]string, 0, len(headlineMeasures))
	for _, m := range headlineMeasures {
		keys = append(keys, m.Key)
	}
	return strings.Join(keys, ", ")
}

func lookupHeadline(name string) (headlineMeasure, error) {
	k := strings.ToLower(strings.TrimSpace(name))
	k = strings.ReplaceAll(k, " ", "-")
	if canon, ok := headlineAliases[k]; ok {
		for _, m := range headlineMeasures {
			if m.Key == canon {
				return m, nil
			}
		}
	}
	return headlineMeasure{}, fmt.Errorf("unknown measure %q; use one of: %s (or run 'measure find' and 'data' for any other measure)", name, headlineKeys())
}

// geoLevel describes a geography level searchable through /tesseract/members.
type geoLevel struct {
	Name     string // Tesseract level name
	Prefix   string // Census GEOID summary-level prefix
	StateCut string // level name used to cut this level by a parent state
}

var geoLevels = []geoLevel{
	{Name: "Place", Prefix: "16000US", StateCut: "State Place"},
	{Name: "County", Prefix: "05000US", StateCut: "State County"},
	{Name: "MSA", Prefix: "31000US"},
	{Name: "State", Prefix: "04000US"},
	{Name: "Congressional District", Prefix: "50000US", StateCut: "State Congressional District"},
	{Name: "Nation", Prefix: "01000US"},
}

func lookupGeoLevel(name string) (geoLevel, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	switch n {
	case "city", "cities", "town", "places":
		n = "place"
	case "counties":
		n = "county"
	case "metro", "metro-area":
		n = "msa"
	case "states":
		n = "state"
	case "congressional-district", "district", "cd":
		n = "congressional district"
	}
	for _, l := range geoLevels {
		if strings.ToLower(l.Name) == n {
			return l, nil
		}
	}
	return geoLevel{}, fmt.Errorf("unknown geography level %q; use place, county, msa, state, congressional-district or nation", name)
}

var geoIDPattern = regexp.MustCompile(`^[0-9]{5}US[0-9A-Z]*$`)

// placeRef is a resolved Data USA geography member.
type placeRef struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Level string `json:"level"`
}

// memberSearchCube is a cube whose Geography dimension exposes every
// level we search; members are shared across ACS cubes.
const memberSearchCube = "acs_yg_total_population_5"

type membersResponse struct {
	Members []struct {
		Key     any    `json:"key"`
		Caption string `json:"caption"`
	} `json:"members"`
}

func searchMembers(ctx context.Context, c *client.Client, level, query string, limit int) ([]placeRef, error) {
	params := map[string]string{"cube": memberSearchCube, "level": level, "search": query, "limit": strconv.Itoa(limit)}
	raw, err := c.Get(ctx, "/tesseract/members", params)
	if err != nil {
		return nil, err
	}
	var resp membersResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parsing members for level %s: %w", level, err)
	}
	out := make([]placeRef, 0, len(resp.Members))
	for _, m := range resp.Members {
		out = append(out, placeRef{ID: fmt.Sprint(m.Key), Name: m.Caption, Level: level})
	}
	return out, nil
}

// matchScore ranks a member caption against the query: 3 exact, 2 the caption
// starts with "query," (e.g. "Seattle, WA"), 1 any other hit.
func matchScore(query, caption string) int {
	q := strings.ToLower(strings.TrimSpace(query))
	cpt := strings.ToLower(caption)
	switch {
	case cpt == q:
		return 3
	case strings.HasPrefix(cpt, q+","), strings.HasPrefix(cpt, q+" city,"):
		return 2
	default:
		return 1
	}
}

type levelFailure struct {
	Level string `json:"level"`
	Error string `json:"error"`
}

// findPlaces searches each level and returns matches ordered by match quality
// then level preference. Per-level failures are returned, not swallowed.
func findPlaces(ctx context.Context, c *client.Client, query string, levels []geoLevel, perLevel int) ([]placeRef, []levelFailure) {
	matches, failures, _ := findPlacesWithCap(ctx, c, query, levels, perLevel)
	return matches, failures
}

// findPlacesWithCap is findPlaces plus a flag reporting whether any level
// returned as many rows as the per-level fetch limit (so more matches may
// exist on the server).
func findPlacesWithCap(ctx context.Context, c *client.Client, query string, levels []geoLevel, perLevel int) ([]placeRef, []levelFailure, bool) {
	type scored struct {
		ref   placeRef
		score int
		order int
		pop   float64
	}
	var all []scored
	var failures []levelFailure
	fetchLimit := max(perLevel, 25)
	levelCapped := false
	for i, l := range levels {
		refs, err := searchMembers(ctx, c, l.Name, query, fetchLimit)
		if err != nil {
			failures = append(failures, levelFailure{Level: l.Name, Error: err.Error()})
			continue
		}
		if len(refs) >= fetchLimit {
			levelCapped = true
		}
		// Population breaks ties between same-named places ("Portland, OR"
		// vs "Portland, AR"); a failed lookup just leaves API order.
		pops := map[string]measureValue{}
		if len(refs) > 1 {
			ids := make([]string, 0, len(refs))
			for _, r := range refs {
				ids = append(ids, r.ID)
			}
			if p, err := latestValues(ctx, c, headlineMeasures[0], l.Name, ids); err == nil {
				pops = p
			}
		}
		for _, r := range refs {
			all = append(all, scored{ref: r, score: matchScore(query, r.Name), order: i, pop: pops[r.ID].Value})
		}
	}
	sort.SliceStable(all, func(a, b int) bool {
		if all[a].score != all[b].score {
			return all[a].score > all[b].score
		}
		if all[a].order != all[b].order {
			return all[a].order < all[b].order
		}
		return all[a].pop > all[b].pop
	})
	out := make([]placeRef, 0, len(all))
	for _, s := range all {
		out = append(out, s.ref)
	}
	return out, failures, levelCapped
}

// resolvePlace turns a name or GEOID into one placeRef. levelHint restricts
// the search when non-empty.
func resolvePlace(ctx context.Context, c *client.Client, name, levelHint string) (placeRef, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return placeRef{}, fmt.Errorf("place name is empty")
	}
	var hinted *geoLevel
	if levelHint != "" {
		l, err := lookupGeoLevel(levelHint)
		if err != nil {
			return placeRef{}, err
		}
		hinted = &l
	}
	if geoIDPattern.MatchString(name) {
		for _, l := range geoLevels {
			if !strings.HasPrefix(name, l.Prefix) {
				continue
			}
			if hinted != nil && hinted.Name != l.Name {
				return placeRef{}, usageErr(fmt.Errorf("%s is a %s GEOID, but a %s is required here", name, l.Name, hinted.Name))
			}
			refs, err := searchMembers(ctx, c, l.Name, name, 1)
			if err != nil {
				return placeRef{}, err
			}
			for _, r := range refs {
				if r.ID == name {
					return r, nil
				}
			}
			return placeRef{}, notFoundErr(fmt.Errorf("GEOID %s is not a Data USA %s member", name, l.Name))
		}
	}
	// Search one level at a time (State first so "Texas" is the state, not
	// Texas City) and stop at the first level with an exact or "Name, ST"
	// match; this keeps resolution to a few calls per place.
	levels := []geoLevel{geoLevels[3], geoLevels[0], geoLevels[1], geoLevels[2]}
	if hinted != nil {
		levels = []geoLevel{*hinted}
	}
	var best []placeRef
	var failures []levelFailure
	for _, l := range levels {
		matches, fails := findPlaces(ctx, c, name, []geoLevel{l}, 5)
		failures = append(failures, fails...)
		if len(matches) == 0 {
			continue
		}
		if matchScore(name, matches[0].Name) >= 2 {
			return matches[0], nil
		}
		if best == nil {
			best = matches
		}
	}
	if len(best) == 0 {
		if len(failures) > 0 {
			return placeRef{}, fmt.Errorf("resolving %q: %s", name, failures[0].Error)
		}
		return placeRef{}, notFoundErr(fmt.Errorf("no Data USA geography matches %q; try 'place find %s' or a GEOID like 16000US5363000", name, name))
	}
	return best[0], nil
}

type dataResponse struct {
	Columns []string         `json:"columns"`
	Data    []map[string]any `json:"data"`
	Page    *tesseractPage   `json:"page,omitempty"`
}

func queryData(ctx context.Context, c *client.Client, params map[string]string) (dataResponse, error) {
	raw, err := c.Get(ctx, "/tesseract/data.jsonrecords", params)
	if err != nil {
		return dataResponse{}, err
	}
	var resp dataResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return dataResponse{}, fmt.Errorf("parsing data response: %w", err)
	}
	return resp, nil
}

func numberOf(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case int:
		return float64(n), true
	}
	return 0, false
}

func intOf(v any) int {
	f, ok := numberOf(v)
	if !ok {
		if s, ok := v.(string); ok {
			i, _ := strconv.Atoi(s)
			return i
		}
		return 0
	}
	return int(f)
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

// latestValues fetches the latest-year value of one measure for a set of
// members at one level, keyed by member ID.
type measureValue struct {
	Value float64
	Year  int
}

func latestValues(ctx context.Context, c *client.Client, m headlineMeasure, level string, ids []string) (map[string]measureValue, error) {
	params := map[string]string{
		"cube":       m.Cube,
		"drilldowns": level + ",Year",
		"measures":   m.Measure,
		"include":    level + ":" + strings.Join(ids, ","),
		"time":       "Year.latest",
	}
	resp, err := queryData(ctx, c, params)
	if err != nil {
		return nil, err
	}
	out := map[string]measureValue{}
	for _, row := range resp.Data {
		id := fmt.Sprint(row[level+" ID"])
		v, ok := numberOf(row[m.Measure])
		if !ok {
			continue
		}
		out[id] = measureValue{Value: v, Year: intOf(row["Year"])}
	}
	return out, nil
}

// tesseractPage reads the {page:{limit,offset,total}} block Tesseract returns
// with every data response. The generic paginator cannot see it because the
// limit parameter packs "limit,offset" into one value.
type tesseractPage struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	Total  int `json:"total"`
}

func readTesseractPage(raw json.RawMessage) (tesseractPage, int, bool) {
	var resp struct {
		Page *tesseractPage    `json:"page"`
		Data []json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &resp) != nil || resp.Page == nil {
		return tesseractPage{}, 0, false
	}
	return *resp.Page, len(resp.Data), true
}

// applyTesseractPageMeta sets meta.has_more, meta.total and meta.next_limit
// on a wrapped JSON envelope when a --limit cut the result set short.
func applyTesseractPageMeta(raw, wrapped json.RawMessage) json.RawMessage {
	page, n, ok := readTesseractPage(raw)
	if !ok {
		return wrapped
	}
	var env map[string]any
	if json.Unmarshal(wrapped, &env) != nil {
		return wrapped
	}
	meta, _ := env["meta"].(map[string]any)
	if meta == nil {
		meta = map[string]any{}
	}
	tesseractPageMetaMap(page, n, meta)
	env["meta"] = meta
	out, err := json.Marshal(env)
	if err != nil {
		return wrapped
	}
	return out
}

func tesseractPageMetaMap(page tesseractPage, n int, meta map[string]any) {
	meta["total"] = page.Total
	more := page.Offset+n < page.Total
	meta["has_more"] = more
	if more {
		meta["next_limit"] = fmt.Sprintf("%d,%d", max(page.Limit, n), page.Offset+n)
	}
}

// tesseractDefaultPageSize is the page size --all uses when --limit gives none.
const tesseractDefaultPageSize = 1000

// tesseractMaxPages caps --all so a server that never shortens a page cannot
// loop forever. A walk that hits the cap with rows left reports truncation.
// It is a var so tests can lower it.
var tesseractMaxPages = 5000

// parseTesseractLimit splits Tesseract's packed "limit[,offset]" value.
func parseTesseractLimit(v string) (size, offset int, err error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, 0, nil
	}
	parts := strings.SplitN(v, ",", 2)
	size, err = strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || size < 0 {
		return 0, 0, fmt.Errorf("invalid --limit %q: want N or N,OFFSET", v)
	}
	if len(parts) == 2 {
		offset, err = strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || offset < 0 {
			return 0, 0, fmt.Errorf("invalid --limit %q: want N or N,OFFSET", v)
		}
	}
	return size, offset, nil
}

// tesseractGetter is the slice of the API client the page walker needs.
type tesseractGetter interface {
	Get(ctx context.Context, path string, params map[string]string) (json.RawMessage, error)
}

// walkTesseractPages fetches every page of a Tesseract response by rewriting
// the packed "limit=size,offset" parameter. itemsKey names the array to
// collect ("data" for data.jsonrecords, "members" for members). Paging stops
// when the response page block says the total is reached, or, when there is
// no page block, when a page comes back shorter than the page size. The last
// response is returned with itemsKey replaced by every collected item and,
// when the server reported a total, a page block covering the full walk.
//
// truncated is true when the page cap stopped the walk with rows left. The
// returned object then keeps a page block whose total exceeds the rows
// collected (so has_more is true) or, when the server sent no page block,
// carries "truncated": true and "next_limit".
func walkTesseractPages(ctx context.Context, c tesseractGetter, path string, params map[string]string, itemsKey string) (json.RawMessage, bool, error) {
	size, start, err := parseTesseractLimit(params["limit"])
	if err != nil {
		return nil, false, err
	}
	if size == 0 {
		size = tesseractDefaultPageSize
	}
	p := make(map[string]string, len(params))
	for k, v := range params {
		p[k] = v
	}
	var (
		all   []json.RawMessage
		last  map[string]json.RawMessage
		total = -1
	)
	offset := start
	done := false
	for i := 0; i < tesseractMaxPages; i++ {
		p["limit"] = fmt.Sprintf("%d,%d", size, offset)
		raw, err := c.Get(ctx, path, p)
		if err != nil {
			return nil, false, err
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, false, fmt.Errorf("parsing %s page at offset %d: %w", path, offset, err)
		}
		last = obj
		var items []json.RawMessage
		if v, ok := obj[itemsKey]; ok {
			if err := json.Unmarshal(v, &items); err != nil {
				return nil, false, fmt.Errorf("parsing %s.%s at offset %d: %w", path, itemsKey, offset, err)
			}
		}
		all = append(all, items...)
		offset += len(items)
		var page tesseractPage
		if v, ok := obj["page"]; ok && json.Unmarshal(v, &page) == nil {
			total = page.Total
		}
		if len(items) == 0 {
			done = true
			break
		}
		if total >= 0 {
			if offset >= total {
				done = true
				break
			}
		} else if len(items) < size {
			done = true
			break
		}
	}
	if last == nil {
		last = map[string]json.RawMessage{}
	}
	if all == nil {
		all = []json.RawMessage{}
	}
	itemsRaw, err := json.Marshal(all)
	if err != nil {
		return nil, false, err
	}
	last[itemsKey] = itemsRaw
	if total >= 0 {
		pageRaw, _ := json.Marshal(tesseractPage{Limit: len(all), Offset: start, Total: total})
		last["page"] = pageRaw
	} else if !done {
		last["truncated"] = json.RawMessage("true")
		next, _ := json.Marshal(fmt.Sprintf("%d,%d", size, offset))
		last["next_limit"] = next
	}
	out, err := json.Marshal(last)
	if err != nil {
		return nil, false, err
	}
	return out, !done, nil
}

// usesTesseractPackedLimit reports whether a synced resource pages via
// Tesseract's packed "limit=size,offset" query parameter.
func usesTesseractPackedLimit(resource string) bool {
	return resource == "data" || resource == "members"
}

// syncTesseractPageSpec computes the page size and offset for one sync page
// of a packed-limit Tesseract resource. A non-empty resumed cursor overrides
// any initial offset carried by userLimit while preserving a user-chosen page size.
func syncTesseractPageSpec(defaultLimit int, userLimit, cursor string) (size, offset int, err error) {
	size = defaultLimit
	if size <= 0 {
		size = 100
	}
	if strings.TrimSpace(userLimit) != "" {
		uSize, uOffset, parseErr := parseTesseractLimit(userLimit)
		if parseErr != nil {
			return 0, 0, parseErr
		}
		if uSize > 0 {
			size = uSize
		}
		offset = uOffset
	}
	if c := strings.TrimSpace(cursor); c != "" {
		resumed, convErr := strconv.Atoi(c)
		if convErr == nil && resumed >= 0 {
			offset = resumed
		}
	}
	return size, offset, nil
}

// tesseractCacheWrite is the write-through hook; tests replace it.
var tesseractCacheWrite = writeThroughCacheWithQuery

// readTesseractAll serves --all for data and members. It walks every page,
// writes the result through to the local store in auto mode (the same as the
// generic paginated read), and on truncation warns on stderr. responsePath
// selects what the caller treats as its data ("data" for data.jsonrecords,
// "" for the whole members object). pageRaw is the full walked body for page
// metadata. A failure on any page, including a network error in auto mode,
// is returned as an error: the generic reader cannot page Tesseract, so
// falling back to it would report page 1 as a complete result.
func readTesseractAll(ctx context.Context, c tesseractGetter, flags *rootFlags, resourceType, path string, params map[string]string, itemsKey, responsePath string, warn io.Writer) (data, pageRaw json.RawMessage, prov DataProvenance, err error) {
	walked, truncated, err := walkTesseractPages(ctx, c, path, params, itemsKey)
	if err != nil {
		return nil, nil, DataProvenance{}, fmt.Errorf("--all stopped before reading every page, so no partial result is returned: %w (retry, or use --data-source local for synced rows)", err)
	}
	data = walked
	if responsePath != "" {
		var obj map[string]json.RawMessage
		if json.Unmarshal(walked, &obj) == nil {
			data = obj[responsePath]
		}
	}
	if flags.dataSource != "live" {
		tesseractCacheWrite(ctx, resourceType, path, params, data)
	}
	if truncated && warn != nil {
		fmt.Fprintf(warn, "warning: --all stopped after %d pages with rows left; the result is incomplete (has_more=true). Narrow the query or page on with --limit.\n", tesseractMaxPages)
	}
	return data, walked, attachFreshness(DataProvenance{Source: "live", ResourceType: resourceType}, flags), nil
}
