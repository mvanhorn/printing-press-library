// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestCompareVersionish(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v17.5.0", "v17.6.0", -1},
		{"v17.10.0", "v17.9.9", 1},
		{"v1.2", "v1.2.1", -1},
		{"v2.0.0", "v2.0.0", 0},
	}
	for _, c := range cases {
		if got := compareVersionish(c.a, c.b); got != c.want {
			t.Errorf("compareVersionish(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestIsBuildFile(t *testing.T) {
	for p, want := range map[string]bool{
		"Makefile": true, "go.mod": true, "sub/CMakeLists.txt": true, ".gitlab-ci.yml": true,
		"docs/index.md": false, "src/main.go": false, "package.json": true,
	} {
		if got := isBuildFile(p); got != want {
			t.Errorf("isBuildFile(%q)=%v want %v", p, got, want)
		}
	}
}

func TestDiffLineStats(t *testing.T) {
	add, del := diffLineStats("--- a/x\n+++ b/x\n@@ -1,2 +1,3 @@\n ctx\n-old\n+new\n+more\n")
	if add != 2 || del != 1 {
		t.Fatalf("diffLineStats = +%d -%d, want +2 -1", add, del)
	}
}

func TestTopDirAndPrerelease(t *testing.T) {
	if topDir("a/b/c.go") != "a" || topDir("README.md") != "(root)" {
		t.Fatal("topDir mismatch")
	}
	if !isPrereleaseTag("v17.6.0-rc1") || isPrereleaseTag("v17.6.0") {
		t.Fatal("isPrereleaseTag mismatch")
	}
	if !looksVersioned("v17.6.0") || looksVersioned("main") {
		t.Fatal("looksVersioned mismatch")
	}
}

func TestSortedCounts(t *testing.T) {
	got := sortedCounts(map[string]int{"b": 2, "a": 2, "c": 5}, 2)
	if len(got) != 2 || got[0].Name != "c" || got[1].Name != "a" {
		t.Fatalf("sortedCounts = %+v", got)
	}
}

func TestCompareVersionishPrerelease(t *testing.T) {
	if compareVersionish("v17.6.0-rc1", "v17.6.0") >= 0 {
		t.Fatal("rc should sort before final")
	}
	if compareVersionish("v17.6.0", "v17.6.0-rc1") <= 0 {
		t.Fatal("final should sort after rc")
	}
	if compareVersionish("v17.5.0", "v17.6.0-rc1") >= 0 {
		t.Fatal("v17.5.0 should sort before v17.6.0-rc1")
	}
}

func TestAllTagLookupsFailed(t *testing.T) {
	if !allTagLookupsFailed([]fixedInMR{{TagLookupFailed: true}}) {
		t.Fatal("expected true when every lookup failed")
	}
	if allTagLookupsFailed([]fixedInMR{{TagLookupFailed: true}, {}}) {
		t.Fatal("expected false when one lookup succeeded")
	}
}
