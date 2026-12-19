// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"4.17.15", "4.17.21", -1},
		{"4.18.0", "4.17.23", 1},
		{"1.0.0-rc1", "1.0.0", -1},
		{"v1.2.3", "1.2.3", 0},
		{"2.0rc1", "2.0", -1},
		{"1.10", "1.9", 1},
		{"1.0.0-beta.10", "1.0.0-beta.9", 1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"1.0.0-alpha.1", "1.0.0-alpha.beta", -1},
		{"1.0.0-rc.1", "1.0.0", -1},
		{"1.0.dev0", "1.0", -1},
		{"1.0.dev0", "1.0a1", -1},
		{"1.0a1", "1.0b1", -1},
		{"1.0b2", "1.0rc1", -1},
		{"1.0rc1", "1.0", -1},
		{"1.0.post1", "1.0", 1},
		{"1.0.post1", "1.0.1", -1},
		{"2.0.0", "2.0.0+build.5", 0},
		{"v0.0.0-20200226121028-0de0cce0169b", "v0.0.0-20210226121028-aaaa", -1},
		{"0.17.0", "v0.0.0-20200226121028-0de0cce0169b", 1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestCVSS3BaseScore(t *testing.T) {
	cases := map[string]float64{
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H": 9.8,
		"CVSS:3.1/AV:N/AC:L/PR:H/UI:N/S:U/C:H/I:H/A:H": 7.2,
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:C/C:H/I:H/A:H": 10.0,
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:L": 5.3,
	}
	for v, want := range cases {
		got, ok := cvss3BaseScore(v)
		if !ok || got != want {
			t.Errorf("cvss3BaseScore(%s)=%v,%v want %v", v, got, ok, want)
		}
	}
	if _, ok := cvss3BaseScore("CVSS:4.0/AV:N"); ok {
		t.Error("v4 vector should not parse as v3")
	}
}

func TestLockfileParsers(t *testing.T) {
	npm, npmSkipped, err := parseNpmLock([]byte(`{"lockfileVersion":3,"packages":{"":{"name":"x"},"node_modules/a/node_modules/@s/b":{"version":"1.0.0"},"node_modules/c":{"version":"git+https://x"},"node_modules/d":{"link":true}}}`))
	if err != nil || len(npm) != 1 || npm[0].Name != "@s/b" || len(npmSkipped) != 1 || npmSkipped[0].Name != "c" {
		t.Fatalf("npm v3 parse = %+v, skipped=%+v, err=%v", npm, npmSkipped, err)
	}
	v1, v1Skipped, err := parseNpmLock([]byte(`{"lockfileVersion":1,"dependencies":{"a":{"version":"1.0.0","dependencies":{"b":{"version":"2.0.0"}}}}}`))
	if err != nil || len(v1) != 2 || len(v1Skipped) != 0 {
		t.Fatalf("npm v1 parse = %+v, skipped=%+v, err=%v", v1, v1Skipped, err)
	}
	gs, _ := parseGoSum([]byte("golang.org/x/net v0.1.0 h1:x=\ngolang.org/x/net v0.1.0/go.mod h1:y=\n"))
	if len(gs) != 2 || gs[1].Version != "v0.1.0" {
		t.Fatalf("go.sum parse = %+v", gs)
	}
	req, _ := parseRequirements([]byte("Django==3.2.0 # c\nrequests[socks]==2.19.0 ; python_version>\"3\"\n-r x.txt\nflask>=1\nZope.Interface==5.0\n"))
	if len(req) != 3 || req[0].Name != "django" || req[1].Name != "requests" || req[2].Name != "zope-interface" {
		t.Fatalf("requirements parse = %+v", req)
	}
	cargo, cargoSkipped, err := parseCargoLock([]byte("[[package]]\nname = \"time\"\nversion = \"0.1.43\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\n\n[metadata]\nname = \"x\"\nversion = \"9\"\n"))
	if err != nil || len(cargo) != 1 || cargo[0].Name != "time" || len(cargoSkipped) != 0 {
		t.Fatalf("cargo parse = %+v, skipped=%+v, err=%v", cargo, cargoSkipped, err)
	}
	if _, _, err := parseNpmLock([]byte("not json")); err == nil {
		t.Fatal("expected error on invalid npm lockfile")
	}
}

func TestParsePurl(t *testing.T) {
	d, err := parsePurl("pkg:npm/%40scope/pkg@1.2.3")
	if err != nil || d.Name != "@scope/pkg" || d.Ecosystem != "npm" || d.Version != "1.2.3" {
		t.Fatalf("parsePurl = %+v, %v", d, err)
	}
	if d, err := parsePurl("pkg:maven/org.apache.logging.log4j/log4j-core@2.14.1"); err != nil || d.Name != "org.apache.logging.log4j:log4j-core" {
		t.Fatalf("maven purl = %+v, %v", d, err)
	}
	for _, bad := range []string{"pkg:npm/lodash", "pkg:unknown/x@1", "pkg:lodash@1"} {
		if _, err := parsePurl(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestFixedVersionFor(t *testing.T) {
	v := &osvVuln{}
	v.Affected = make([]struct {
		Package struct {
			Name      string `json:"name"`
			Ecosystem string `json:"ecosystem"`
		} `json:"package"`
		Ranges []struct {
			Type   string              `json:"type"`
			Events []map[string]string `json:"events"`
		} `json:"ranges"`
	}, 1)
	v.Affected[0].Package.Name = "lodash"
	v.Affected[0].Package.Ecosystem = "npm"
	v.Affected[0].Ranges = append(v.Affected[0].Ranges, struct {
		Type   string              `json:"type"`
		Events []map[string]string `json:"events"`
	}{Type: "SEMVER", Events: []map[string]string{{"introduced": "0"}, {"fixed": "4.17.21"}}})
	if got := fixedVersionFor(v, dep{Ecosystem: "npm", Name: "lodash", Version: "4.17.15"}); got != "4.17.21" {
		t.Fatalf("fixedVersionFor = %q", got)
	}
	if got := fixedVersionFor(v, dep{Ecosystem: "npm", Name: "lodash", Version: "4.17.21"}); got != "" {
		t.Fatalf("fixedVersionFor at fixed version = %q", got)
	}
}
