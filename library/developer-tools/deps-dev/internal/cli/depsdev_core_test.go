// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2.12.2", "2.15.0", -1},
		{"2.25.4", "2.17.1", 1},
		{"1.0.0", "1.0.0", 0},
		{"v1.10.0", "v1.9.9", 1},
		{"1.0", "1.0.1", -1},
		{"4.17.21", "4.17.15", 1},
		{"2.0.0", "2.0.0-rc.1", 1},
		{"2.0.0-beta", "2.0.0", -1},
		{"5.0.0-beta.1", "5.0.0", -1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestIsPrerelease(t *testing.T) {
	cases := []struct {
		system, v string
		want      bool
	}{
		{"npm", "18.2.0", false},
		{"npm", "19.0.0-rc.1", true},
		{"npm", "0.0.0-experimental-43bcbf80-20260603", true},
		{"pypi", "2.0.0a1", true},
		{"pypi", "2.0.0.a1", true},
		{"pypi", "2.0.0-b2", true},
		{"pypi", "2.0.0A1", true},
		{"pypi", "2.0.0a", true},
		{"pypi", "2.0.0.post1.dev1", true},
		{"pypi", "2.0.0.post1", false},
		{"pypi", "2.31.0", false},
		{"maven", "3.0.0-beta3", true},
		{"maven", "6.0.0-M1", true},
		{"maven", "6.0.0.M1", true},
		{"maven", "6.0.0-CR1", true},
		{"maven", "6.0.0.CR1", true},
		{"maven", "6.0.0-RC1", true},
		{"maven", "6.0.0-a1", true},
		{"maven", "6.0.0-b2", true},
		{"maven", "6.0.0-SNAPSHOT", true},
		{"maven", "6.0.0-EA1", true},
		{"maven", "2.25.4", false},
		{"maven", "6.0.0.Final", false},
		{"maven", "6.0.0-GA", false},
		{"maven", "6.0.0-RELEASE", false},
		{"maven", "1.0-sp1", false},
		{"maven", "31.1-jre", false},
		{"maven", "1.0.0-archive", false},
		{"cargo", "1.0.0-alpha.2", true},
		{"rubygems", "7.0.0.rc1", true},
		{"rubygems", "7.0.0", false},
	}
	for _, c := range cases {
		if got := isPrerelease(c.system, c.v); got != c.want {
			t.Errorf("isPrerelease(%q,%q)=%v want %v", c.system, c.v, got, c.want)
		}
	}
}

func TestMajorOf(t *testing.T) {
	for in, want := range map[string]string{"2.14.1": "2", "v1.8.0": "1", "10": "10", "abc": ""} {
		if got := majorOf(in); got != want {
			t.Errorf("majorOf(%q)=%q want %q", in, got, want)
		}
	}
}

func TestSplitNameVersion(t *testing.T) {
	cases := []struct{ in, name, ver string }{
		{"express", "express", ""},
		{"lodash@4.17.20", "lodash", "4.17.20"},
		{"@types/node", "@types/node", ""},
		{"@types/node@20.0.0", "@types/node", "20.0.0"},
	}
	for _, c := range cases {
		n, v := splitNameVersion(c.in)
		if n != c.name || v != c.ver {
			t.Errorf("splitNameVersion(%q)=(%q,%q) want (%q,%q)", c.in, n, v, c.name, c.ver)
		}
	}
}

func TestNormSystem(t *testing.T) {
	if s, err := normSystem("NPM"); err != nil || s != "npm" {
		t.Fatalf("normSystem(NPM)=%q,%v", s, err)
	}
	if _, err := normSystem("cocoapods"); err == nil {
		t.Fatal("normSystem(cocoapods) should fail")
	}
	if err := requireGraphSystem("go"); err == nil {
		t.Fatal("go has no resolved graphs; requireGraphSystem should fail")
	}
}

func TestLicenseFamily(t *testing.T) {
	cases := map[string]string{
		"MIT":                       "permissive",
		"Apache-2.0":                "permissive",
		"BSD-3-Clause":              "permissive",
		"0BSD":                      "permissive",
		"GPL-3.0-only":              "copyleft",
		"AGPL-3.0":                  "copyleft",
		"MIT OR GPL-2.0":            "copyleft",
		"":                          "unknown",
		"non-standard":              "unknown",
		"BSD-3-Clause AND LGPL-2.1": "weak-copyleft",
		"MPL-2.0":                   "weak-copyleft",
		"MS-RL":                     "weak-copyleft",
		// Regressions: these used to fall through to "permissive".
		"BUSL-1.1":                       "source-available",
		"SSPL-1.0":                       "source-available",
		"Elastic-2.0":                    "source-available",
		"CC-BY-NC-4.0":                   "source-available",
		"CC-BY-NC-SA-4.0":                "source-available",
		"Commons-Clause":                 "source-available",
		"LicenseRef-Proprietary":         "unknown",
		"SomeNewLicense-1.0":             "unknown",
		"MIT AND LicenseRef-x":           "unknown",
		"Apache-2.0 WITH LLVM-exception": "permissive",
	}
	for in, want := range cases {
		if got := licenseFamily(in); got != want {
			t.Errorf("licenseFamily(%q)=%q want %q", in, got, want)
		}
	}
}

func TestCompareVersionsFor(t *testing.T) {
	cases := []struct {
		system, a, b string
		want         int
	}{
		// PEP 440: post-releases outrank the release, dev releases sort first.
		{"pypi", "1.0.post1", "1.0", 1},
		{"pypi", "1.0", "1.0.post1", -1},
		{"pypi", "1.0.dev1", "1.0a1", -1},
		{"pypi", "1.0a1", "1.0b2", -1},
		{"pypi", "1.0rc1", "1.0", -1},
		{"pypi", "2.31.0", "2.4.0", 1},
		{"pypi", "1.0.post1", "1.0.1", -1},
		// Epochs compare first (regression: "1.1" used to beat "1!1.0").
		{"pypi", "1!1.0", "1.1", 1},
		{"pypi", "1.1", "1!1.0", -1},
		{"pypi", "1!1.0", "1!0.9", 1},
		{"pypi", "0!1.0", "1.0", 0},
		{"pypi", "2!0.1", "1!99.0", 1},
		// Implicit zero padding.
		{"pypi", "1.0", "1.0.0", 0},
		{"pypi", "1.0.0.0", "1", 0},
		// Local version labels sort after the public version.
		{"pypi", "1.0+local", "1.0", 1},
		{"pypi", "1.0+abc.2", "1.0+abc.10", -1},
		{"pypi", "1.0+5", "1.0+abc", 1},
		{"pypi", "1.0+abc", "1.0+abc.1", -1},
		{"pypi", "1.0+local", "1.0.post1", -1},
		// Post/dev and pre/dev combinations.
		{"pypi", "1.0.post1.dev1", "1.0.post1", -1},
		{"pypi", "1.0.post1.dev1", "1.0", 1},
		{"pypi", "1.0.post1.dev1", "1.0.post0", 1},
		{"pypi", "1.0a1.dev1", "1.0a1", -1},
		{"pypi", "1.0a1.dev1", "1.0.dev1", 1},
		{"pypi", "1.0.dev1", "1.0.dev2", -1},
		{"pypi", "1.0rc1.post1", "1.0rc1", 1},
		{"pypi", "1.0rc1.post1", "1.0", -1},
		// Maven: sp/ga/final/release are releases or later; alpha..snapshot precede.
		{"maven", "1.0-sp1", "1.0", 1},
		{"maven", "1.0-ga", "1.0", 0},
		{"maven", "1.0.Final", "1.0", 0},
		{"maven", "1.0-RELEASE", "1.0", 0},
		{"maven", "1.0-alpha1", "1.0-beta1", -1},
		{"maven", "1.0-rc1", "1.0", -1},
		{"maven", "1.0-SNAPSHOT", "1.0", -1},
		{"maven", "2.17.1", "2.12.4", 1},
		{"maven", "1.0.1", "1.0-sp1", 1},
		// SemVer for npm, Cargo and Go.
		{"npm", "2.0.0", "2.0.0-rc.1", 1},
		{"npm", "1.0.0-alpha.1", "1.0.0-alpha.beta", -1},
		{"npm", "1.0.0-beta.11", "1.0.0-beta.2", 1},
		{"cargo", "1.0.200", "1.0.150", 1},
		{"go", "v1.10.0", "v1.9.9", 1},
		{"go", "v2.0.0+incompatible", "v2.0.0", 0},
	}
	for _, c := range cases {
		if got := compareVersionsFor(c.system, c.a, c.b); got != c.want {
			t.Errorf("compareVersionsFor(%s,%q,%q)=%d want %d", c.system, c.a, c.b, got, c.want)
		}
	}
	// Post-releases and service packs are stable upgrades, not pre-releases.
	for _, v := range [][2]string{{"pypi", "1.0.post1"}, {"maven", "1.0-sp1"}} {
		if isPrerelease(v[0], v[1]) {
			t.Errorf("isPrerelease(%s,%q) = true; it is a stable release", v[0], v[1])
		}
	}
}

func TestGraphPaths(t *testing.T) {
	raw := `{"nodes":[
	  {"versionKey":{"system":"NPM","name":"root","version":"1.0.0"},"relation":"SELF"},
	  {"versionKey":{"system":"NPM","name":"a","version":"1.0.0"},"relation":"DIRECT"},
	  {"versionKey":{"system":"NPM","name":"b","version":"2.0.0"},"relation":"INDIRECT"},
	  {"versionKey":{"system":"NPM","name":"orphan","version":"0.1.0"},"relation":"INDIRECT"}],
	  "edges":[{"fromNode":0,"toNode":1},{"fromNode":1,"toNode":2}]}`
	var g depsGraph
	if err := json.Unmarshal([]byte(raw), &g); err != nil {
		t.Fatal(err)
	}
	p := g.paths()
	if !reflect.DeepEqual(p[2], []string{"root", "a", "b"}) {
		t.Fatalf("path to b = %v", p[2])
	}
	if _, ok := p[3]; ok {
		t.Fatalf("unreachable node should have no path, got %v", p[3])
	}
	idx := graphIndex(g)
	if _, ok := idx["root"]; ok {
		t.Fatal("graphIndex must skip the SELF node")
	}
	if idx["b"].To != "2.0.0" || idx["a"].Relation != "DIRECT" {
		t.Fatalf("graphIndex = %+v", idx)
	}
}

func TestSanitizeText(t *testing.T) {
	in := "ok\x1b[31mred\x1b[0m\ttab\nline\x07"
	got := sanitizeText(in)
	if strings.ContainsAny(got, "\x1b\x07") {
		t.Fatalf("control chars survived: %q", got)
	}
	if !strings.Contains(got, "\ttab\nline") {
		t.Fatalf("tabs/newlines must survive: %q", got)
	}
}

func TestDigestFromLiteral(t *testing.T) {
	ht, b64, ok, err := digestFromLiteral("sha1:5b8a3a7765dfe001261dde915589e782f8c94d1e")
	if err != nil || !ok || ht != "SHA1" || b64 != "W4o6d2Xf4AEmHd6RVYnngvjJTR4=" {
		t.Fatalf("hex literal: %q %q %v %v", ht, b64, ok, err)
	}
	ht, b64, ok, err = digestFromLiteral("sha1:W4o6d2Xf4AEmHd6RVYnngvjJTR4=")
	if err != nil || !ok || ht != "SHA1" || b64 != "W4o6d2Xf4AEmHd6RVYnngvjJTR4=" {
		t.Fatalf("base64 literal: %q %q %v %v", ht, b64, ok, err)
	}
	if _, _, ok, _ := digestFromLiteral("./some/file.jar"); ok {
		t.Fatal("a file path is not a digest literal")
	}
	if _, _, ok, err := digestFromLiteral("sha256:!!!"); !ok || err == nil {
		t.Fatal("malformed digest must be a usage error")
	}
}

func TestDefaultVersion(t *testing.T) {
	pkg := depsPackage{Versions: []depsPackageVersion{
		{VersionKey: depsVersionKey{Version: "1.0.0"}, PublishedAt: "2020-01-01T00:00:00Z"},
		{VersionKey: depsVersionKey{Version: "2.0.0"}, PublishedAt: "2021-01-01T00:00:00Z", IsDeprecated: true},
		{VersionKey: depsVersionKey{Version: "1.5.0"}, PublishedAt: "2020-06-01T00:00:00Z"},
	}}
	if got := defaultVersion(pkg); got != "1.5.0" {
		t.Fatalf("fallback default = %q, want latest non-deprecated 1.5.0", got)
	}
	pkg.Versions[0].IsDefault = true
	if got := defaultVersion(pkg); got != "1.0.0" {
		t.Fatalf("explicit default = %q", got)
	}
}

func TestPathEscaping(t *testing.T) {
	if got := packagePath("npm", "@types/node"); !strings.Contains(got, "%2F") || strings.Contains(got, "@types/node") {
		t.Fatalf("scoped name must be escaped: %s", got)
	}
	if got := projectPath("github.com/expressjs/express"); got != "/v3/projects/github.com%2Fexpressjs%2Fexpress" {
		t.Fatalf("project path = %s", got)
	}
}

func TestLicenseDenied(t *testing.T) {
	deny := map[string]bool{"MIT": true, "GPL-3.0": true}
	cases := map[string]bool{
		"Apache-2.0 OR MIT":              true,
		"GPL-3.0-only":                   true,
		"GPL-3.0-or-later":               true,
		"(BSD-3-Clause AND GPL-3.0+)":    true,
		"LGPL-3.0":                       false,
		"Apache-2.0 WITH LLVM-exception": false,
		"MIT-0":                          false,
	}
	for expr, want := range cases {
		if got := licenseDenied(expr, deny); got != want {
			t.Errorf("licenseDenied(%q)=%v want %v", expr, got, want)
		}
	}
}

func TestMajorOfKeepsEpoch(t *testing.T) {
	for in, want := range map[string]string{"1!2.0": "1!2", "2.0": "2", "0!3.1": "0!3", "!1": ""} {
		if got := majorOf(in); got != want {
			t.Errorf("majorOf(%q)=%q want %q", in, got, want)
		}
	}
}

// Regression: upgrade must never offer a lower-epoch version as an upgrade
// from an epoch-1 version, and must offer epoch-1 versions from epoch 0.
func TestUpgradeCandidatesRespectEpochs(t *testing.T) {
	mk := func(vs ...string) []depsPackageVersion {
		out := make([]depsPackageVersion, 0, len(vs))
		for _, v := range vs {
			out = append(out, depsPackageVersion{VersionKey: depsVersionKey{System: "PYPI", Name: "pkg", Version: v}})
		}
		return out
	}
	versions := mk("2.0", "1.1", "1!1.1", "1!1.0", "1!2.0rc1", "1!1.0.post1", "1.5+local")
	names := func(vs []depsPackageVersion) []string {
		out := make([]string, 0, len(vs))
		for _, v := range vs {
			out = append(out, v.VersionKey.Version)
		}
		return out
	}
	if got, want := names(upgradeCandidates("pypi", "1!1.0", versions, false)), []string{"1!1.0.post1", "1!1.1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("from 1!1.0 got %v want %v", got, want)
	}
	if got, want := names(upgradeCandidates("pypi", "1!1.0", versions, true)), []string{"1!1.0.post1", "1!1.1", "1!2.0rc1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("from 1!1.0 with pre-releases got %v want %v", got, want)
	}
	if got, want := names(upgradeCandidates("pypi", "1.1", versions, false)), []string{"1.5+local", "2.0", "1!1.0", "1!1.0.post1", "1!1.1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("from 1.1 got %v want %v", got, want)
	}
}
