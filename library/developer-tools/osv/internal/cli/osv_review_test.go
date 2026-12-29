// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/osv/internal/cliutil/testenv"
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
	deps, _, err := parseNpmLock([]byte(`{"lockfileVersion":1,"dependencies":` + inner + `}`))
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
	if _, _, err := parseNpmLock([]byte(b.String())); err == nil {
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

// Greptile #7: npm v1 (and v2/v3) alias entries like "npm:lodash@4.17.15" and
// scoped aliases "npm:@scope/pkg@1.2.3" must be unwrapped to their real
// package name and version so gate/scan do not silently skip them.
func TestParseNpmLockAliasesAndGate(t *testing.T) {
	v1JSON := `{
  "lockfileVersion": 1,
  "dependencies": {
    "old-lodash": {
      "version": "npm:lodash@4.17.15",
      "dependencies": {
        "my-babel": {
          "version": "npm:@babel/core@7.20.0"
        }
      }
    },
    "local-pkg": {
      "version": "file:../local-pkg"
    },
    "bad-alias": {
      "version": "npm:@scope/missing-version"
    }
  }
}`
	deps, skipped, err := parseNpmLock([]byte(v1JSON))
	if err != nil {
		t.Fatalf("parseNpmLock v1 error: %v", err)
	}
	sortDeps(deps)
	if len(deps) != 2 {
		t.Fatalf("got %d deps (%+v), want 2", len(deps), deps)
	}
	if deps[0].Name != "@babel/core" || deps[0].Version != "7.20.0" {
		t.Fatalf("scoped alias = %+v, want @babel/core@7.20.0", deps[0])
	}
	if deps[1].Name != "lodash" || deps[1].Version != "4.17.15" {
		t.Fatalf("unscoped alias = %+v, want lodash@4.17.15", deps[1])
	}
	if len(skipped) != 2 {
		t.Fatalf("got %d skipped (%+v), want 2", len(skipped), skipped)
	}

	// End-to-end: gate must query lodash@4.17.15 from an npm v1 alias and fail.
	testenv.Isolate(t)
	var queried []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/querybatch":
			var req struct {
				Queries []struct {
					Package struct {
						Name      string `json:"name"`
						Ecosystem string `json:"ecosystem"`
					} `json:"package"`
					Version string `json:"version"`
				} `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			results := make([]map[string]any, len(req.Queries))
			for i, q := range req.Queries {
				queried = append(queried, q.Package.Ecosystem+":"+q.Package.Name+"@"+q.Version)
				if q.Package.Name == "lodash" && q.Version == "4.17.15" {
					results[i] = map[string]any{"vulns": []map[string]string{{"id": "GHSA-alias-high"}}}
				} else {
					results[i] = map[string]any{}
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
		case "/v1/vulns/GHSA-alias-high":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":                "GHSA-alias-high",
				"database_specific": map[string]string{"severity": "HIGH"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("OSV_BASE_URL", srv.URL)

	lockPath := filepath.Join(t.TempDir(), "package-lock.json")
	if err := os.WriteFile(lockPath, []byte(v1JSON), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := RootCmd()
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"gate", lockPath, "--fail-on", "high", "--json"})
	err = cmd.Execute()
	if err == nil {
		t.Fatalf("gate unexpectedly passed on aliased vulnerable lodash; stdout=%s", out.String())
	}
	var payload map[string]any
	if uerr := json.Unmarshal(out.Bytes(), &payload); uerr != nil {
		t.Fatalf("invalid gate JSON: %v\n%s", uerr, out.String())
	}
	if payload["status"] != "fail" {
		t.Fatalf("gate status = %v, want fail", payload["status"])
	}
	foundLodash := false
	for _, q := range queried {
		if q == "npm:lodash@4.17.15" {
			foundLodash = true
		}
	}
	if !foundLodash {
		t.Fatalf("OSV querybatch did not query npm:lodash@4.17.15; got %v", queried)
	}
}

// Greptile #8: parseCargoLock must only assign crates.io identity when the
// Cargo.lock source is crates.io, reporting local, Git, and private-registry
// packages separately so private crates do not collide with public crates.
func TestParseCargoLockSourcesAndGate(t *testing.T) {
	cargoTOML := `
version = 3

[[package]]
name = "time"
version = "0.1.43"

[[package]]
name = "serde"
version = "1.0.197"
source = "registry+https://github.com/rust-lang/crates.io-index"

[[package]]
name = "sparse-crate"
version = "0.4.0"
source = "sparse+https://index.crates.io/"

[[package]]
name = "my-git-dep"
version = "0.2.0"
source = "git+https://github.com/example/repo?branch=main#0123456789abcdef"

[[package]]
name = "corp-crate"
version = "1.2.3"
source = "registry+https://crates.internal.example/index"
`
	deps, skipped, err := parseCargoLock([]byte(cargoTOML))
	if err != nil {
		t.Fatalf("parseCargoLock error: %v", err)
	}
	sortDeps(deps)
	if len(deps) != 2 {
		t.Fatalf("got %d crates.io deps (%+v), want 2", len(deps), deps)
	}
	if deps[0].Name != "serde" || deps[1].Name != "sparse-crate" {
		t.Fatalf("unexpected crates.io deps: %+v", deps)
	}
	if len(skipped) != 3 {
		t.Fatalf("got %d skipped (%+v), want 3 (local, git, private registry)", len(skipped), skipped)
	}
	byName := map[string]skippedDep{}
	for _, s := range skipped {
		byName[s.Name] = s
	}
	if _, ok := byName["time"]; !ok || byName["time"].DepSource != "" {
		t.Fatalf("local crate time not reported cleanly: %+v", byName["time"])
	}
	if s, ok := byName["my-git-dep"]; !ok || !strings.HasPrefix(s.DepSource, "git+") {
		t.Fatalf("git crate not reported cleanly: %+v", s)
	}
	if s, ok := byName["corp-crate"]; !ok || !strings.Contains(s.DepSource, "crates.internal.example") {
		t.Fatalf("private registry crate not reported cleanly: %+v", s)
	}

	// End-to-end: gate must NOT query the local "time@0.1.43" crate against
	// crates.io, so it passes and reports the skipped dependencies separately.
	testenv.Isolate(t)
	var queried []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/querybatch" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Queries []struct {
				Package struct {
					Name      string `json:"name"`
					Ecosystem string `json:"ecosystem"`
				} `json:"package"`
				Version string `json:"version"`
			} `json:"queries"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		results := make([]map[string]any, len(req.Queries))
		for i, q := range req.Queries {
			queried = append(queried, q.Package.Name+"@"+q.Version)
			if q.Package.Name == "time" {
				results[i] = map[string]any{"vulns": []map[string]string{{"id": "RUSTSEC-FAKE-TIME"}}}
			} else {
				results[i] = map[string]any{}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	}))
	defer srv.Close()
	t.Setenv("OSV_BASE_URL", srv.URL)

	lockPath := filepath.Join(t.TempDir(), "Cargo.lock")
	if err := os.WriteFile(lockPath, []byte(cargoTOML), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := RootCmd()
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"gate", lockPath, "--fail-on", "low", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("gate failed on local crate sharing crates.io name: %v\nstdout=%s\nstderr=%s", err, out.String(), errBuf.String())
	}
	for _, q := range queried {
		if strings.HasPrefix(q, "time@") || strings.HasPrefix(q, "my-git-dep@") || strings.HasPrefix(q, "corp-crate@") {
			t.Fatalf("non-crates.io package %q was sent to OSV", q)
		}
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if payload["status"] != "pass" {
		t.Fatalf("status = %v, want pass", payload["status"])
	}
	sk, ok := payload["skipped_dependencies"].([]any)
	if !ok || len(sk) != 3 {
		t.Fatalf("skipped_dependencies = %#v, want 3 entries", payload["skipped_dependencies"])
	}
}

// Greptile #9: fixes must report an incomplete result when an advisory fetch
// fails rather than treating missing details as no_fix_available.
func TestFixesFailedAdvisoryFetchReportsIncomplete(t *testing.T) {
	ctx := context.Background()
	f := &fakeOSV{
		affected: map[string][]string{
			"alpha@1.0.0": {"GHSA-FAIL"},
			"beta@1.0.0":  {"GHSA-OK", "GHSA-FAIL"},
			"gamma@1.0.0": {"GHSA-UNFIXED"},
		},
		records: map[string]string{
			"GHSA-OK":      rangeRecord("GHSA-OK", "beta", nil, "introduced=1.0.0", "fixed=1.2.0"),
			"GHSA-UNFIXED": rangeRecord("GHSA-UNFIXED", "gamma", nil, "introduced=1.0.0"),
		},
	}
	deps := []dep{
		{Ecosystem: "npm", Name: "alpha", Version: "1.0.0", Source: "lock"},
		{Ecosystem: "npm", Name: "beta", Version: "1.0.0", Source: "lock"},
		{Ecosystem: "npm", Name: "gamma", Version: "1.0.0", Source: "lock"},
	}
	res, err := runAudit(ctx, f, deps, true)
	if err != nil {
		t.Fatalf("runAudit error: %v", err)
	}
	if len(res.FetchFailures) != 1 || res.FetchFailures[0].ID != "GHSA-FAIL" {
		t.Fatalf("FetchFailures = %+v, want GHSA-FAIL", res.FetchFailures)
	}
	rows := map[string]fixRow{}
	for _, finding := range res.Findings {
		row, rerr := buildFixRow(ctx, f, finding)
		if rerr != nil {
			t.Fatalf("buildFixRow(%s) error: %v", finding.Name, rerr)
		}
		rows[finding.Name] = row
	}
	// alpha: only advisory failed to fetch -> incomplete, NOT no_fix_available.
	if a := rows["alpha"]; a.SearchStatus != safeDetailsIncomplete || len(a.UnfixedBy) != 0 || len(a.DetailsUnavailable) != 1 || a.DetailsUnavailable[0] != "GHSA-FAIL" || a.MinimumSafe != "" {
		t.Fatalf("alpha fixRow = %+v, want incomplete with details_unavailable=[GHSA-FAIL] and empty no_fix_available", a)
	}
	// beta: one fixed advisory + one failed fetch -> incomplete, never claims 1.2.0 is safe or unfixable.
	if b := rows["beta"]; b.SearchStatus != safeDetailsIncomplete || len(b.UnfixedBy) != 0 || len(b.DetailsUnavailable) != 1 || b.DetailsUnavailable[0] != "GHSA-FAIL" || b.MinimumSafe != "" || b.FullyFixable {
		t.Fatalf("beta fixRow = %+v, want incomplete with empty minimum_safe_version and empty no_fix_available", b)
	}
	// gamma: fetched cleanly with no fix -> still no_fix_available.
	if g := rows["gamma"]; g.SearchStatus != safeNoFix || len(g.UnfixedBy) != 1 || g.UnfixedBy[0] != "GHSA-UNFIXED" || len(g.DetailsUnavailable) != 0 {
		t.Fatalf("gamma fixRow = %+v, want no_fix_available=[GHSA-UNFIXED]", g)
	}

	// End-to-end CLI test including --agent compact mode so sparse warning
	// fields (details_unavailable, no_fix_available, search_status, note) are
	// preserved when multiple rows exist.
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/querybatch":
			var req struct {
				Queries []struct {
					Package struct{ Name string } `json:"package"`
					Version string                `json:"version"`
				} `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			results := make([]map[string]any, len(req.Queries))
			for i, q := range req.Queries {
				switch q.Package.Name + "@" + q.Version {
				case "alpha@1.0.0":
					results[i] = map[string]any{"vulns": []map[string]string{{"id": "GHSA-FAIL"}}}
				case "ok1@1.0.0":
					results[i] = map[string]any{"vulns": []map[string]string{{"id": "GHSA-OK1"}}}
				case "ok2@1.0.0":
					results[i] = map[string]any{"vulns": []map[string]string{{"id": "GHSA-OK2"}}}
				case "ok3@1.0.0":
					results[i] = map[string]any{"vulns": []map[string]string{{"id": "GHSA-OK3"}}}
				case "ok4@1.0.0":
					results[i] = map[string]any{"vulns": []map[string]string{{"id": "GHSA-OK4"}}}
				default:
					results[i] = map[string]any{}
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
		case "/v1/vulns/GHSA-FAIL":
			http.Error(w, "advisory missing", http.StatusNotFound)
		case "/v1/vulns/GHSA-OK1":
			_, _ = w.Write([]byte(rangeRecord("GHSA-OK1", "ok1", nil, "introduced=1.0.0", "fixed=1.1.0")))
		case "/v1/vulns/GHSA-OK2":
			_, _ = w.Write([]byte(rangeRecord("GHSA-OK2", "ok2", nil, "introduced=1.0.0", "fixed=1.1.0")))
		case "/v1/vulns/GHSA-OK3":
			_, _ = w.Write([]byte(rangeRecord("GHSA-OK3", "ok3", nil, "introduced=1.0.0", "fixed=1.1.0")))
		case "/v1/vulns/GHSA-OK4":
			_, _ = w.Write([]byte(rangeRecord("GHSA-OK4", "ok4", nil, "introduced=1.0.0", "fixed=1.1.0")))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("OSV_BASE_URL", srv.URL)

	cmd := RootCmd()
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"fixes", "pkg:npm/alpha@1.0.0,pkg:npm/ok1@1.0.0,pkg:npm/ok2@1.0.0,pkg:npm/ok3@1.0.0,pkg:npm/ok4@1.0.0", "--agent"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("fixes --agent error: %v\nstderr=%s", err, errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("invalid fixes --agent JSON: %v\n%s", err, out.String())
	}
	dataObj, _ := env["results"].(map[string]any)
	if dataObj == nil {
		dataObj, _ = env["data"].(map[string]any)
	}
	if dataObj == nil {
		dataObj = env
	}
	if dataObj["status"] != "incomplete" {
		t.Fatalf("fixes status = %v, want incomplete; raw=%s", dataObj["status"], out.String())
	}
	fixList, _ := dataObj["fixes"].([]any)
	var foundAlpha map[string]any
	for _, item := range fixList {
		m, _ := item.(map[string]any)
		if m["name"] == "alpha" {
			foundAlpha = m
		}
	}
	if foundAlpha == nil {
		t.Fatalf("alpha row missing from fixes --agent output: %s", out.String())
	}
	if foundAlpha["search_status"] != safeDetailsIncomplete {
		t.Fatalf("alpha search_status = %v, want %q", foundAlpha["search_status"], safeDetailsIncomplete)
	}
	if _, hasUnfixed := foundAlpha["no_fix_available"]; hasUnfixed {
		t.Fatalf("alpha unexpectedly reported no_fix_available on fetch failure: %+v", foundAlpha)
	}
	du, ok := foundAlpha["details_unavailable"].([]any)
	if !ok || len(du) != 1 || du[0] != "GHSA-FAIL" {
		t.Fatalf("alpha details_unavailable = %#v (stripped under --agent?), want [GHSA-FAIL]", foundAlpha["details_unavailable"])
	}
}

// Greptile #10: skipped_dependencies alongside findings/fixes must not
// collapse --csv, --plain, or --quiet output into a single envelope row.
func TestTabularFormatsIgnoreSkippedDependencies(t *testing.T) {
	testenv.Isolate(t)

	cargoTOML := `
version = 3

[[package]]
name = "my-local-app"
version = "0.1.0"

[[package]]
name = "git-helper"
version = "0.2.0"
source = "git+https://github.com/example/git-helper#deadbeef"

[[package]]
name = "regex"
version = "1.5.0"
source = "registry+https://github.com/rust-lang/crates.io-index"

[[package]]
name = "serde"
version = "1.0.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
`
	crateRecord := func(id, pkg, fixed, severity string, aliases ...string) map[string]any {
		return map[string]any{
			"id":                id,
			"aliases":           aliases,
			"database_specific": map[string]string{"severity": severity},
			"affected": []any{map[string]any{
				"package": map[string]string{"name": pkg, "ecosystem": "crates.io"},
				"ranges": []any{map[string]any{
					"type":   "SEMVER",
					"events": []any{map[string]string{"introduced": "0"}, map[string]string{"fixed": fixed}},
				}},
			}},
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/querybatch":
			var req struct {
				Queries []struct {
					Package struct{ Name string } `json:"package"`
					Version string                `json:"version"`
				} `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			results := make([]map[string]any, len(req.Queries))
			for i, q := range req.Queries {
				switch q.Package.Name + "@" + q.Version {
				case "regex@1.5.0":
					results[i] = map[string]any{"vulns": []map[string]string{{"id": "RUSTSEC-2022-0013"}}}
				case "serde@1.0.0":
					results[i] = map[string]any{"vulns": []map[string]string{{"id": "RUSTSEC-2023-0001"}}}
				default:
					results[i] = map[string]any{}
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
		case "/v1/vulns/RUSTSEC-2022-0013":
			_ = json.NewEncoder(w).Encode(crateRecord("RUSTSEC-2022-0013", "regex", "1.5.5", "HIGH", "CVE-2022-24713"))
		case "/v1/vulns/RUSTSEC-2023-0001":
			_ = json.NewEncoder(w).Encode(crateRecord("RUSTSEC-2023-0001", "serde", "1.0.197", "CRITICAL"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("OSV_BASE_URL", srv.URL)

	lockPath := filepath.Join(t.TempDir(), "Cargo.lock")
	if err := os.WriteFile(lockPath, []byte(cargoTOML), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) (string, string, error) {
		cmd := RootCmd()
		var out, errBuf bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		cmd.SetArgs(args)
		err := cmd.Execute()
		return out.String(), errBuf.String(), err
	}

	for _, subcmd := range []string{"scan", "fixes"} {
		// --csv: header + 2 per-package rows, no envelope fields like dependencies_scanned
		csvOut, errOut, err := run(subcmd, lockPath, "--csv")
		if err != nil {
			t.Fatalf("%s --csv error: %v\nstderr=%s", subcmd, err, errOut)
		}
		records, rerr := csv.NewReader(strings.NewReader(csvOut)).ReadAll()
		if rerr != nil {
			t.Fatalf("%s --csv invalid CSV: %v\n%s", subcmd, rerr, csvOut)
		}
		if len(records) != 3 {
			t.Fatalf("%s --csv rows = %d, want 3 (header + regex + serde):\n%s", subcmd, len(records), csvOut)
		}
		header := strings.Join(records[0], ",")
		if strings.Contains(header, "dependencies_scanned") || strings.Contains(header, "skipped_dependencies") {
			t.Fatalf("%s --csv collapsed into envelope header: %q", subcmd, header)
		}
		if !strings.Contains(csvOut, "regex") || !strings.Contains(csvOut, "serde") {
			t.Fatalf("%s --csv missing package rows:\n%s", subcmd, csvOut)
		}
		if !strings.Contains(errOut, "skipped 2 dependencies") {
			t.Fatalf("%s --csv missing skipped warning on stderr: %q", subcmd, errOut)
		}

		// --plain: TSV header + 2 per-package rows
		plainOut, _, err := run(subcmd, lockPath, "--plain")
		if err != nil {
			t.Fatalf("%s --plain error: %v", subcmd, err)
		}
		plainLines := strings.Split(strings.TrimSpace(plainOut), "\n")
		if len(plainLines) != 3 {
			t.Fatalf("%s --plain lines = %d, want 3:\n%s", subcmd, len(plainLines), plainOut)
		}
		if strings.Contains(plainLines[0], "dependencies_scanned") || strings.Contains(plainLines[0], "skipped_dependencies") {
			t.Fatalf("%s --plain collapsed into envelope header: %q", subcmd, plainLines[0])
		}

		// --quiet: exact vulnerable package names, one per line
		quietOut, _, err := run(subcmd, lockPath, "--quiet")
		if err != nil {
			t.Fatalf("%s --quiet error: %v", subcmd, err)
		}
		quietLines := strings.Split(strings.TrimSpace(quietOut), "\n")
		if len(quietLines) != 2 || quietLines[0] != "regex" || quietLines[1] != "serde" {
			t.Fatalf("%s --quiet lines = %q, want [regex serde]", subcmd, quietLines)
		}

		// --json: still carries full report including skipped_dependencies
		jsonOut, _, err := run(subcmd, lockPath, "--json")
		if err != nil {
			t.Fatalf("%s --json error: %v", subcmd, err)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(jsonOut), &payload); err != nil {
			t.Fatalf("%s --json invalid JSON: %v\n%s", subcmd, err, jsonOut)
		}
		sk, ok := payload["skipped_dependencies"].([]any)
		if !ok || len(sk) != 2 {
			t.Fatalf("%s --json skipped_dependencies = %#v, want 2 entries", subcmd, payload["skipped_dependencies"])
		}
	}

	// gate --csv / --quiet with both failing findings and skipped dependencies
	gateCSV, _, gateErr := run("gate", lockPath, "--fail-on", "high", "--csv")
	if gateErr == nil {
		t.Fatal("gate --csv unexpectedly passed")
	}
	gateRecords, rerr := csv.NewReader(strings.NewReader(gateCSV)).ReadAll()
	if rerr != nil || len(gateRecords) != 3 {
		t.Fatalf("gate --csv rows = %d (err=%v), want 3:\n%s", len(gateRecords), rerr, gateCSV)
	}
	if strings.Contains(strings.Join(gateRecords[0], ","), "dependencies_scanned") {
		t.Fatalf("gate --csv collapsed into envelope header: %v", gateRecords[0])
	}
	gateQuiet, _, _ := run("gate", lockPath, "--fail-on", "high", "--quiet")
	gateQuietLines := strings.Split(strings.TrimSpace(gateQuiet), "\n")
	if len(gateQuietLines) != 2 || gateQuietLines[0] != "RUSTSEC-2023-0001" || gateQuietLines[1] != "RUSTSEC-2022-0013" {
		t.Fatalf("gate --quiet lines = %q, want [RUSTSEC-2023-0001 RUSTSEC-2022-0013]", gateQuietLines)
	}

	// exposed --csv / --quiet with both a match and skipped dependencies
	expCSV, _, err := run("exposed", "CVE-2022-24713", lockPath, "--csv")
	if err != nil {
		t.Fatalf("exposed --csv error: %v", err)
	}
	expRecords, rerr := csv.NewReader(strings.NewReader(expCSV)).ReadAll()
	if rerr != nil || len(expRecords) != 2 {
		t.Fatalf("exposed --csv rows = %d (err=%v), want 2:\n%s", len(expRecords), rerr, expCSV)
	}
	if strings.Contains(strings.Join(expRecords[0], ","), "dependencies_scanned") {
		t.Fatalf("exposed --csv collapsed into envelope header: %v", expRecords[0])
	}
	expQuiet, _, err := run("exposed", "CVE-2022-24713", lockPath, "--quiet")
	if err != nil {
		t.Fatalf("exposed --quiet error: %v", err)
	}
	if strings.TrimSpace(expQuiet) != "regex" {
		t.Fatalf("exposed --quiet = %q, want \"regex\"", expQuiet)
	}
}

// A direct hit must not hide that another dependency's advisory could not be
// checked: the row formats drop fetch_failures, so stderr has to say it.
func TestExposedWarnsWhenAliasLookupFails(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/querybatch":
			var req struct {
				Queries []struct {
					Package struct{ Name string } `json:"package"`
				} `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			results := make([]map[string]any, len(req.Queries))
			for i, q := range req.Queries {
				id := "RUSTSEC-FAIL"
				if q.Package.Name == "regex" {
					id = "RUSTSEC-2022-0013"
				}
				results[i] = map[string]any{"vulns": []map[string]string{{"id": id}}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
		case "/v1/vulns/RUSTSEC-2022-0013":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "RUSTSEC-2022-0013"})
		default:
			http.Error(w, "bad request", http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	t.Setenv("OSV_BASE_URL", srv.URL)
	lockPath := filepath.Join(t.TempDir(), "Cargo.lock")
	lock := `
version = 3

[[package]]
name = "regex"
version = "1.5.0"
source = "registry+https://github.com/rust-lang/crates.io-index"

[[package]]
name = "serde"
version = "1.0.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
`
	if err := os.WriteFile(lockPath, []byte(lock), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"--csv", "--plain", "--quiet", "--json"} {
		cmd := RootCmd()
		var out, errBuf bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		cmd.SetArgs([]string{"exposed", "RUSTSEC-2022-0013", lockPath, format})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%s: %v\nstderr=%s", format, err, errBuf.String())
		}
		if !strings.Contains(out.String(), "regex") {
			t.Fatalf("%s lost the confirmed hit: %q", format, out.String())
		}
		if !strings.Contains(errBuf.String(), "could not fetch 1 advisory") {
			t.Fatalf("%s missing the failed lookup on stderr: %q", format, errBuf.String())
		}
	}
}
