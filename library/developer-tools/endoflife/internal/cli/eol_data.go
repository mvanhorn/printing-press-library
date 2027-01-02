// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written support for the endoflife.date portfolio commands
// (stack check, upcoming, upgrade-path, compare, resolve, fresh).
// pp:data-source live

package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/endoflife/internal/cliutil"
)

// eolDateLayout is the calendar-date format endoflife.date uses for every
// lifecycle field (releaseDate, eoasFrom, eolFrom, eoesFrom, latest.date).
const eolDateLayout = "2006-01-02"

type eolLatest struct {
	Name string `json:"name"`
	Date string `json:"date"`
	Link string `json:"link"`
}

type eolRelease struct {
	Name         string     `json:"name"`
	Label        string     `json:"label"`
	ReleaseDate  string     `json:"releaseDate"`
	IsLts        bool       `json:"isLts"`
	LtsFrom      *string    `json:"ltsFrom"`
	IsEoas       *bool      `json:"isEoas"`
	EoasFrom     *string    `json:"eoasFrom"`
	IsEol        *bool      `json:"isEol"`
	EolFrom      *string    `json:"eolFrom"`
	IsEoes       *bool      `json:"isEoes"`
	EoesFrom     *string    `json:"eoesFrom"`
	IsMaintained bool       `json:"isMaintained"`
	Latest       *eolLatest `json:"latest"`
}

type eolIdentifier struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type eolProduct struct {
	Name        string          `json:"name"`
	Label       string          `json:"label"`
	Aliases     []string        `json:"aliases"`
	Category    string          `json:"category"`
	Tags        []string        `json:"tags"`
	Identifiers []eolIdentifier `json:"identifiers"`
	Releases    []eolRelease    `json:"releases"`
}

type eolSnapshot struct {
	GeneratedAt  string       `json:"generated_at"`
	LastModified string       `json:"last_modified"`
	Products     []eolProduct `json:"result"`
	byName       map[string]*eolProduct
}

// loadEOLSnapshot fetches /products/full (every product with every release)
// through the generated client, so retries, rate limiting and the short-lived
// response cache all apply. One request answers every portfolio question.
func loadEOLSnapshot(cmd *cobra.Command, flags *rootFlags) (*eolSnapshot, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, err
	}
	ctx, cancel := boundCtx(cmd.Context(), flags)
	defer cancel()
	data, err := c.Get(ctx, "/products/full", nil)
	if err != nil {
		return nil, classifyAPIErrorOnly(err)
	}
	var snap eolSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, apiErr(fmt.Errorf("parsing /products/full response: %w", err))
	}
	if len(snap.Products) == 0 {
		return nil, apiErr(fmt.Errorf("endoflife.date returned no products from /products/full"))
	}
	snap.byName = make(map[string]*eolProduct, len(snap.Products)*2)
	for i := range snap.Products {
		p := &snap.Products[i]
		snap.byName[strings.ToLower(p.Name)] = p
	}
	// Aliases resolve only when they do not shadow a real product slug.
	for i := range snap.Products {
		p := &snap.Products[i]
		for _, a := range p.Aliases {
			key := strings.ToLower(a)
			if _, taken := snap.byName[key]; !taken {
				snap.byName[key] = p
			}
		}
	}
	return &snap, nil
}

func (s *eolSnapshot) product(name string) *eolProduct {
	return s.byName[strings.ToLower(strings.TrimSpace(name))]
}

func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

// matchCycle maps a user version ("3.9", "3.9.18", "18", "v18.19.0") to the
// product's release cycle. Exact match wins, then the longest cycle name that
// is a dotted prefix of the version. Returns nil when no cycle matches.
func (p *eolProduct) matchCycle(version string) *eolRelease {
	v := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if v == "" {
		return nil
	}
	var best *eolRelease
	for i := range p.Releases {
		r := &p.Releases[i]
		name := strings.ToLower(r.Name)
		lv := strings.ToLower(v)
		if lv == name {
			return r
		}
		// The cycle is a prefix of the version when the next character is not
		// a digit: 3.9.18 -> 3.9, 1.1.1w -> 1.1.1, 8u392 -> 8, but 3.10 !-> 3.1.
		if strings.HasPrefix(lv, name) && !isASCIIDigit(lv[len(name)]) {
			if best == nil || len(r.Name) > len(best.Name) {
				best = r
			}
		}
	}
	return best
}

func parseEOLDate(s *string) (time.Time, bool) {
	if s == nil || *s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(eolDateLayout, *s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func strPtrValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func eolToday() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func daysBetween(from, to time.Time) int {
	return int(to.Sub(from).Hours() / 24)
}

// eolStatus classifies one release against today. Status values:
// "eol" (past end of life, no extended support), "extended" (past end of
// life but inside extended support), "warn" (end of life within warnDays),
// "ok" (supported). daysToEOL is nil when the product publishes no date.
func eolStatus(r *eolRelease, today time.Time, warnDays int) (string, *int) {
	eolDate, hasEOL := parseEOLDate(r.EolFrom)
	var days *int
	if hasEOL {
		d := daysBetween(today, eolDate)
		days = &d
	}
	pastEOL := (r.IsEol != nil && *r.IsEol) || (hasEOL && !eolDate.After(today))
	if pastEOL {
		if eoes, ok := parseEOLDate(r.EoesFrom); ok {
			if eoes.After(today) {
				return "extended", days
			}
			return "eol", days
		}
		// isEoes=false with no end date: extended support is running with no
		// published end (e.g. nodejs 18/20 via commercial vendors).
		if r.IsEoes != nil && !*r.IsEoes {
			return "extended", days
		}
		return "eol", days
	}
	if days != nil && *days <= warnDays {
		return "warn", days
	}
	return "ok", days
}

func latestName(r *eolRelease) string {
	if r.Latest == nil {
		return ""
	}
	return r.Latest.Name
}

func hasTag(tags []string, want string) bool {
	for _, t := range tags {
		if strings.EqualFold(t, want) {
			return true
		}
	}
	return false
}

// splitProductVersion accepts "python@3.9", "python 3.9" (.tool-versions
// style) and "python:3.9". The version may be empty.
func splitProductVersion(s string) (string, string) {
	s = strings.TrimSpace(s)
	for _, sep := range []string{"@", " ", "\t", ":"} {
		if i := strings.Index(s, sep); i > 0 {
			return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:])
		}
	}
	return s, ""
}

// readPairLines reads one product@version pair per line, skipping blank
// lines and # comments. .tool-versions lines ("nodejs 20.11.0") work too.
func readPairLines(r io.Reader) ([]string, error) {
	var out []string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if i := strings.Index(line, "#"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	return out, sc.Err()
}

// printEOLRows renders rows as JSON (through the shared output pipeline so
// --select/--csv/--compact apply) or as a sanitized human table.
func printEOLRows(cmd *cobra.Command, flags *rootFlags, v any, headers []string, rows [][]string, keep []string) error {
	w := cmd.OutOrStdout()
	if !wantsHumanTable(w, flags) {
		return printJSONFilteredKeep(w, v, flags, keep...)
	}
	if len(rows) == 0 {
		fmt.Fprintln(w, "No matching releases.")
		return nil
	}
	tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(headers, "\t"))
	for _, row := range rows {
		clean := make([]string, len(row))
		for i, cell := range row {
			clean[i] = cliutil.ScrubTerminal(cell)
		}
		fmt.Fprintln(tw, strings.Join(clean, "\t"))
	}
	return tw.Flush()
}

func intPtrString(p *int) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprintf("%d", *p)
}

func dashIfEmpty(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// validateProductFilters rejects a --category or --tag value no product
// carries, so a typo fails loudly instead of returning an empty radar.
func validateProductFilters(s *eolSnapshot, category, tag string) error {
	if category != "" {
		known := map[string]bool{}
		for _, p := range s.Products {
			known[strings.ToLower(p.Category)] = true
		}
		if !known[strings.ToLower(category)] {
			names := make([]string, 0, len(known))
			for k := range known {
				names = append(names, k)
			}
			sort.Strings(names)
			return usageErr(fmt.Errorf("unknown --category %q; known categories: %s", category, strings.Join(names, ", ")))
		}
	}
	if tag != "" {
		for _, p := range s.Products {
			if hasTag(p.Tags, tag) {
				return nil
			}
		}
		return usageErr(fmt.Errorf("unknown --tag %q; list tags with 'tags tags'", tag))
	}
	return nil
}
