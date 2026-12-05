// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// fakeOSV serves querybatch from a package@version table and vulns from a
// record table.
type fakeOSV struct {
	affected map[string][]string // "name@version" -> advisory IDs
	records  map[string]string   // ID -> JSON record
}

func (f *fakeOSV) Get(_ context.Context, path string, _ map[string]string) (json.RawMessage, error) {
	id := strings.TrimPrefix(path, "/v1/vulns/")
	if r, ok := f.records[id]; ok {
		return json.RawMessage(r), nil
	}
	return nil, fmt.Errorf("not found: %s", id)
}

func (f *fakeOSV) PostQueryWithParams(_ context.Context, _ string, _ map[string]string, body any) (json.RawMessage, int, error) {
	raw, _ := json.Marshal(body)
	var req struct {
		Queries []struct {
			Package struct{ Name string } `json:"package"`
			Version string                `json:"version"`
		} `json:"queries"`
	}
	_ = json.Unmarshal(raw, &req)
	type vuln struct {
		ID string `json:"id"`
	}
	type result struct {
		Vulns []vuln `json:"vulns"`
	}
	resp := struct {
		Results []result `json:"results"`
	}{}
	for _, q := range req.Queries {
		var r result
		for _, id := range f.affected[q.Package.Name+"@"+q.Version] {
			r.Vulns = append(r.Vulns, vuln{ID: id})
		}
		resp.Results = append(resp.Results, r)
	}
	out, _ := json.Marshal(resp)
	return out, 200, nil
}

func rangeRecord(id, pkg string, aliases []string, events ...string) string {
	evs := []map[string]string{}
	for _, e := range events {
		k, v, _ := strings.Cut(e, "=")
		evs = append(evs, map[string]string{k: v})
	}
	rec := map[string]any{
		"id":      id,
		"aliases": aliases,
		"affected": []any{map[string]any{
			"package": map[string]string{"name": pkg, "ecosystem": "npm"},
			"ranges":  []any{map[string]any{"type": "SEMVER", "events": evs}},
		}},
	}
	b, _ := json.Marshal(rec)
	return string(b)
}

// Greptile #1: the first fix target can itself be vulnerable to an advisory
// that does not affect the current version.
func TestResolveSafeVersionFollowsNewAdvisories(t *testing.T) {
	ctx := context.Background()
	pkg := dep{Ecosystem: "npm", Name: "pkg"}
	f := &fakeOSV{
		affected: map[string][]string{"pkg@2.0.0": {"B"}},
		records: map[string]string{
			"B": rangeRecord("B", "pkg", nil, "introduced=2.0.0", "fixed=2.1.0"),
		},
	}
	got, err := resolveSafeVersion(ctx, f, pkg, "2.0.0")
	if err != nil || got.Status != safeFound || got.Version != "2.1.0" {
		t.Fatalf("resolveSafeVersion = %+v %v, want safe 2.1.0", got, err)
	}

	f.records["B"] = rangeRecord("B", "pkg", nil, "introduced=2.0.0")
	got, err = resolveSafeVersion(ctx, f, pkg, "2.0.0")
	if err != nil || got.Status != safeNoFix || got.Version != "" || len(got.Blocking) != 1 || got.Blocking[0] != "B" {
		t.Fatalf("unfixable target = %+v %v, want no_fix_available blocked by B", got, err)
	}

	clean := &fakeOSV{affected: map[string][]string{}, records: map[string]string{}}
	if got, _ := resolveSafeVersion(ctx, clean, pkg, "2.0.0"); got.Status != safeFound || got.Version != "2.0.0" {
		t.Fatalf("clean candidate = %+v, want safe 2.0.0", got)
	}
}

// Three different advisories each block the previous fix target; the search
// moves strictly upward and lands on the first clean version.
func TestResolveSafeVersionThreeRounds(t *testing.T) {
	f := &fakeOSV{
		affected: map[string][]string{
			"pkg@2.0.0": {"B", "B2"},
			"pkg@2.1.0": {"C"},
			"pkg@3.0.0": {"D"},
		},
		records: map[string]string{
			"B":  rangeRecord("B", "pkg", nil, "introduced=2.0.0", "fixed=2.0.5"),
			"B2": rangeRecord("B2", "pkg", nil, "introduced=1.0.0", "fixed=2.1.0"),
			"C":  rangeRecord("C", "pkg", nil, "introduced=2.1.0", "fixed=3.0.0"),
			"D":  rangeRecord("D", "pkg", nil, "introduced=3.0.0", "fixed=3.2.0"),
		},
	}
	got, err := resolveSafeVersion(context.Background(), f, dep{Ecosystem: "npm", Name: "pkg"}, "2.0.0")
	if err != nil || got.Status != safeFound || got.Version != "3.2.0" || got.Rounds != 4 {
		t.Fatalf("resolveSafeVersion = %+v %v, want safe 3.2.0 after 4 checks (max of B and B2 first)", got, err)
	}
}

// Hitting the round cap while still progressing is search_incomplete, never
// no_fix_available, and carries the last candidate and its blockers.
func TestResolveSafeVersionRoundCap(t *testing.T) {
	old := maxSafeVersionRounds
	maxSafeVersionRounds = 2
	defer func() { maxSafeVersionRounds = old }()
	f := &fakeOSV{
		affected: map[string][]string{"pkg@1.0.0": {"A"}, "pkg@2.0.0": {"B"}, "pkg@3.0.0": {"C"}},
		records: map[string]string{
			"A": rangeRecord("A", "pkg", nil, "introduced=1.0.0", "fixed=2.0.0"),
			"B": rangeRecord("B", "pkg", nil, "introduced=2.0.0", "fixed=3.0.0"),
			"C": rangeRecord("C", "pkg", nil, "introduced=3.0.0", "fixed=4.0.0"),
		},
	}
	got, err := resolveSafeVersion(context.Background(), f, dep{Ecosystem: "npm", Name: "pkg"}, "1.0.0")
	// Two checks: 1.0.0 (blocked by A) then 2.0.0 (blocked by B). The result
	// must pair the last checked version with its own blocker, not B with
	// the unchecked 3.0.0.
	if err != nil || got.Status != safeSearchIncomplete || got.Version != "" || got.Candidate != "2.0.0" || got.Next != "3.0.0" || len(got.Blocking) != 1 || got.Blocking[0] != "B" {
		t.Fatalf("capped search = %+v %v, want search_incomplete at 2.0.0 blocked by B, next 3.0.0", got, err)
	}
	maxSafeVersionRounds = 1
	got, _ = resolveSafeVersion(context.Background(), f, dep{Ecosystem: "npm", Name: "pkg"}, "1.0.0")
	if got.Candidate != "1.0.0" || len(got.Blocking) != 1 || got.Blocking[0] != "A" || got.Next != "2.0.0" {
		t.Fatalf("one-round cap = %+v, want 1.0.0 blocked by A, next 2.0.0", got)
	}
	maxSafeVersionRounds = 2
	got, _ = resolveSafeVersion(context.Background(), f, dep{Ecosystem: "npm", Name: "pkg"}, "1.0.0")
	var row fixRow
	applySafeSearch(&row, got)
	if row.MinimumSafe != "" || len(row.UnfixedBy) != 0 || row.SearchStatus != safeSearchIncomplete || row.LastChecked != "2.0.0" || row.StillBlocked[0] != "B" || row.NextToCheck != "3.0.0" || row.FullyFixable {
		t.Fatalf("fixes row for capped search = %+v; must not claim no fix or a safe version", row)
	}
}

// Greptile #2: a CVE that exists only as an alias of a GHSA record.
func TestExposureMatchesThroughAliases(t *testing.T) {
	match := map[string]string{"CVE-2021-23337": "CVE-2021-23337"}
	records := map[string]*osvVuln{
		"GHSA-35jh-r3h4-6jhm": {ID: "GHSA-35jh-r3h4-6jhm", Aliases: []string{"CVE-2021-23337"}},
		"GHSA-other":          {ID: "GHSA-other", Aliases: []string{"CVE-2020-0001"}},
	}
	got := exposureMatches([]string{"GHSA-35jh-r3h4-6jhm", "GHSA-other"}, match, records)
	if len(got) != 1 || got[0] != "GHSA-35jh-r3h4-6jhm" {
		t.Fatalf("exposureMatches = %v, want the GHSA aliasing the CVE", got)
	}
	if got := exposureMatches([]string{"cve-2021-23337"}, match, nil); len(got) != 1 {
		t.Fatalf("direct case-insensitive match missing: %v", got)
	}
}

// Greptile #3: query must not drop next_page_token, and --all follows it.
func TestQueryPagesKeepsAndFollowsToken(t *testing.T) {
	var seen []string
	post := func(b map[string]any) (json.RawMessage, error) {
		tok, _ := b["page_token"].(string)
		seen = append(seen, tok)
		if tok == "" {
			return json.RawMessage(`{"vulns":[{"id":"A"}],"next_page_token":"p2"}`), nil
		}
		return json.RawMessage(`{"vulns":[{"id":"B"}]}`), nil
	}
	data, next, err := queryPages(post, map[string]any{"version": "1"}, false)
	if err != nil || next != "p2" || string(data) != `[{"id":"A"}]` {
		t.Fatalf("first page = %s next=%q err=%v", data, next, err)
	}
	seen = nil
	data, next, err = queryPages(post, map[string]any{"version": "1"}, true)
	if err != nil || next != "" || string(data) != `[{"id":"A"},{"id":"B"}]` {
		t.Fatalf("all pages = %s next=%q err=%v", data, next, err)
	}
	if len(seen) != 2 || seen[1] != "p2" {
		t.Fatalf("page tokens sent = %v", seen)
	}
}

// Greptile #4: deep v1 lockfiles are walked fully; oversize ones fail loudly.
func TestParseNpmLockV1DeepAndCapped(t *testing.T) {
	const depth = 500
	inner := `{}`
	for i := depth - 1; i >= 0; i-- {
		inner = fmt.Sprintf(`{"d%d":{"version":"1.0.%d","dependencies":%s}}`, i, i, inner)
	}
	deps, err := parseNpmLock([]byte(`{"lockfileVersion":1,"dependencies":` + inner + `}`))
	if err != nil || len(deps) != depth {
		t.Fatalf("deep v1 lockfile: got %d deps, err %v; want %d", len(deps), err, depth)
	}

	var b strings.Builder
	b.WriteString(`{"lockfileVersion":1,"dependencies":{`)
	for i := 0; i <= maxLockfileDeps; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `"p%d":{"version":"1.0.0"}`, i)
	}
	b.WriteString(`}}`)
	if _, err := parseNpmLock([]byte(b.String())); err == nil {
		t.Fatal("oversize v1 lockfile parsed without error; want a loud failure")
	}
}

// Greptile #5: a gate with unrated advisories must not report pass.
func TestGateStatusMatchesExit(t *testing.T) {
	cases := []struct {
		failing, failures int
		want              string
	}{{0, 0, "pass"}, {0, 2, "incomplete"}, {1, 2, "fail"}, {3, 0, "fail"}}
	for _, c := range cases {
		if got := gateStatus(c.failing, c.failures); got != c.want {
			t.Errorf("gateStatus(%d,%d)=%q want %q", c.failing, c.failures, got, c.want)
		}
	}
}

// Greptile #6: PEP 440 ordering for PyPI, including epochs.
func TestPEP440Ordering(t *testing.T) {
	ordered := []string{
		"1.0.dev0", "1.0a1.dev1", "1.0a1", "1.0a2", "1.0b1", "1.0rc1.dev2", "1.0rc1",
		"1.0", "1.0.post1.dev1", "1.0.post1", "1.0.post2", "1.1.dev1", "1.1",
		"9.0", "1!1.0", "1!9.0", "1!10.0", "2!0.1",
	}
	for i := 0; i < len(ordered); i++ {
		for j := 0; j < len(ordered); j++ {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := compareEcoVersions("PyPI", ordered[i], ordered[j]); got != want {
				t.Errorf("PyPI %q vs %q = %d want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
	equal := [][2]string{{"1.0", "1.0.0"}, {"1.0-1", "1.0.post1"}, {"1.0alpha1", "1.0a1"}, {"1.0c1", "1.0rc1"}, {"0!1.0", "1.0"}, {"1.0+local", "1.0"}}
	for _, e := range equal {
		if got := compareEcoVersions("PyPI", e[0], e[1]); got != 0 {
			t.Errorf("PyPI %q vs %q = %d want 0", e[0], e[1], got)
		}
	}
	if compareVersions("1!10.0", "1!9.0") != 1 {
		t.Error("generic compare ignores epochs")
	}

	v := &osvVuln{}
	_ = json.Unmarshal([]byte(`{"affected":[{"package":{"name":"pkg","ecosystem":"PyPI"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"1!10.0"}]}]}]}`), v)
	if got := fixedVersionFor(v, dep{Ecosystem: "PyPI", Name: "pkg", Version: "1!9.0"}); got != "1!10.0" {
		t.Fatalf("fixedVersionFor epoch = %q, want 1!10.0", got)
	}
}
