// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"strings"
	"testing"
)

func fixtureCatalog() *brewCatalog {
	cat := &brewCatalog{Formulae: map[string]*brewFormula{}, Casks: map[string]*brewCask{}, formulaKeys: map[string]string{}, caskKeys: map[string]string{}}
	add := func(f *brewFormula) { cat.Formulae[f.Name] = f }
	add(&brewFormula{Name: "openssl@3", Aliases: []string{"openssl"}})
	add(&brewFormula{Name: "curl", Dependencies: []string{"openssl@3"}})
	add(&brewFormula{Name: "git", Dependencies: []string{"curl"}, BuildDependencies: []string{"asciidoc"}})
	add(&brewFormula{Name: "asciidoc"})
	add(&brewFormula{Name: "python@3.13", Aliases: []string{"python"}, Dependencies: []string{"openssl@3"}})
	add(&brewFormula{Name: "python@3.9", Disabled: true, DisableDate: "2026-10-15", DisableReason: "unsupported", DisableReplacementFormula: "python@3.13"})
	add(&brewFormula{Name: "python@3.10", Deprecated: true, DeprecationDate: "2026-10-01"})
	add(&brewFormula{Name: "the_silver_searcher", Oldnames: []string{"ag-old"}, ConflictsWith: []string{"ripgrep"}})
	add(&brewFormula{Name: "ripgrep"})
	cat.Casks["firefox"] = &brewCask{Token: "firefox", OldTokens: []string{"firefox-old"}}
	cat.Casks["old-app"] = &brewCask{Token: "old-app", Deprecated: true, DeprecationDate: "2026-01-01", DeprecationReplacementCask: "new-app"}
	for name, f := range cat.Formulae {
		for _, k := range append(append([]string{}, f.Aliases...), f.Oldnames...) {
			cat.formulaKeys[k] = name
		}
	}
	cat.caskKeys["firefox-old"] = "firefox"
	return cat
}

func TestParseBrewCount(t *testing.T) {
	cases := []struct {
		in   any
		want int
	}{{"526,704", 526704}, {"39", 39}, {float64(12), 12}, {"bad", 0}, {nil, 0}}
	for _, c := range cases {
		if got := parseBrewCount(c.in); got != c.want {
			t.Errorf("parseBrewCount(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseBrewfile(t *testing.T) {
	src := "tap \"homebrew/bundle\"\nbrew \"wget\"\nbrew 'homebrew/core/jq', args: []\ncask \"firefox\"\nbrew \"someone/tap/tool\"\nmas \"Xcode\", id: 1\n# brew \"commented\"\n"
	entries, skipped, err := parseBrewfile(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []auditEntry{{"formula", "wget"}, {"formula", "jq"}, {"cask", "firefox"}}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v, want %+v", entries, want)
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, entries[i], want[i])
		}
	}
	if len(skipped) != 1 || skipped[0] != "someone/tap/tool" {
		t.Errorf("skipped = %v", skipped)
	}
}

func TestRunAudit(t *testing.T) {
	cat := fixtureCatalog()
	entries := []auditEntry{
		{"auto", "python"}, {"formula", "python@3.9"}, {"auto", "ag-old"}, {"formula", "ripgrep"},
		{"auto", "nope"}, {"cask", "firefox-old"}, {"cask", "old-app"}, {"formula", "curl"},
	}
	findings := map[string]brewSecurityFinding{"curl": {Formula: "curl", Open: 3, High: 1}}
	rep := runAudit(cat, entries, findings)
	by := map[string]auditResult{}
	for _, r := range rep.Results {
		by[r.Input] = r
	}
	if r := by["python"]; r.Status != "ok" || r.Note != "alias of python@3.13" {
		t.Errorf("python = %+v", r)
	}
	if r := by["python@3.9"]; r.Status != "problem" || r.Replacement != "python@3.13" {
		t.Errorf("python@3.9 = %+v", r)
	}
	if r := by["ag-old"]; r.Current != "the_silver_searcher" || r.Status != "problem" || len(r.ConflictsIn) != 1 {
		t.Errorf("ag-old = %+v", r)
	}
	if r := by["nope"]; r.Status != "unknown" {
		t.Errorf("nope = %+v", r)
	}
	if r := by["firefox-old"]; r.Current != "firefox" || r.Status != "problem" {
		t.Errorf("firefox-old = %+v", r)
	}
	if r := by["old-app"]; r.Replacement != "new-app" {
		t.Errorf("old-app = %+v", r)
	}
	if r := by["curl"]; r.OpenFindings != 3 || r.Status != "problem" {
		t.Errorf("curl = %+v", r)
	}
	if rep.Checked != 8 || rep.Problems != 6 {
		t.Errorf("checked=%d problems=%d", rep.Checked, rep.Problems)
	}
}

func TestDepsAndDependents(t *testing.T) {
	cat := fixtureCatalog()
	deps := cat.transitiveDeps("git", false)
	if len(deps) != 2 || deps[0].Name != "curl" || deps[1].Name != "openssl@3" || deps[1].Depth != 2 {
		t.Errorf("deps = %+v", deps)
	}
	if got := cat.transitiveDeps("git", true); len(got) != 3 {
		t.Errorf("deps with build = %+v", got)
	}
	direct := cat.transitiveDependents("openssl@3", false, false)
	if len(direct) != 2 {
		t.Errorf("direct dependents = %+v", direct)
	}
	all := cat.transitiveDependents("openssl@3", false, true)
	if len(all) != 3 {
		t.Errorf("all dependents = %+v", all)
	}
	rep := buildImpact(cat, "openssl@3", false, map[string]int{"git": 100, "curl": 50, "python@3.13": 10, "openssl@3": 7})
	if rep.DirectDependents != 2 || rep.TransitiveDependents != 3 || countValue(rep.TotalInstalls30d) != 160 || rep.Dependents[0].Name != "git" || countValue(rep.OwnInstalls30d) != 7 {
		t.Errorf("impact = %+v", rep)
	}
}

func TestVersionFamily(t *testing.T) {
	rows := versionFamily(fixtureCatalog(), "python@3.13", map[string]int{"python@3.13": 5}, nil)
	names := []string{}
	for _, r := range rows {
		names = append(names, r.Name)
	}
	if strings.Join(names, ",") != "python@3.13,python@3.10,python@3.9" {
		t.Errorf("family order = %v", names)
	}
	if countValue(rows[0].Installs30d) != 5 || rows[0].Installs365d != nil {
		t.Errorf("installs not joined: %+v", rows[0])
	}
}

func TestCollectDeprecated(t *testing.T) {
	cat := fixtureCatalog()
	rows := collectDeprecated(cat, "all", false, false, "", map[string]int{"python@3.10": 9}, nil)
	sortDeprecated(rows, "installs")
	if len(rows) != 3 || rows[0].Name != "python@3.10" {
		t.Errorf("rows = %+v", rows)
	}
	if got := collectDeprecated(cat, "formula", true, false, "", nil, nil); len(got) != 1 || got[0].Name != "python@3.9" {
		t.Errorf("disabled only = %+v", got)
	}
	if got := collectDeprecated(cat, "all", false, true, "", nil, nil); len(got) != 2 {
		t.Errorf("with replacement = %+v", got)
	}
	if got := collectDeprecated(cat, "all", false, false, "2026-09-01", nil, nil); len(got) != 2 {
		t.Errorf("since cutoff = %+v", got)
	}
}

func TestRankBuildFailuresAndTrending(t *testing.T) {
	bf := rankBuildFailures(map[string]int{"a": 10, "b": 5, "c": 1}, map[string]int{"a": 1000, "b": 20, "c": 5}, 10)
	if len(bf) != 2 || bf[0].Formula != "b" || bf[0].Rate != 0.25 {
		t.Errorf("build failures = %+v", bf)
	}
	tr := rankTrending(map[string]int{"up": 300, "down": 100, "tiny": 1}, map[string]int{"up": 365, "down": 3650, "tiny": 1}, "formula", 30, 365, 50, false)
	if len(tr) != 2 || tr[0].Name != "up" || tr[0].Momentum != 10 {
		t.Errorf("trending = %+v", tr)
	}
	fall := rankTrending(map[string]int{"up": 300, "down": 100}, map[string]int{"up": 365, "down": 3650}, "formula", 30, 365, 50, true)
	if fall[0].Name != "down" {
		t.Errorf("falling = %+v", fall)
	}
}

func TestParseDayDuration(t *testing.T) {
	for _, ok := range []string{"30d", "2w", "12h"} {
		if _, err := parseDayDuration(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "d", "-3d", "5y"} {
		if _, err := parseDayDuration(bad); err == nil {
			t.Errorf("%s: want error", bad)
		}
	}
}

func TestValidBrewName(t *testing.T) {
	for _, ok := range []string{"wget", "openssl@3", "python@3.13", "visual-studio-code", "c++utilities", "the_silver_searcher"} {
		if !validBrewName(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "../cask/firefox", "wget?x", "a/b", "-flag", "x..y"} {
		if validBrewName(bad) {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestIsBrewNotFound(t *testing.T) {
	if isBrewNotFound(errString("GET /formula/x404.json: connection reset")) {
		t.Error("plain 404 substring must not count as not found")
	}
	if !isBrewNotFound(errString("HTTP 404: not found")) {
		t.Error("HTTP 404 should count as not found")
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestVersionFamilyStableOrder(t *testing.T) {
	cat := fixtureCatalog()
	cat.Formulae["python@beta"] = &brewFormula{Name: "python@beta"}
	cat.Formulae["python@alpha"] = &brewFormula{Name: "python@alpha"}
	first := versionFamily(cat, "python", nil, nil)
	for i := 0; i < 20; i++ {
		again := versionFamily(cat, "python", nil, nil)
		for j := range first {
			if first[j].Name != again[j].Name {
				t.Fatalf("unstable order: %v vs %v", first[j].Name, again[j].Name)
			}
		}
	}
}
