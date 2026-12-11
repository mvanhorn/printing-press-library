// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: Linked Art flattening and search/resolve helpers shared by the
// object, maker, and collection commands.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/internal/client"
)

const (
	aatEnglish      = "300388277"
	aatDutch        = "300388256"
	aatObjectNumber = "300312355"
	aatDescription  = "300048722"
	aatWebPage      = "300264578"
	pidPrefix       = "https://id.rijksmuseum.nl/"
	searchPath      = "/search/collection"
	searchPageSize  = 100
)

var unitNames = map[string]string{
	"300379098": "cm",
	"300379097": "mm",
	"300379226": "kg",
	"300379225": "g",
}

// ObjectSummary is the flat, agent-friendly view of a Linked Art HumanMadeObject.
type ObjectSummary struct {
	ID           string     `json:"id"`
	PID          string     `json:"pid"`
	ObjectNumber string     `json:"object_number"`
	Title        string     `json:"title"`
	TitleNL      string     `json:"title_nl,omitempty"`
	Maker        string     `json:"maker"`
	Makers       []MakerRef `json:"makers"`
	Date         string     `json:"date"`
	YearStart    int        `json:"year_start,omitempty"`
	YearEnd      int        `json:"year_end,omitempty"`
	Types        []string   `json:"types"`
	Materials    []string   `json:"materials"`
	Dimensions   []string   `json:"dimensions"`
	Description  string     `json:"description,omitempty"`
	ImageURL     string     `json:"image_url,omitempty"`
	Rights       string     `json:"rights,omitempty"`
	WebURL       string     `json:"web_url,omitempty"`
	Sets         []string   `json:"sets,omitempty"`
	RawType      string     `json:"record_type"`
}

// MakerRef names a maker attached to an object's production.
type MakerRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
}

// MakerSummary is the flat view of a Linked Art Person or Group record.
type MakerSummary struct {
	ID          string            `json:"id"`
	PID         string            `json:"pid"`
	Name        string            `json:"name"`
	RecordType  string            `json:"record_type"`
	Born        string            `json:"born,omitempty"`
	Died        string            `json:"died,omitempty"`
	BirthPlace  string            `json:"birth_place_id,omitempty"`
	DeathPlace  string            `json:"death_place_id,omitempty"`
	Authorities map[string]string `json:"authorities"`
	Description string            `json:"description,omitempty"`
}

type jsonMap = map[string]any

var numericIDRe = regexp.MustCompile(`^\d+$`)

// pidNumber extracts the numeric identifier from a PID URL, data URL, or bare number.
func pidNumber(ref string) string {
	ref = strings.TrimSpace(ref)
	ref = strings.TrimSuffix(ref, "/")
	if i := strings.LastIndex(ref, "/"); i >= 0 && (strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://")) {
		ref = ref[i+1:]
	}
	if i := strings.Index(ref, "?"); i >= 0 {
		ref = ref[:i]
	}
	return ref
}

func isNumericID(ref string) bool { return numericIDRe.MatchString(pidNumber(ref)) }

func asList(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	if m, ok := v.(map[string]any); ok {
		return []any{m}
	}
	return nil
}

func asMap(v any) jsonMap {
	m, _ := v.(map[string]any)
	return m
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func idSuffix(id string) string {
	if i := strings.LastIndex(id, "/"); i >= 0 {
		return id[i+1:]
	}
	return id
}

// langOf returns "en", "nl", or "" from a Linked Art language array.
func langOf(m jsonMap) string {
	for _, l := range asList(m["language"]) {
		switch idSuffix(str(asMap(l)["id"])) {
		case aatEnglish:
			return "en"
		case aatDutch:
			return "nl"
		}
	}
	return ""
}

func classifiedAs(m jsonMap, aat string) bool {
	for _, c := range asList(m["classified_as"]) {
		if idSuffix(str(asMap(c)["id"])) == aat {
			return true
		}
	}
	return false
}

// notation picks the notation value for lang, falling back to any value.
func notation(m jsonMap, lang string) string {
	fallback := ""
	for _, n := range asList(m["notation"]) {
		nm := asMap(n)
		v := str(nm["@value"])
		if v == "" {
			continue
		}
		if str(nm["@language"]) == lang {
			return v
		}
		if fallback == "" {
			fallback = v
		}
	}
	return fallback
}

func pickLang(byLang map[string]string, order ...string) string {
	for _, l := range order {
		if v := byLang[l]; v != "" {
			return v
		}
	}
	for _, v := range byLang {
		if v != "" {
			return v
		}
	}
	return ""
}

func yearOf(ts string) int {
	if len(ts) < 4 {
		return 0
	}
	sign := 1
	if strings.HasPrefix(ts, "-") {
		sign = -1
		ts = ts[1:]
	}
	y := 0
	for _, r := range ts {
		if r < '0' || r > '9' {
			break
		}
		y = y*10 + int(r-'0')
	}
	return sign * y
}

func timespanLabel(ts jsonMap) string {
	names := map[string]string{}
	for _, n := range asList(ts["identified_by"]) {
		nm := asMap(n)
		if c := str(nm["content"]); c != "" {
			if _, ok := names[langOf(nm)]; !ok {
				names[langOf(nm)] = c
			}
		}
	}
	if v := pickLang(names, "en", "nl", ""); v != "" {
		return v
	}
	b, e := yearOf(str(ts["begin_of_the_begin"])), yearOf(str(ts["end_of_the_end"]))
	switch {
	case b != 0 && e != 0 && b != e:
		return fmt.Sprintf("%d-%d", b, e)
	case b != 0:
		return fmt.Sprintf("%d", b)
	}
	return ""
}

// flattenObject converts a Linked Art HumanMadeObject document into ObjectSummary.
func flattenObject(raw json.RawMessage) (ObjectSummary, error) {
	var doc jsonMap
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ObjectSummary{}, fmt.Errorf("parsing Linked Art record: %w", err)
	}
	s := ObjectSummary{
		PID:        str(doc["id"]),
		RawType:    str(doc["type"]),
		Makers:     make([]MakerRef, 0),
		Types:      make([]string, 0),
		Materials:  make([]string, 0),
		Dimensions: make([]string, 0),
	}
	s.ID = pidNumber(s.PID)

	titles := map[string]string{}
	for _, it := range asList(doc["identified_by"]) {
		m := asMap(it)
		switch str(m["type"]) {
		case "Identifier":
			if s.ObjectNumber == "" && classifiedAs(m, aatObjectNumber) {
				s.ObjectNumber = str(m["content"])
			}
		case "Name":
			l := langOf(m)
			if _, ok := titles[l]; !ok {
				titles[l] = str(m["content"])
			}
		}
	}
	s.Title = pickLang(titles, "en", "nl", "")
	s.TitleNL = titles["nl"]
	if s.TitleNL == s.Title {
		s.TitleNL = ""
	}

	prod := asMap(doc["produced_by"])
	parts := asList(prod["part"])
	if len(parts) == 0 && prod != nil {
		parts = []any{prod}
	}
	seen := map[string]bool{}
	for _, p := range parts {
		pm := asMap(p)
		role := ""
		for _, r := range asList(pm["referred_to_by"]) {
			rm := asMap(r)
			if langOf(rm) == "en" && strings.Contains(str(rm["content"]), ":") {
				role = strings.TrimSpace(strings.SplitN(str(rm["content"]), ":", 2)[0])
				break
			}
		}
		for _, who := range asList(pm["carried_out_by"]) {
			wm := asMap(who)
			id := pidNumber(str(wm["id"]))
			name := notation(wm, "en")
			if name == "" {
				name = str(wm["_label"])
			}
			key := id + "|" + name
			if seen[key] || (id == "" && name == "") {
				continue
			}
			seen[key] = true
			s.Makers = append(s.Makers, MakerRef{ID: id, Name: name, Role: role})
		}
		if len(asList(pm["carried_out_by"])) == 0 {
			s.Makers = appendAssignedMakers(s.Makers, pm, role, seen)
		}
	}
	names := make([]string, 0, len(s.Makers))
	for _, mk := range s.Makers {
		if mk.Name != "" {
			names = append(names, mk.Name)
		}
	}
	s.Maker = strings.Join(names, "; ")
	if ts := asMap(prod["timespan"]); ts != nil {
		s.Date = timespanLabel(ts)
		s.YearStart = yearOf(str(ts["begin_of_the_begin"]))
		s.YearEnd = yearOf(str(ts["end_of_the_end"]))
	}

	for _, c := range asList(doc["classified_as"]) {
		if v := notation(asMap(c), "en"); v != "" {
			s.Types = append(s.Types, v)
		}
	}
	for _, c := range asList(doc["made_of"]) {
		if v := notation(asMap(c), "en"); v != "" {
			s.Materials = append(s.Materials, v)
		}
	}
	for _, d := range asList(doc["dimension"]) {
		dm := asMap(d)
		label := ""
		for _, c := range asList(dm["classified_as"]) {
			if v := notation(asMap(c), "en"); v != "" {
				label = v
				break
			}
		}
		val := fmt.Sprint(dm["value"])
		if dm["value"] == nil {
			continue
		}
		unit := unitNames[idSuffix(str(asMap(dm["unit"])["id"]))]
		s.Dimensions = append(s.Dimensions, strings.TrimSpace(fmt.Sprintf("%s %s %s", label, val, unit)))
	}

	descs := map[string]string{}
	for _, so := range asList(doc["subject_of"]) {
		sm := asMap(so)
		for _, dc := range asList(sm["digitally_carried_by"]) {
			dcm := asMap(dc)
			for _, ap := range asList(dcm["access_point"]) {
				u := str(asMap(ap)["id"])
				switch {
				case strings.Contains(u, "iiif.") && s.ImageURL == "":
					s.ImageURL = u
					for _, r := range asList(dcm["referred_to_by"]) {
						if c := str(asMap(r)["content"]); c != "" {
							s.Rights = c
						}
					}
				case strings.Contains(u, "rijksmuseum.nl/") && s.WebURL == "":
					s.WebURL = u
				}
			}
		}
		lang := langOf(sm)
		for _, part := range asList(sm["part"]) {
			pm := asMap(part)
			if classifiedAs(pm, aatDescription) && str(pm["content"]) != "" {
				if _, ok := descs[lang]; !ok {
					descs[lang] = str(pm["content"])
				}
			}
		}
	}
	s.Description = pickLang(descs, "en", "nl", "")
	for _, m := range asList(doc["member_of"]) {
		if id := str(asMap(m)["id"]); id != "" {
			s.Sets = append(s.Sets, id)
		}
	}
	return s, nil
}

// flattenMaker converts a Linked Art Person/Group document into MakerSummary.
func flattenMaker(raw json.RawMessage) (MakerSummary, error) {
	var doc jsonMap
	if err := json.Unmarshal(raw, &doc); err != nil {
		return MakerSummary{}, fmt.Errorf("parsing Linked Art record: %w", err)
	}
	m := MakerSummary{PID: str(doc["id"]), RecordType: str(doc["type"]), Authorities: map[string]string{}}
	m.ID = pidNumber(m.PID)
	names := map[string]string{}
	for _, it := range asList(doc["identified_by"]) {
		im := asMap(it)
		if str(im["type"]) == "Name" {
			l := langOf(im)
			if _, ok := names[l]; !ok {
				names[l] = str(im["content"])
			}
		}
	}
	m.Name = pickLang(names, "en", "nl", "")
	if m.Name == "" {
		m.Name = notation(doc, "en")
	}
	if b := asMap(doc["born"]); b != nil {
		m.Born = timespanLabel(asMap(b["timespan"]))
		for _, p := range asList(b["took_place_at"]) {
			m.BirthPlace = pidNumber(str(asMap(p)["id"]))
		}
	}
	if d := asMap(doc["died"]); d != nil {
		m.Died = timespanLabel(asMap(d["timespan"]))
		for _, p := range asList(d["took_place_at"]) {
			m.DeathPlace = pidNumber(str(asMap(p)["id"]))
		}
	}
	for _, e := range asList(doc["equivalent"]) {
		u := str(asMap(e)["id"])
		switch {
		case strings.Contains(u, "ulan"):
			m.Authorities["ulan"] = u
		case strings.Contains(u, "viaf.org"):
			m.Authorities["viaf"] = u
		case strings.Contains(u, "wikidata.org"):
			m.Authorities["wikidata"] = u
		case strings.Contains(u, "rkd.nl"):
			m.Authorities["rkd"] = u
		case strings.HasPrefix(u, pidPrefix):
			// self-reference to another Rijksmuseum record; not an external authority
		default:
			if u != "" {
				m.Authorities[strings.SplitN(strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://"), "/", 2)[0]] = u
			}
		}
	}
	descs := map[string]string{}
	for _, r := range asList(doc["referred_to_by"]) {
		rm := asMap(r)
		if c := str(rm["content"]); c != "" {
			if _, ok := descs[langOf(rm)]; !ok {
				descs[langOf(rm)] = c
			}
		}
	}
	m.Description = pickLang(descs, "en", "nl", "")
	return m, nil
}

// searchPage is the Linked Art Search OrderedCollectionPage subset we use.
type searchPage struct {
	PartOf struct {
		TotalItems int `json:"totalItems"`
	} `json:"partOf"`
	Next *struct {
		ID string `json:"id"`
	} `json:"next"`
	OrderedItems []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"orderedItems"`
}

func pageTokenFrom(nextURL string) string {
	u, err := url.Parse(nextURL)
	if err != nil {
		return ""
	}
	return u.Query().Get("pageToken")
}

// searchIDs runs collection search and follows pageToken until limit IDs are
// collected or maxPages pages were read. It returns IDs, the server total, and
// pages scanned.
func searchIDs(ctx context.Context, c *client.Client, params map[string]string, limit, maxPages int) ([]string, int, int, error) {
	ids := make([]string, 0)
	total := 0
	pages := 0
	p := map[string]string{}
	for k, v := range params {
		if v != "" {
			p[k] = v
		}
	}
	for pages < maxPages {
		raw, err := c.Get(ctx, searchPath, p)
		if err != nil {
			return ids, total, pages, err
		}
		pages++
		var page searchPage
		if err := json.Unmarshal(raw, &page); err != nil {
			return ids, total, pages, fmt.Errorf("parsing search page: %w", err)
		}
		total = page.PartOf.TotalItems
		for _, it := range page.OrderedItems {
			ids = append(ids, pidNumber(it.ID))
			if limit > 0 && len(ids) >= limit {
				return ids, total, pages, nil
			}
		}
		if page.Next == nil || page.Next.ID == "" || len(page.OrderedItems) == 0 {
			break
		}
		tok := pageTokenFrom(page.Next.ID)
		if tok == "" || tok == p["pageToken"] {
			break
		}
		p["pageToken"] = tok
	}
	return ids, total, pages, nil
}

// searchCursor reads collection search one page at a time so callers can stop
// as soon as they have enough results.
type searchCursor struct {
	c      *client.Client
	params map[string]string
	pages  int
	total  int
	done   bool
}

func newSearchCursor(c *client.Client, params map[string]string) *searchCursor {
	p := map[string]string{}
	for k, v := range params {
		if v != "" {
			p[k] = v
		}
	}
	return &searchCursor{c: c, params: p}
}

// next returns the IDs on the next page; done reports that no page follows.
func (sc *searchCursor) next(ctx context.Context) (ids []string, done bool, err error) {
	if sc.done {
		return nil, true, nil
	}
	raw, err := sc.c.Get(ctx, searchPath, sc.params)
	if err != nil {
		return nil, false, err
	}
	sc.pages++
	var page searchPage
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, false, fmt.Errorf("parsing search page: %w", err)
	}
	sc.total = page.PartOf.TotalItems
	for _, it := range page.OrderedItems {
		ids = append(ids, pidNumber(it.ID))
	}
	tok := ""
	if page.Next != nil {
		tok = pageTokenFrom(page.Next.ID)
	}
	if len(page.OrderedItems) == 0 || tok == "" || tok == sc.params["pageToken"] {
		sc.done = true
	} else {
		sc.params["pageToken"] = tok
	}
	return ids, sc.done, nil
}

// candidateScan is the result of scanCandidates.
type candidateScan struct {
	Rows     []ObjectSummary
	Failures []FetchFailure
	Scanned  int
	Capped   bool // maxScan stopped the scan while more matches remained
}

// publicDomainScan is the result of scanForPublicDomain.
type publicDomainScan = candidateScan

// scanForPublicDomain pulls candidate IDs page by page and resolves them in
// batches, stopping as soon as limit public-domain rows are found, the search
// ends, or maxScan candidates were resolved.
func scanForPublicDomain(ctx context.Context, nextPage func(context.Context) ([]string, bool, error), hydrate func([]string) ([]ObjectSummary, []FetchFailure), limit, maxScan, batch int) (publicDomainScan, error) {
	return scanCandidates(ctx, nextPage, hydrate, func(r ObjectSummary) bool { return isPublicDomain(r.Rights) }, limit, maxScan, batch)
}

// scanCandidates pulls candidate IDs page by page, resolves them in batches,
// and keeps rows that pass keep. It stops as soon as limit rows are kept, the
// search ends, or maxScan candidates were resolved. keep is never called once
// limit rows are kept, so expensive per-row checks stop early too.
func scanCandidates(ctx context.Context, nextPage func(context.Context) ([]string, bool, error), hydrate func([]string) ([]ObjectSummary, []FetchFailure), keep func(ObjectSummary) bool, limit, maxScan, batch int) (candidateScan, error) {
	var res candidateScan
	if batch < 1 {
		batch = 1
	}
	for len(res.Rows) < limit {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		ids, done, err := nextPage(ctx)
		if err != nil {
			return res, err
		}
		for start := 0; start < len(ids) && len(res.Rows) < limit; {
			if res.Scanned >= maxScan {
				res.Capped = true
				return res, nil
			}
			end := min(start+batch, len(ids), start+maxScan-res.Scanned)
			got, fails := hydrate(ids[start:end])
			res.Failures = append(res.Failures, fails...)
			for _, r := range got {
				if len(res.Rows) >= limit {
					break
				}
				if keep(r) {
					res.Rows = append(res.Rows, r)
				}
			}
			res.Scanned += end - start
			start = end
			if res.Scanned >= maxScan && len(res.Rows) < limit && (start < len(ids) || !done) {
				res.Capped = true
				return res, nil
			}
		}
		if done {
			break
		}
	}
	return res, nil
}

// searchTotal returns partOf.totalItems for a search without paging.
func searchTotal(ctx context.Context, c *client.Client, params map[string]string) (int, error) {
	_, total, _, err := searchIDs(ctx, c, params, 1, 1)
	return total, err
}

// resolveObjectRef accepts a numeric ID, PID URL, or object number (SK-C-5)
// and returns the numeric Linked Data ID.
func resolveObjectRef(ctx context.Context, c *client.Client, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("empty object reference")
	}
	if isNumericID(ref) {
		return pidNumber(ref), nil
	}
	if strings.ContainsAny(ref, "*?") {
		return "", usageErr(fmt.Errorf("object reference %q must be an exact object number or ID; use collection rows --object-number for wildcard searches", ref))
	}
	ids, _, _, err := searchIDs(ctx, c, map[string]string{"objectNumber": ref}, 1, 1)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", notFoundErr(fmt.Errorf("no object with object number %q (try the exact number, e.g. SK-C-5)", ref))
	}
	return ids[0], nil
}

func fetchEntity(ctx context.Context, c *client.Client, id string) (json.RawMessage, error) {
	return c.Get(ctx, "/"+pidNumber(id), nil)
}

func fetchObject(ctx context.Context, c *client.Client, id string) (ObjectSummary, error) {
	raw, err := fetchEntity(ctx, c, id)
	if err != nil {
		return ObjectSummary{}, err
	}
	return flattenObject(raw)
}

func fetchMaker(ctx context.Context, c *client.Client, id string) (MakerSummary, error) {
	raw, err := fetchEntity(ctx, c, id)
	if err != nil {
		return MakerSummary{}, err
	}
	return flattenMaker(raw)
}

// FetchFailure records one failed resolve during a fan-out.
type FetchFailure struct {
	ID    string `json:"id"`
	Error string `json:"error"`
}

// hydrateObjects resolves IDs concurrently, preserving input order. Failed
// fetches are reported separately and never appear as zero-valued rows.
func hydrateObjects(ctx context.Context, c *client.Client, ids []string, concurrency int) ([]ObjectSummary, []FetchFailure) {
	if concurrency < 1 {
		concurrency = 1
	}
	results := make([]*ObjectSummary, len(ids))
	errs := make([]error, len(ids))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			s, err := fetchObject(ctx, c, id)
			if err != nil {
				errs[i] = err
				return
			}
			results[i] = &s
		}(i, id)
	}
	wg.Wait()
	rows := make([]ObjectSummary, 0, len(ids))
	failures := make([]FetchFailure, 0)
	for i := range ids {
		if errs[i] != nil {
			failures = append(failures, FetchFailure{ID: ids[i], Error: errs[i].Error()})
			continue
		}
		if results[i] != nil {
			rows = append(rows, *results[i])
		}
	}
	return rows, failures
}

func sortObjectsByDate(rows []ObjectSummary) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i].YearStart, rows[j].YearStart
		if a == 0 {
			return false
		}
		if b == 0 {
			return true
		}
		return a < b
	})
}

// objectRowMap is the compact human-table projection of an ObjectSummary.
func objectRowMap(s ObjectSummary) map[string]any {
	return map[string]any{
		"object_number": s.ObjectNumber,
		"title":         truncateText(s.Title, 60),
		"maker":         truncateText(s.Maker, 40),
		"date":          s.Date,
		"image":         s.ImageURL != "",
	}
}

func truncateText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// iiifBase returns the IIIF image service base (https://iiif.micr.io/<id>)
// from a full image URL, or "" if the URL is not a IIIF Image API URL.
func iiifBase(imageURL string) string {
	i := strings.Index(imageURL, "/full/")
	if i < 0 || !strings.Contains(imageURL, "iiif") {
		return ""
	}
	return imageURL[:i]
}

// iiifSized builds a IIIF Image API URL for a given width (0 = max).
func iiifSized(imageURL string, width int) string {
	base := iiifBase(imageURL)
	if base == "" {
		return imageURL
	}
	size := "max"
	if width > 0 {
		size = fmt.Sprintf("%d,", width)
	}
	return fmt.Sprintf("%s/full/%s/0/default.jpg", base, size)
}

func isPublicDomain(rights string) bool {
	r := strings.ToLower(rights)
	return strings.Contains(r, "publicdomain") || strings.Contains(r, "public domain") || strings.Contains(r, "/zero/")
}

// appendAssignedMakers handles production parts whose maker is recorded only
// through an AttributeAssignment (for example "mentioned on object"), where the
// person appears in assigned_by[].assigned and the display name lives in the
// English creator statement (AAT 300435417).
func appendAssignedMakers(makers []MakerRef, part jsonMap, role string, seen map[string]bool) []MakerRef {
	var names []string
	for _, r := range asList(part["referred_to_by"]) {
		rm := asMap(r)
		if langOf(rm) != "en" || !classifiedAs(rm, "300435417") {
			continue
		}
		names = append(names, stripQualifier(str(rm["content"])))
	}
	var ids []string
	for _, a := range asList(part["assigned_by"]) {
		am := asMap(a)
		if prop := str(am["assigned_property"]); prop != "" && prop != "carried_out_by" {
			continue
		}
		for _, who := range asList(am["assigned"]) {
			wm := asMap(who)
			if t := str(wm["type"]); t != "" && t != "Person" && t != "Group" {
				continue
			}
			ids = append(ids, pidNumber(str(wm["id"])))
		}
	}
	n := max(len(ids), len(names))
	for i := 0; i < n; i++ {
		ref := MakerRef{Role: role}
		if i < len(ids) {
			ref.ID = ids[i]
		}
		// Names pair with IDs only when the counts agree; otherwise keep the
		// ID and let maker get resolve the name.
		if i < len(names) && (len(names) == len(ids) || len(ids) == 0) {
			ref.Name = names[i]
		}
		key := ref.ID + "|" + ref.Name
		if seen[key] || (ref.ID == "" && ref.Name == "") {
			continue
		}
		seen[key] = true
		makers = append(makers, ref)
	}
	return makers
}

// stripQualifier removes a trailing parenthetical such as "(mentioned on object)"
// or "(paint)" from a catalogue label.
func stripQualifier(v string) string {
	v = strings.TrimSpace(v)
	for strings.HasSuffix(v, ")") {
		i := strings.LastIndex(v, " (")
		if i <= 0 {
			break
		}
		v = strings.TrimSpace(v[:i])
	}
	return v
}

// citationMedium renders material labels the way a citation reads them:
// qualifiers dropped, and a single paint on a single support becomes
// "oil on canvas".
func citationMedium(materials []string) string {
	clean := make([]string, 0, len(materials))
	for _, m := range materials {
		if v := stripQualifier(m); v != "" {
			clean = append(clean, v)
		}
	}
	var paints, others []string
	for _, m := range clean {
		if strings.HasSuffix(m, " paint") {
			paints = append(paints, strings.TrimSuffix(m, " paint"))
		} else {
			others = append(others, m)
		}
	}
	if len(paints) == 1 && len(others) == 1 {
		return paints[0] + " on " + others[0]
	}
	return strings.Join(clean, ", ")
}
