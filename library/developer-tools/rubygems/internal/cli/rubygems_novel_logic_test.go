// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRgCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"3.1.8", "3.2.0", -1},
		{"3.10.0", "3.9.9", 1},
		{"1.0.0", "1.0.0", 0},
		{"1.0.0.rc1", "1.0.0", -1},
		{"1.0", "1.0.1", -1},
		{"2.0.0.beta", "2.0.0.alpha", 1},
		{"1.0.0.beta10", "1.0.0.beta9", 1},
		{"1.0", "1.0.0", 0},
	}
	for _, tc := range cases {
		if got := rgCompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("rgCompareVersions(%q,%q)=%d want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestParseGemfileLock(t *testing.T) {
	lock := `GIT
  remote: https://github.com/x/y.git
  specs:
    ygem (0.1.0)

GEM
  remote: https://rubygems.org/
  specs:
    nokogiri (1.16.0-arm64-darwin)
      racc (~> 1.4)
    rack (3.1.8)
    racc (1.8.1)

PLATFORMS
  arm64-darwin

DEPENDENCIES
  rack
`
	got, skipped, err := parseGemfileLock(strings.NewReader(lock + "GEM\n  remote: https://gems.contribsys.com/\n  specs:\n    sidekiq-pro (7.0.0)\n"))
	if err != nil {
		t.Fatalf("parseGemfileLock error: %v", err)
	}
	if len(skipped) != 1 || skipped[0].Name != "sidekiq-pro" {
		t.Fatalf("private remote not skipped: %v", skipped)
	}
	want := []lockedGem{{"nokogiri", "1.16.0-arm64-darwin"}, {"rack", "3.1.8"}, {"racc", "1.8.1"}}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("gem %d = %v want %v", i, got[i], want[i])
		}
	}
}

func TestParseGemList(t *testing.T) {
	got, err := parseGemList("rack@3.1.8, rake@13.0.6")
	if err != nil || len(got) != 2 || got[1].Name != "rake" || got[1].Version != "13.0.6" {
		t.Fatalf("parseGemList = %v, %v", got, err)
	}
	if _, err := parseGemList("rack"); err == nil {
		t.Fatal("expected error for entry without @version")
	}
}

func TestCheckLockedGem(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	versions := []rgVersion{
		{Number: "4.0.0.beta1", CreatedAt: "2026-11-01T00:00:00Z", Prerelease: true},
		{Number: "3.2.0", CreatedAt: "2026-06-01T00:00:00Z"},
		{Number: "2.2.0", CreatedAt: "2024-01-01T00:00:00Z"},
	}
	row := checkLockedGem(lockedGem{"rack", "2.2.0"}, versions, now)
	if row.Latest != "3.2.0" || !row.Outdated || row.MajorsBehind != 1 || row.Yanked {
		t.Fatalf("unexpected row %+v", row)
	}
	row = checkLockedGem(lockedGem{"rack", "2.1.9"}, versions, now)
	if !row.Yanked {
		t.Fatalf("missing version should be reported as yanked: %+v", row)
	}
	plat := []rgVersion{{Number: "1.17.0", Platform: "ppc64le-linux", CreatedAt: "2026-01-01T00:00:00Z"}, {Number: "1.17.0", Platform: "ruby", CreatedAt: "2026-01-01T00:00:00Z"}}
	row = checkLockedGem(lockedGem{"ffi", "1.17.0-ppc64le-linux"}, plat, now)
	if row.Yanked || row.Outdated || row.Locked != "1.17.0" {
		t.Fatalf("platform-locked gem misreported: %+v", row)
	}
	// A yanked platform build is yanked even when another platform of the
	// same number survives, and a plain lock matches only the ruby build.
	yankedPlat := []rgVersion{{Number: "1.17.0", Platform: "ruby", CreatedAt: "2026-01-01T00:00:00Z"}}
	row = checkLockedGem(lockedGem{"nokogiri", "1.17.0-x86_64-linux"}, yankedPlat, now)
	if !row.Yanked || row.Outdated {
		t.Fatalf("yanked platform build misreported: %+v", row)
	}
	javaOnly := []rgVersion{{Number: "1.17.0", Platform: "java", CreatedAt: "2026-01-01T00:00:00Z"}}
	if row = checkLockedGem(lockedGem{"ffi", "1.17.0"}, javaOnly, now); !row.Yanked {
		t.Fatalf("plain lock matched a platform build: %+v", row)
	}
	row = checkLockedGem(lockedGem{"rack", "3.2.0"}, versions, now)
	if row.Outdated || row.MajorsBehind != 0 {
		t.Fatalf("current version reported outdated: %+v", row)
	}
}

func TestDiffDepsAndFiles(t *testing.T) {
	d := diffDeps(
		[]rgDependency{{"a", ">= 1"}, {"b", "~> 2.0"}},
		[]rgDependency{{"b", "~> 3.0"}, {"c", ">= 0"}},
	)
	if len(d.Added) != 1 || d.Added[0].Name != "c" || len(d.Removed) != 1 || d.Removed[0].Name != "a" || len(d.Changed) != 1 || d.Changed[0].To != "~> 3.0" {
		t.Fatalf("diffDeps = %+v", d)
	}
	same := diffDeps([]rgDependency{{"a", ">= 1"}}, []rgDependency{{"a", ">= 1"}})
	if len(same.Added)+len(same.Removed)+len(same.Changed) != 0 {
		t.Fatalf("identical deps should not diff: %+v", same)
	}
	added, removed := diffFiles([]string{"lib/a.rb", "lib/b.rb"}, []string{"lib/b.rb", "lib/c.rb"})
	if len(added) != 1 || added[0] != "lib/c.rb" || len(removed) != 1 || removed[0] != "lib/a.rb" {
		t.Fatalf("diffFiles added=%v removed=%v", added, removed)
	}
}

func TestBuildAdoption(t *testing.T) {
	versions := []rgVersion{
		{Number: "8.0.1", DownloadsCount: 300},
		{Number: "8.0.0", DownloadsCount: 100},
		{Number: "7.2.0", DownloadsCount: 600},
		{Number: "9.0.0.rc1", DownloadsCount: 50, Prerelease: true},
	}
	withPlat := append(append([]rgVersion{}, versions...), rgVersion{Number: "8.0.1", Platform: "java", DownloadsCount: 0})
	groups, total := buildAdoption(withPlat, "major", false)
	if total != 1000 || len(groups) != 2 || groups[0].Group != "7" || groups[0].SharePct != 60 || groups[1].NewestVersion != "8.0.1" || groups[1].Versions != 2 {
		t.Fatalf("buildAdoption = %+v total=%d", groups, total)
	}
	_, totalPre := buildAdoption(versions, "version", true)
	if totalPre != 1050 {
		t.Fatalf("prerelease total = %d", totalPre)
	}
}

func TestMedianGapAndRanking(t *testing.T) {
	versions := []rgVersion{
		{Number: "1.0.0", CreatedAt: "2026-01-01T00:00:00Z"},
		{Number: "1.1.0", CreatedAt: "2026-01-11T00:00:00Z"},
		{Number: "1.2.0", CreatedAt: "2026-01-31T00:00:00Z"},
	}
	backport := append(append([]rgVersion{}, versions...), rgVersion{Number: "1.0.1", CreatedAt: "2026-01-12T00:00:00Z"}, rgVersion{Number: "1.2.0", Platform: "java", CreatedAt: "2026-01-31T00:00:00Z"})
	if got := rgMedianGapDays(backport); got != 15 {
		t.Fatalf("median gap with backport/platform rows = %v want 15", got)
	}
	imported := rgVersion{Number: "0.9", CreatedAt: "2009-07-25T18:00:00Z", BuiltAt: "2004-12-01T00:00:00Z"}
	if at, _ := rgReleasedAt(imported); at.Year() != 2004 {
		t.Fatalf("rgReleasedAt = %v want 2004 built_at", at)
	}
	if got := rgMedianGapDays(versions); got != 15 {
		t.Fatalf("median gap = %v want 15", got)
	}
	if got := rgMedianGapDays(versions[:1]); got != -1 {
		t.Fatalf("single release median gap = %v want -1", got)
	}
	ranked := rankBlast([]blastRow{{Name: "a", Downloads: 5}, {Name: "b", Downloads: 50}, {Name: "c", Downloads: 10}}, 2)
	if len(ranked) != 2 || ranked[0].Name != "b" || ranked[1].Name != "c" {
		t.Fatalf("rankBlast = %+v", ranked)
	}
	rows := []portfolioRow{{Name: "x", DaysSinceLastRelease: 10, Downloads: 9}, {Name: "y", DaysSinceLastRelease: 900, Downloads: 1}}
	sortPortfolio(rows, "stale")
	if rows[0].Name != "y" {
		t.Fatalf("stale sort = %+v", rows)
	}
	sortPortfolio(rows, "downloads")
	if rows[0].Name != "x" {
		t.Fatalf("downloads sort = %+v", rows)
	}
}

func TestDecodeContents(t *testing.T) {
	got, err := decodeContents([]byte(`{"lib/b.rb":"x","README.md":"y"}`))
	if err != nil || len(got) != 2 || got[0] != "README.md" {
		t.Fatalf("object form = %v, %v", got, err)
	}
	got, err = decodeContents([]byte(`["a.rb"]`))
	if err != nil || len(got) != 1 {
		t.Fatalf("array form = %v, %v", got, err)
	}
}

func TestParseGemfileLockPlatformsAndErrors(t *testing.T) {
	lock := "GEM\n  remote: https://rubygems.org/\n  specs:\n    nokogiri (1.17.0-x86_64-linux)\n    nokogiri (1.17.0-arm64-darwin)\n    nokogiri (1.17.0-arm64-darwin)\n"
	got, _, err := parseGemfileLock(strings.NewReader(lock))
	if err != nil || len(got) != 2 {
		t.Fatalf("each locked platform should be kept once: %v %v", got, err)
	}
	if _, _, err := parseGemfileLock(errReader{}); err == nil {
		t.Fatal("read failure should be returned, not reported as an empty audit")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("is a directory") }
