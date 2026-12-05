// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the RubyGems novel commands.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/client"
)

type rgDependency struct {
	Name         string `json:"name"`
	Requirements string `json:"requirements"`
}

type rgDependencies struct {
	Runtime     []rgDependency `json:"runtime"`
	Development []rgDependency `json:"development"`
}

type rgGem struct {
	Name             string         `json:"name"`
	Version          string         `json:"version"`
	Downloads        int64          `json:"downloads"`
	VersionDownloads int64          `json:"version_downloads"`
	VersionCreatedAt string         `json:"version_created_at"`
	Licenses         []string       `json:"licenses"`
	Info             string         `json:"info"`
	SourceCodeURI    string         `json:"source_code_uri"`
	HomepageURI      string         `json:"homepage_uri"`
	Yanked           bool           `json:"yanked"`
	Dependencies     rgDependencies `json:"dependencies"`
}

type rgVersion struct {
	Number         string         `json:"number"`
	CreatedAt      string         `json:"created_at"`
	BuiltAt        string         `json:"built_at"`
	DownloadsCount int64          `json:"downloads_count"`
	Prerelease     bool           `json:"prerelease"`
	Platform       string         `json:"platform"`
	Licenses       []string       `json:"licenses"`
	RubyVersion    string         `json:"ruby_version"`
	Dependencies   rgDependencies `json:"dependencies"`
}

type rgOwner struct {
	ID     int64  `json:"id"`
	Handle string `json:"handle"`
	Role   string `json:"role"`
}

// rgGet fetches a RubyGems path through the generated (rate-limited) client
// and decodes it into out.
func rgGet(ctx context.Context, c *client.Client, path string, params map[string]string, out any) error {
	data, err := c.Get(ctx, path, params)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decoding %s: %w", path, err)
	}
	return nil
}

func rgEscape(s string) string { return url.PathEscape(s) }

func rgGemPath(gem string) string { return "/api/v1/gems/" + rgEscape(gem) + ".json" }

func rgVersionsPath(gem string) string { return "/api/v1/versions/" + rgEscape(gem) + ".json" }

// rgParseTime parses the RFC3339 timestamps RubyGems returns.
func rgParseTime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// rgDaysSince returns whole days between t and now, or -1 when t is unknown.
func rgDaysSince(s string, now time.Time) int {
	t, ok := rgParseTime(s)
	if !ok {
		return -1
	}
	return int(now.Sub(t).Hours() / 24)
}

// rgVersionParts splits a gem version into comparable segments. Numeric
// segments compare numerically; anything else compares as text.
func rgVersionParts(v string) []string {
	v = strings.TrimSpace(v)
	return strings.FieldsFunc(v, func(r rune) bool { return r == '.' || r == '-' })
}

// rgCanonicalSegments mirrors Gem::Version: digit and letter runs become
// separate segments ("beta10" -> "beta", "10") and trailing zero segments
// are dropped so "1.0" equals "1.0.0".
func rgCanonicalSegments(v string) []string {
	out := []string{}
	for _, part := range rgVersionParts(v) {
		start := 0
		for i := 1; i <= len(part); i++ {
			if i == len(part) || isDigit(part[i]) != isDigit(part[i-1]) {
				out = append(out, part[start:i])
				start = i
			}
		}
	}
	// Like Gem::Version#canonical_segments, trim trailing zeros from the
	// release part and from the prerelease part separately.
	split := len(out)
	for i, seg := range out {
		if !rgIsNumeric(seg) {
			split = i
			break
		}
	}
	release, pre := trimZeros(out[:split]), trimZeros(out[split:])
	return append(append([]string{}, release...), pre...)
}

func trimZeros(segs []string) []string {
	for len(segs) > 0 {
		if n, err := strconv.Atoi(segs[len(segs)-1]); err == nil && n == 0 {
			segs = segs[:len(segs)-1]
			continue
		}
		break
	}
	return segs
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// rgCompareVersions returns -1, 0 or 1 comparing a and b the way RubyGems
// orders versions closely enough for display: numeric segments numerically,
// and a release sorts after a prerelease with the same prefix.
func rgCompareVersions(a, b string) int {
	pa, pb := rgCanonicalSegments(a), rgCanonicalSegments(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		if i >= len(pa) {
			if rgIsNumeric(pb[i]) {
				return -1
			}
			return 1
		}
		if i >= len(pb) {
			if rgIsNumeric(pa[i]) {
				return 1
			}
			return -1
		}
		na, ea := strconv.Atoi(pa[i])
		nb, eb := strconv.Atoi(pb[i])
		switch {
		case ea == nil && eb == nil:
			if na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
		case ea == nil:
			return 1
		case eb == nil:
			return -1
		default:
			if c := strings.Compare(pa[i], pb[i]); c != 0 {
				return c
			}
		}
	}
	return 0
}

func rgIsNumeric(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}

// rgMajor returns the leading numeric segment of a version, or -1.
func rgMajor(v string) int {
	parts := rgVersionParts(v)
	if len(parts) == 0 {
		return -1
	}
	n, err := strconv.Atoi(parts[0])
	if err != nil {
		return -1
	}
	return n
}

// rgLatestRelease picks the newest non-prerelease version (falling back to
// the newest of any kind) from a versions list.
func rgLatestRelease(versions []rgVersion) (rgVersion, bool) {
	var best rgVersion
	found := false
	for _, v := range versions {
		if v.Prerelease {
			continue
		}
		if !found || rgCompareVersions(v.Number, best.Number) > 0 {
			best, found = v, true
		}
	}
	if found {
		return best, true
	}
	for _, v := range versions {
		if !found || rgCompareVersions(v.Number, best.Number) > 0 {
			best, found = v, true
		}
	}
	return best, found
}

// rgDistinctVersions collapses platform builds that share a version number.
func rgDistinctVersions(versions []rgVersion) []rgVersion {
	seen := map[string]bool{}
	out := make([]rgVersion, 0, len(versions))
	for _, v := range versions {
		if seen[v.Number] {
			continue
		}
		seen[v.Number] = true
		out = append(out, v)
	}
	return out
}

// rgReleasedAt returns when a version was really released. Gems imported
// into RubyGems.org in 2009 carry the import time as created_at, so an
// earlier built_at wins. built_at 1980-01-02 is the reproducible-build
// placeholder and is ignored.
func rgReleasedAt(v rgVersion) (time.Time, bool) {
	t, ok := rgParseTime(v.CreatedAt)
	if b, bok := rgParseTime(v.BuiltAt); bok && b.Year() > 1980 && (!ok || b.Before(t)) {
		return b, true
	}
	return t, ok
}

// rgMedianGapDays returns the median number of days between successive
// new-highest releases (backports to older branches are ignored), or -1 when
// fewer than two such releases have dates.
func rgMedianGapDays(versions []rgVersion) float64 {
	type rel struct {
		number string
		at     time.Time
	}
	rels := []rel{}
	for _, v := range rgDistinctVersions(versions) {
		if v.Prerelease {
			continue
		}
		if t, ok := rgReleasedAt(v); ok {
			rels = append(rels, rel{v.Number, t})
		}
	}
	sort.Slice(rels, func(i, j int) bool { return rels[i].at.Before(rels[j].at) })
	times := make([]time.Time, 0, len(rels))
	highest := ""
	for _, r := range rels {
		if highest == "" || rgCompareVersions(r.number, highest) > 0 {
			highest = r.number
			times = append(times, r.at)
		}
	}
	if len(times) < 2 {
		return -1
	}
	gaps := make([]float64, 0, len(times)-1)
	for i := 1; i < len(times); i++ {
		gaps = append(gaps, times[i].Sub(times[i-1]).Hours()/24)
	}
	sort.Float64s(gaps)
	mid := len(gaps) / 2
	if len(gaps)%2 == 1 {
		return roundTo(gaps[mid], 1)
	}
	return roundTo((gaps[mid-1]+gaps[mid])/2, 1)
}

func roundTo(f float64, places int) float64 {
	p := 1.0
	for i := 0; i < places; i++ {
		p *= 10
	}
	if f < 0 {
		return -float64(int64(-f*p+0.5)) / p
	}
	return float64(int64(f*p+0.5)) / p
}

type rgFetchFailure struct {
	Target string `json:"target"`
	Error  string `json:"error"`
}

// rgContents fetches a v2 contents listing. RubyGems returns an object keyed by
// file path (values are checksums); older deployments returned a plain array.
func rgContents(ctx context.Context, c *client.Client, path string) ([]string, error) {
	data, err := c.Get(ctx, path, nil)
	if err != nil {
		return nil, err
	}
	return decodeContents(data)
}

func decodeContents(data json.RawMessage) ([]string, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err == nil {
		files := make([]string, 0, len(obj))
		for k := range obj {
			files = append(files, k)
		}
		sort.Strings(files)
		return files, nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("decoding contents listing: %w", err)
	}
	return list, nil
}

// rgContextCancelErr returns the cancellation/deadline error when ctx or err
// indicates the work was stopped by context cancellation or timeout.
func rgContextCancelErr(ctx context.Context, err error) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// tagGemNameOnVersions injects "name": gem into a copy of each object in a
// /api/v1/versions/{gem}.json response before writeThroughCache upserts it.
// RubyGems' per-gem versions endpoint omits "name", whereas the store keys
// versions by "name+number" (matching timeframe_versions).
func tagGemNameOnVersions(gem string) func(json.RawMessage) json.RawMessage {
	gem = strings.TrimSpace(gem)
	return func(data json.RawMessage) json.RawMessage {
		if gem == "" {
			return data
		}
		var items []map[string]any
		if err := json.Unmarshal(data, &items); err != nil || len(items) == 0 {
			return data
		}
		for _, item := range items {
			if item == nil {
				continue
			}
			if name, _ := item["name"].(string); strings.TrimSpace(name) == "" {
				item["name"] = gem
			}
		}
		enriched, err := json.Marshal(items)
		if err != nil {
			return data
		}
		return enriched
	}
}

// sortVersionsNewestFirst orders a locally read versions array newest-first to
// match RubyGems' /api/v1/versions/{gem}.json ordering.
func sortVersionsNewestFirst(data json.RawMessage) json.RawMessage {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil || len(rawItems) < 2 {
		return data
	}
	type entry struct {
		raw      json.RawMessage
		at       time.Time
		hasAt    bool
		number   string
		platform string
		sha      string
	}
	entries := make([]entry, len(rawItems))
	for i, raw := range rawItems {
		var meta struct {
			Number    string `json:"number"`
			CreatedAt string `json:"created_at"`
			Platform  string `json:"platform"`
			SHA       string `json:"sha"`
		}
		_ = json.Unmarshal(raw, &meta)
		t, ok := rgParseTime(meta.CreatedAt)
		entries[i] = entry{raw: raw, at: t, hasAt: ok, number: meta.Number, platform: meta.Platform, sha: meta.SHA}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].hasAt != entries[j].hasAt {
			return entries[i].hasAt
		}
		if entries[i].hasAt && !entries[i].at.Equal(entries[j].at) {
			return entries[i].at.After(entries[j].at)
		}
		if cmp := rgCompareVersions(entries[i].number, entries[j].number); cmp != 0 {
			return cmp > 0
		}
		if entries[i].platform != entries[j].platform {
			if entries[i].platform == "ruby" {
				return true
			}
			if entries[j].platform == "ruby" {
				return false
			}
			return entries[i].platform < entries[j].platform
		}
		return entries[i].sha < entries[j].sha
	})
	ordered := make([]json.RawMessage, len(entries))
	for i, e := range entries {
		ordered[i] = e.raw
	}
	out, err := json.Marshal(ordered)
	if err != nil {
		return data
	}
	return out
}
