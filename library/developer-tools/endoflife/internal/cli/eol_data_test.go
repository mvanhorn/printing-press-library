// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func sp(s string) *string { return &s }
func bp(b bool) *bool     { return &b }

func TestMatchCycle(t *testing.T) {
	p := &eolProduct{Name: "python", Releases: []eolRelease{{Name: "3.10"}, {Name: "3.1"}, {Name: "3.9"}}}
	cases := map[string]string{"3.9": "3.9", "3.9.18": "3.9", "v3.10.2": "3.10", "3.10": "3.10", "3.1.4": "3.1", "2.7": "", "": ""}
	for in, want := range cases {
		got := p.matchCycle(in)
		name := ""
		if got != nil {
			name = got.Name
		}
		if name != want {
			t.Errorf("matchCycle(%q) = %q, want %q", in, name, want)
		}
	}
}

func TestEOLStatus(t *testing.T) {
	today := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		r    eolRelease
		want string
		days *int
	}{
		{"ok", eolRelease{EolFrom: sp("2028-01-01")}, "ok", nil},
		{"warn", eolRelease{EolFrom: sp("2027-01-04")}, "warn", nil},
		{"eol", eolRelease{EolFrom: sp("2025-01-01")}, "eol", nil},
		{"extended", eolRelease{EolFrom: sp("2025-01-01"), EoesFrom: sp("2030-01-01")}, "extended", nil},
		{"bool-only eol", eolRelease{IsEol: bp(true)}, "eol", nil},
		{"no date", eolRelease{IsEol: bp(false)}, "ok", nil},
	}
	for _, c := range cases {
		got, _ := eolStatus(&c.r, today, 90)
		if got != c.want {
			t.Errorf("%s: status = %q, want %q", c.name, got, c.want)
		}
	}
	if _, d := eolStatus(&eolRelease{EolFrom: sp("2026-12-15")}, today, 90); d == nil || *d != 10 {
		t.Errorf("days_to_eol = %v, want 10", d)
	}
}

func TestSplitIdentifier(t *testing.T) {
	cases := []struct{ in, base, version, kind string }{
		{"pkg:npm/react@17.0.2", "pkg:npm/react", "17.0.2", "purl"},
		{"pkg:npm/%40angular/core@15.1.0?x=y", "pkg:npm/%40angular/core", "15.1.0", "purl"},
		{"pkg:github/nodejs/node", "pkg:github/nodejs/node", "", "purl"},
		{"cpe:2.3:a:nodejs:node.js:20.11.0:*:*:*:*:*:*:*", "cpe:2.3:a:nodejs:node.js", "20.11.0", "cpe"},
		{"cpe:2.3:a:nodejs:node.js:*", "cpe:2.3:a:nodejs:node.js", "", "cpe"},
		{"cpe:/o:almalinux:almalinux:9.2", "cpe:/o:almalinux:almalinux", "9.2", "cpe"},
		{"python", "python", "", ""},
	}
	for _, c := range cases {
		b, v, k := splitIdentifier(c.in)
		if b != c.base || v != c.version || k != c.kind {
			t.Errorf("splitIdentifier(%q) = (%q,%q,%q), want (%q,%q,%q)", c.in, b, v, k, c.base, c.version, c.kind)
		}
	}
}

func TestSplitProductVersionAndCompareTargets(t *testing.T) {
	for in, want := range map[string][2]string{"python@3.9": {"python", "3.9"}, "nodejs 20.11.0": {"nodejs", "20.11.0"}, "ruby": {"ruby", ""}} {
		p, v := splitProductVersion(in)
		if p != want[0] || v != want[1] {
			t.Errorf("splitProductVersion(%q) = %q,%q", in, p, v)
		}
	}
	got := compareTargets([]string{"postgresql", "13", "16"})
	if len(got) != 2 || got[0] != "postgresql@13" || got[1] != "postgresql@16" {
		t.Errorf("compareTargets bare form = %v", got)
	}
	got = compareTargets([]string{"python@3.12", "nodejs@22"})
	if len(got) != 2 || got[1] != "nodejs@22" {
		t.Errorf("compareTargets pair form = %v", got)
	}
}

func TestMatchCycleSuffixes(t *testing.T) {
	p := &eolProduct{Releases: []eolRelease{{Name: "1.1.1"}, {Name: "8"}, {Name: "3.1"}}}
	for in, want := range map[string]string{"1.1.1w": "1.1.1", "8u392-b08": "8", "3.1r8": "3.1", "3.10": ""} {
		got := p.matchCycle(in)
		name := ""
		if got != nil {
			name = got.Name
		}
		if name != want {
			t.Errorf("matchCycle(%q) = %q, want %q", in, name, want)
		}
	}
}

func TestExtendedSupportWithoutEndDate(t *testing.T) {
	today := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	r := eolRelease{IsEol: bp(true), EolFrom: sp("2025-04-30"), IsEoes: bp(false)}
	if got, _ := eolStatus(&r, today, 90); got != "extended" {
		t.Errorf("status = %q, want extended", got)
	}
	r = eolRelease{IsEol: bp(true), EolFrom: sp("2020-01-01"), IsEoes: bp(true), EoesFrom: sp("2024-01-01")}
	if got, _ := eolStatus(&r, today, 90); got != "eol" {
		t.Errorf("ended extended support: status = %q, want eol", got)
	}
}

func TestIdentifierKeys(t *testing.T) {
	has := func(keys []string, want string) bool {
		for _, k := range keys {
			if k == want {
				return true
			}
		}
		return false
	}
	a := identifierKeys("cpe:/a:nodejs:node.js")
	b := identifierKeys("cpe:2.3:a:nodejs:node.js")
	if !has(a, "cpe-key:a:nodejs:node.js") || !has(b, "cpe-key:a:nodejs:node.js") {
		t.Errorf("CPE 2.2/2.3 keys do not meet: %v %v", a, b)
	}
	q := identifierKeys("pkg:oci/caddy?repository_url=quay.io/repository/caddy")
	if !has(q, "pkg:oci/caddy") || !has(q, "pkg:oci/caddy?repository_url=quay.io/repository/caddy") {
		t.Errorf("qualified purl keys = %v", q)
	}
	if got := identifierWithoutVersion("pkg:oci/caddy@2.8.4?repository_url=quay.io/repository/caddy", "pkg:oci/caddy"); got != "pkg:oci/caddy?repository_url=quay.io/repository/caddy" {
		t.Errorf("identifierWithoutVersion = %q", got)
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"3.12.8", "3.12.7", 1, true},
		{"3.12.6", "3.12.7", -1, true},
		{"3.12", "3.12.0", 0, true},
		{"v20.11.0", "20.11.1", -1, true},
		{"3.12.10", "3.12.9", 1, true},
		{"1.1.1w", "1.1.1x", 0, false},
	}
	for _, c := range cases {
		got, ok := compareVersions(c.a, c.b)
		if got != c.want || ok != c.ok {
			t.Errorf("compareVersions(%q,%q) = %d,%v want %d,%v", c.a, c.b, got, ok, c.want, c.ok)
		}
	}
}

func TestUnwrapResultEnvelope(t *testing.T) {
	env := json.RawMessage(`{"schema_version":"1.2.0","total":2,"result":[{"name":"a"},{"name":"b"}]}`)
	if got := string(unwrapResultEnvelope(env)); got != `[{"name":"a"},{"name":"b"}]` {
		t.Fatalf("unwrap list: %s", got)
	}
	plain := json.RawMessage(`[{"name":"a"}]`)
	if string(unwrapResultEnvelope(plain)) != string(plain) {
		t.Fatal("non-envelope array must pass through")
	}
	noSchema := json.RawMessage(`{"result":[1]}`)
	if string(unwrapResultEnvelope(noSchema)) != string(noSchema) {
		t.Fatal("object without schema_version must pass through")
	}
}

func TestThresholdExitIsDetectedThroughCliError(t *testing.T) {
	err := error(&cliError{code: 1, err: &thresholdMet{reason: "1 of 1 pairs meet --fail-on eol"}})
	if !isThresholdExit(err) {
		t.Fatal("threshold exit not detected")
	}
	if ExitCode(err) != 1 {
		t.Fatalf("exit code %d", ExitCode(err))
	}
	if isThresholdExit(apiErr(fmt.Errorf("boom"))) {
		t.Fatal("api error treated as threshold exit")
	}
}

func TestEnvelopeFormatDataSelect(t *testing.T) {
	env := json.RawMessage(`{"schema_version":"1.2.0","total":2,"result":[{"name":"a","uri":"u1"},{"name":"b","uri":"u2"}]}`)

	got, f := envelopeFormatData(env, &rootFlags{csv: true, selectFields: "result.name"})
	if string(got) != `[{"name":"a"},{"name":"b"}]` || f.selectFields != "" {
		t.Fatalf("result.name: %s select=%q", got, f.selectFields)
	}

	orig := &rootFlags{csv: true, selectFields: "name"}
	got, f = envelopeFormatData(env, orig)
	if f != orig || f.selectFields != "name" {
		t.Fatal("row-level select must stay on the unwrapped rows")
	}
	var rows []map[string]any
	if json.Unmarshal(got, &rows) != nil || len(rows) != 2 {
		t.Fatalf("row-level select must see unwrapped rows: %s", got)
	}

	got, _ = envelopeFormatData(env, &rootFlags{plain: true, selectFields: "total"})
	if string(got) != `{"total":2}` {
		t.Fatalf("total: %s", got)
	}

	shared := &rootFlags{csv: true, selectFields: "result.name"}
	envelopeFormatData(env, shared)
	if shared.selectFields != "result.name" {
		t.Fatal("caller flags were mutated")
	}
}

func TestStackCheckCompactKeepsLatestMismatch(t *testing.T) {
	report := stackCheckReport{
		CheckedAt: "2026-12-05", WarnDays: 90, FailOn: "eol",
		Results: []stackCheckRow{
			{Input: "python@3.12.6", Product: "python", Cycle: "3.12", Version: "3.12.6", Status: "ok", Latest: "3.12.7", BehindLatest: true},
			{Input: "python@3.12.8", Product: "python", Cycle: "3.12", Version: "3.12.8", Status: "ok", Latest: "3.12.7"},
			{Input: "openssl@1.1.1w", Product: "openssl", Cycle: "1.1.1", Version: "1.1.1w", Status: "extended", Latest: "1.1.1x", LatestMismatch: true},
		},
		Summary: map[string]int{"ok": 2, "extended": 1},
	}
	var buf bytes.Buffer
	flags := &rootFlags{asJSON: true, compact: true, agent: true}
	if err := printJSONFilteredKeep(&buf, report, flags, stackCheckKeep...); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Count(out, `"latest_mismatch"`) != 1 || !strings.Contains(out, `"latest_mismatch": true`) && !strings.Contains(out, `"latest_mismatch":true`) {
		t.Fatalf("compact agent output lost latest_mismatch:\n%s", out)
	}
	if strings.Count(out, `"behind_latest"`) != 3 {
		t.Fatalf("expected behind_latest on every row:\n%s", out)
	}
}

func TestEnvelopeSelectSurvivesCompactInCSV(t *testing.T) {
	env := json.RawMessage(`{"schema_version":"1.2.0","total":2,"result":[{"name":"framework","uri":"https://endoflife.date/api/v1/tags/framework","extra":"x"},{"name":"os","uri":"https://endoflife.date/api/v1/tags/os","extra":"y"}]}`)
	for _, flags := range []*rootFlags{
		{csv: true, compact: true, selectFields: "result.name,result.uri"},
		{plain: true, compact: true, agent: true, selectFields: "result.name,result.uri"},
	} {
		data, f := envelopeFormatData(env, flags)
		var buf bytes.Buffer
		if err := printOutputWithFlagsMeta(&buf, data, f, map[string]any{"source": "live"}, map[string]bool{"generated_at": true}); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		if !strings.Contains(out, "https://endoflife.date/api/v1/tags/os") || !strings.Contains(out, "framework") {
			t.Fatalf("requested columns dropped (csv=%v plain=%v):\n%s", flags.csv, flags.plain, out)
		}
		if strings.Contains(out, "extra") || strings.Contains(out, "\"x\"") {
			t.Fatalf("unrequested column leaked:\n%s", out)
		}
		if !flags.compact {
			t.Fatal("caller flags were mutated")
		}
	}
}
