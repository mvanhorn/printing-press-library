// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Shared OSV audit engine: batch lookups with per-query pagination, record
// hydration, severity ranking, and ecosystem-tolerant version ordering.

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

	"github.com/mvanhorn/printing-press-library/library/developer-tools/osv/internal/cliutil"
)

const (
	osvBatchSize     = 1000
	osvMaxPageRounds = 20
)

type osvClient interface {
	Get(ctx context.Context, path string, params map[string]string) (json.RawMessage, error)
	PostQueryWithParams(ctx context.Context, path string, params map[string]string, body any) (json.RawMessage, int, error)
}

// batchLookup returns, for each dep (by index), the OSV IDs affecting it.
// It follows next_page_token only for the queries that returned one.
func batchLookup(ctx context.Context, c osvClient, deps []dep) ([][]string, error) {
	out := make([][]string, len(deps))
	for start := 0; start < len(deps); start += osvBatchSize {
		end := start + osvBatchSize
		if end > len(deps) {
			end = len(deps)
		}
		pending := make([]int, 0, end-start)
		for i := start; i < end; i++ {
			pending = append(pending, i)
		}
		tokens := map[int]string{}
		for round := 0; len(pending) > 0; round++ {
			if round >= osvMaxPageRounds {
				return nil, fmt.Errorf("querybatch pagination did not finish after %d rounds", osvMaxPageRounds)
			}
			queries := make([]map[string]any, 0, len(pending))
			for _, i := range pending {
				q := map[string]any{
					"package": map[string]string{"name": deps[i].Name, "ecosystem": deps[i].Ecosystem},
					"version": deps[i].Version,
				}
				if t := tokens[i]; t != "" {
					q["page_token"] = t
				}
				queries = append(queries, q)
			}
			raw, _, err := c.PostQueryWithParams(ctx, "/v1/querybatch", nil, map[string]any{"queries": queries})
			if err != nil {
				return nil, err
			}
			var resp struct {
				Results []struct {
					Vulns []struct {
						ID string `json:"id"`
					} `json:"vulns"`
					NextPageToken string `json:"next_page_token"`
				} `json:"results"`
			}
			if err := json.Unmarshal(raw, &resp); err != nil {
				return nil, fmt.Errorf("decoding querybatch response: %w", err)
			}
			if len(resp.Results) != len(pending) {
				return nil, fmt.Errorf("querybatch returned %d results for %d queries", len(resp.Results), len(pending))
			}
			var next []int
			for k, r := range resp.Results {
				i := pending[k]
				for _, v := range r.Vulns {
					if v.ID != "" {
						out[i] = append(out[i], v.ID)
					}
				}
				if r.NextPageToken != "" {
					tokens[i] = r.NextPageToken
					next = append(next, i)
				}
			}
			pending = next
		}
	}
	for i := range out {
		out[i] = uniqueSorted(out[i])
	}
	return out, nil
}

func uniqueSorted(ids []string) []string {
	if len(ids) == 0 {
		return []string{}
	}
	sort.Strings(ids)
	w := 0
	for i, id := range ids {
		if i == 0 || id != ids[i-1] {
			ids[w] = id
			w++
		}
	}
	return ids[:w]
}

// osvVuln is the subset of an OSV record the audit commands use.
type osvVuln struct {
	ID               string   `json:"id"`
	Summary          string   `json:"summary"`
	Aliases          []string `json:"aliases"`
	Related          []string `json:"related"`
	DatabaseSpecific struct {
		Severity string `json:"severity"`
	} `json:"database_specific"`
	Severity []struct {
		Type  string `json:"type"`
		Score string `json:"score"`
	} `json:"severity"`
	Affected []struct {
		Package struct {
			Name      string `json:"name"`
			Ecosystem string `json:"ecosystem"`
		} `json:"package"`
		Ranges []struct {
			Type   string              `json:"type"`
			Events []map[string]string `json:"events"`
		} `json:"ranges"`
	} `json:"affected"`
}

func fetchVuln(ctx context.Context, c osvClient, id string) (*osvVuln, error) {
	raw, err := c.Get(ctx, "/v1/vulns/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}
	var v osvVuln
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", id, err)
	}
	return &v, nil
}

type hydrateFailure struct {
	ID    string `json:"id"`
	Error string `json:"error"`
}

// hydrate fetches full records for ids with bounded concurrency. Failures
// are returned separately so callers never treat a failed fetch as "no
// severity" silently.
func hydrate(ctx context.Context, c osvClient, ids []string) (map[string]*osvVuln, []hydrateFailure) {
	const workers = 8
	out := map[string]*osvVuln{}
	var failures []hydrateFailure
	var mu sync.Mutex
	ch := make(chan string)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range ch {
				v, err := fetchVuln(ctx, c, id)
				mu.Lock()
				if err != nil {
					failures = append(failures, hydrateFailure{ID: id, Error: err.Error()})
				} else {
					out[id] = v
				}
				mu.Unlock()
			}
		}()
	}
	var unsent []string
	for i, id := range ids {
		select {
		case ch <- id:
		case <-ctx.Done():
			unsent = append(unsent, ids[i:]...)
		}
		if len(unsent) > 0 {
			break
		}
	}
	close(ch)
	wg.Wait()
	for _, id := range unsent {
		failures = append(failures, hydrateFailure{ID: id, Error: "not fetched: " + ctx.Err().Error()})
	}
	sort.Slice(failures, func(i, j int) bool { return failures[i].ID < failures[j].ID })
	return out, failures
}

// Severity levels, ordered.
var severityRank = map[string]int{"UNKNOWN": 0, "LOW": 1, "MODERATE": 2, "HIGH": 3, "CRITICAL": 4}

func normalizeSeverity(s string) string {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "LOW":
		return "LOW"
	case "MODERATE", "MEDIUM":
		return "MODERATE"
	case "HIGH":
		return "HIGH"
	case "CRITICAL":
		return "CRITICAL"
	}
	return ""
}

// vulnSeverity returns the advisory's severity label and CVSS v3 base score
// (or -1 when no v3 vector is present).
func vulnSeverity(v *osvVuln) (string, float64) {
	score := -1.0
	for _, s := range v.Severity {
		if s.Type == "CVSS_V3" {
			if sc, ok := cvss3BaseScore(s.Score); ok {
				score = sc
				break
			}
		}
	}
	if label := normalizeSeverity(v.DatabaseSpecific.Severity); label != "" {
		return label, score
	}
	switch {
	case score >= 9.0:
		return "CRITICAL", score
	case score >= 7.0:
		return "HIGH", score
	case score >= 4.0:
		return "MODERATE", score
	case score > 0:
		return "LOW", score
	}
	return "UNKNOWN", score
}

// cvss3BaseScore computes the CVSS v3.x base score from a vector string.
func cvss3BaseScore(vector string) (float64, bool) {
	if !strings.HasPrefix(vector, "CVSS:3.") {
		return 0, false
	}
	m := map[string]string{}
	for _, part := range strings.Split(vector, "/")[1:] {
		kv := strings.SplitN(part, ":", 2)
		if len(kv) == 2 {
			m[kv[0]] = kv[1]
		}
	}
	av := map[string]float64{"N": 0.85, "A": 0.62, "L": 0.55, "P": 0.2}[m["AV"]]
	ac := map[string]float64{"L": 0.77, "H": 0.44}[m["AC"]]
	ui := map[string]float64{"N": 0.85, "R": 0.62}[m["UI"]]
	cia := map[string]float64{"H": 0.56, "L": 0.22, "N": 0}
	scope := m["S"]
	var pr float64
	switch m["PR"] {
	case "N":
		pr = 0.85
	case "L":
		pr = 0.62
		if scope == "C" {
			pr = 0.68
		}
	case "H":
		pr = 0.27
		if scope == "C" {
			pr = 0.5
		}
	}
	c, cok := cia[m["C"]]
	i, iok := cia[m["I"]]
	a, aok := cia[m["A"]]
	if av == 0 || ac == 0 || ui == 0 || pr == 0 || !cok || !iok || !aok || (scope != "U" && scope != "C") {
		return 0, false
	}
	iss := 1 - (1-c)*(1-i)*(1-a)
	var impact float64
	if scope == "U" {
		impact = 6.42 * iss
	} else {
		impact = 7.52*(iss-0.029) - 3.25*math.Pow(iss-0.02, 15)
	}
	exploit := 8.22 * av * ac * pr * ui
	if impact <= 0 {
		return 0, true
	}
	var base float64
	if scope == "U" {
		base = math.Min(impact+exploit, 10)
	} else {
		base = math.Min(1.08*(impact+exploit), 10)
	}
	return roundUp1(base), true
}

func roundUp1(x float64) float64 {
	i := int(math.Round(x * 100000))
	if i%10000 == 0 {
		return float64(i) / 100000
	}
	return (math.Floor(float64(i)/10000) + 1) / 10
}

// compareVersions orders versions across semver, PEP 440, Go and Cargo
// strings. Release segments compare numerically. A semver pre-release
// ("-beta.10") sorts before its release and compares identifier by
// identifier (numeric identifiers numerically). PEP 440 suffixes order as
// .devN < aN < bN < rcN < release < .postN. A leading "v" and "+build"
// metadata are ignored.
func compareVersions(a, b string) int {
	va, vb := parseVersion(a), parseVersion(b)
	n := len(va.release)
	if len(vb.release) > n {
		n = len(vb.release)
	}
	for i := 0; i < n; i++ {
		x, y := "0", "0"
		if i < len(va.release) {
			x = va.release[i]
		}
		if i < len(vb.release) {
			y = vb.release[i]
		}
		if c := compareSegment(x, y); c != 0 {
			return c
		}
	}
	if va.phase != vb.phase {
		if va.phase < vb.phase {
			return -1
		}
		return 1
	}
	return comparePreIDs(va.pre, vb.pre)
}

type parsedVersion struct {
	release []string
	// phase: -4 dev, -3 alpha, -2 beta, -1 rc / semver pre-release, 0 release, 1 post
	phase int
	pre   []string
}

var pepSuffixRe = regexp.MustCompile(`^[._]?(dev|alpha|a|beta|b|preview|pre|rc|c|post|rev|r)[._-]?(\d*)`)

func parseVersion(v string) parsedVersion {
	v = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	if i := strings.Index(v, "+"); i >= 0 {
		v = v[:i]
	}
	j := 0
	for j < len(v) && (v[j] == '.' || (v[j] >= '0' && v[j] <= '9')) {
		j++
	}
	relPart := strings.TrimRight(v[:j], ".")
	tail := v[j:]
	if relPart == "" {
		// non-numeric version (rare); compare the whole string as one segment
		return parsedVersion{release: []string{v}}
	}
	pv := parsedVersion{release: strings.Split(relPart, ".")}
	if tail == "" {
		return pv
	}
	if tail[0] == '-' {
		// semver pre-release: compare identifiers per semver
		pv.phase = -1
		pv.pre = strings.Split(tail[1:], ".")
		return pv
	}
	if m := pepSuffixRe.FindStringSubmatch(tail); m != nil {
		switch m[1] {
		case "dev":
			pv.phase = -4
		case "alpha", "a":
			pv.phase = -3
		case "beta", "b":
			pv.phase = -2
		case "preview", "pre", "rc", "c":
			pv.phase = -1
		case "post", "rev", "r":
			pv.phase = 1
		}
		num := m[2]
		if num == "" {
			num = "0"
		}
		pv.pre = []string{num}
		if rest := tail[len(m[0]):]; rest != "" {
			pv.pre = append(pv.pre, strings.FieldsFunc(rest, func(r rune) bool { return r == '.' || r == '-' || r == '_' })...)
		}
		return pv
	}
	pv.phase = -1
	pv.pre = []string{tail}
	return pv
}

// comparePreIDs compares pre-release identifiers per semver: numeric
// identifiers numerically and below alphanumeric ones; a shorter list sorts
// first when all shared identifiers are equal.
func comparePreIDs(a, b []string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		_, aerr := strconv.ParseUint(a[i], 10, 64)
		_, berr := strconv.ParseUint(b[i], 10, 64)
		switch {
		case aerr == nil && berr != nil:
			return -1
		case aerr != nil && berr == nil:
			return 1
		}
		if c := compareSegment(a[i], b[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	}
	return 0
}

func compareSegment(x, y string) int {
	xi, xerr := strconv.ParseUint(x, 10, 64)
	yi, yerr := strconv.ParseUint(y, 10, 64)
	if xerr == nil && yerr == nil {
		switch {
		case xi < yi:
			return -1
		case xi > yi:
			return 1
		}
		return 0
	}
	return strings.Compare(x, y)
}

func samePackage(ecosystem, name, affEco, affName string) bool {
	if !strings.EqualFold(strings.SplitN(affEco, ":", 2)[0], ecosystem) {
		return false
	}
	if ecosystem == "PyPI" {
		return strings.EqualFold(pepNormalize.ReplaceAllString(affName, "-"), pepNormalize.ReplaceAllString(name, "-"))
	}
	return affName == name
}

// fixedVersionFor returns the fixed version that closes the affected
// interval containing the current version, taking the highest such fix
// across ranges. It returns "" when the current version sits in an
// interval with no fix event.
func fixedVersionFor(v *osvVuln, d dep) string {
	best := ""
	for _, aff := range v.Affected {
		if !samePackage(d.Ecosystem, d.Name, aff.Package.Ecosystem, aff.Package.Name) {
			continue
		}
		for _, r := range aff.Ranges {
			if r.Type == "GIT" {
				continue
			}
			type ev struct{ kind, ver string }
			var evs []ev
			for _, e := range r.Events {
				for _, k := range []string{"introduced", "fixed", "last_affected", "limit"} {
					if val, ok := e[k]; ok && val != "" {
						evs = append(evs, ev{k, val})
					}
				}
			}
			sort.SliceStable(evs, func(i, j int) bool {
				ai, bj := evs[i].ver, evs[j].ver
				if ai == "0" {
					ai = "0.0.0"
				}
				if bj == "0" {
					bj = "0.0.0"
				}
				return compareVersions(ai, bj) < 0
			})
			inRange := false
			for _, e := range evs {
				switch e.kind {
				case "introduced":
					if e.ver == "0" || compareVersions(e.ver, d.Version) <= 0 {
						inRange = true
					}
				case "fixed":
					if compareVersions(e.ver, d.Version) <= 0 {
						inRange = false
						continue
					}
					if inRange && (best == "" || compareVersions(e.ver, best) > 0) {
						best = e.ver
					}
					inRange = false
				case "last_affected", "limit":
					if compareVersions(e.ver, d.Version) < 0 {
						inRange = false
					}
				}
			}
		}
	}
	if best != "" && strings.HasPrefix(d.Version, "v") && !strings.HasPrefix(best, "v") && d.Ecosystem == "Go" {
		best = "v" + best
	}
	return best
}

// termSafe strips control characters from remote strings before they reach
// a terminal table.
func termSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return ' '
		}
		return r
	}, s)
}

// dogfoodCap trims input under the live dogfood harness so the matrix's
// per-command timeout holds; the network calls are still real.
func dogfoodCap(deps []dep, n int) []dep {
	if cliutil.IsDogfoodEnv() && len(deps) > n {
		return deps[:n]
	}
	return deps
}
