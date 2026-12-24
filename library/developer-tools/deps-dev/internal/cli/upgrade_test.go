// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/internal/cliutil/testenv"
)

// TestNovelUpgradeHelpWires smoke-tests that the upgrade command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelUpgradeHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"upgrade", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("upgrade --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "upgrade"} {
		if !strings.Contains(help, want) {
			t.Fatalf("upgrade --help missing %q in output:\n%s", want, help)
		}
	}
}

// Regression: Maven milestone (-M1/.M1) and release candidate (-CR1/.CR1)
// qualifiers must be excluded unless --include-prerelease is passed.
func TestUpgradeCandidatesFilterMavenPrereleases(t *testing.T) {
	mk := func(vs ...string) []depsPackageVersion {
		out := make([]depsPackageVersion, 0, len(vs))
		for _, v := range vs {
			out = append(out, depsPackageVersion{VersionKey: depsVersionKey{System: "MAVEN", Name: "org.example:spring-like", Version: v}})
		}
		return out
	}
	names := func(vs []depsPackageVersion) []string {
		out := make([]string, 0, len(vs))
		for _, v := range vs {
			out = append(out, v.VersionKey.Version)
		}
		return out
	}
	versions := mk(
		"5.3.0",
		"5.3.1",
		"6.0.0-M1",
		"6.0.0.M2",
		"6.0.0-CR1",
		"6.0.0.CR2",
		"6.0.0-RC1",
		"6.0.0-SNAPSHOT",
		"6.0.0-EA1",
		"6.0.0",
		"6.0.0-sp1",
		"6.0.1.Final",
	)
	gotStable := names(upgradeCandidates("maven", "5.3.0", versions, false))
	wantStable := []string{"5.3.1", "6.0.0", "6.0.0-sp1", "6.0.1.Final"}
	if !reflect.DeepEqual(gotStable, wantStable) {
		t.Fatalf("stable Maven candidates = %v, want %v", gotStable, wantStable)
	}
	gotWithPre := names(upgradeCandidates("maven", "5.3.0", versions, true))
	for _, want := range []string{"6.0.0-M1", "6.0.0.M2", "6.0.0-CR1", "6.0.0.CR2", "6.0.0-RC1", "6.0.0-SNAPSHOT", "6.0.0-EA1", "6.0.0"} {
		found := false
		for _, v := range gotWithPre {
			if v == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("--include-prerelease missing %q in %v", want, gotWithPre)
		}
	}
}

func TestUpgradeCommandSkipsMavenMilestoneAndCRByDefault(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/systems/maven/packages/org.example:lib":
			_, _ = w.Write([]byte(`{"versions":[
				{"versionKey":{"system":"MAVEN","name":"org.example:lib","version":"5.3.0"},"publishedAt":"2024-01-01T00:00:00Z"},
				{"versionKey":{"system":"MAVEN","name":"org.example:lib","version":"6.0.0-M1"},"publishedAt":"2024-02-01T00:00:00Z"},
				{"versionKey":{"system":"MAVEN","name":"org.example:lib","version":"6.0.0-CR1"},"publishedAt":"2024-03-01T00:00:00Z"},
				{"versionKey":{"system":"MAVEN","name":"org.example:lib","version":"6.0.0"},"publishedAt":"2024-04-01T00:00:00Z","isDefault":true}
			]}`))
		case "/v3/systems/maven/packages/org.example:lib/versions/5.3.0":
			_, _ = w.Write([]byte(`{"versionKey":{"system":"MAVEN","name":"org.example:lib","version":"5.3.0"},"advisoryKeys":[{"id":"GHSA-test-0001-0001"}]}`))
		case "/v3/systems/maven/packages/org.example:lib/versions/6.0.0-M1":
			_, _ = w.Write([]byte(`{"versionKey":{"system":"MAVEN","name":"org.example:lib","version":"6.0.0-M1"},"advisoryKeys":[]}`))
		case "/v3/systems/maven/packages/org.example:lib/versions/6.0.0-CR1":
			_, _ = w.Write([]byte(`{"versionKey":{"system":"MAVEN","name":"org.example:lib","version":"6.0.0-CR1"},"advisoryKeys":[]}`))
		case "/v3/systems/maven/packages/org.example:lib/versions/6.0.0":
			_, _ = w.Write([]byte(`{"versionKey":{"system":"MAVEN","name":"org.example:lib","version":"6.0.0"},"isDefault":true,"advisoryKeys":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("DEPS_DEV_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"upgrade", "maven", "org.example:lib", "5.3.0", "--json", "--no-cache"})
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("upgrade failed: %v", err)
	}
	var report upgradeReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("decode upgrade JSON: %v", err)
	}
	if report.NearestOverall == nil || report.NearestOverall.Version != "6.0.0" {
		t.Fatalf("nearest_clean_overall = %+v, want 6.0.0 (not 6.0.0-M1 or 6.0.0-CR1)", report.NearestOverall)
	}

	cmdPre := RootCmd()
	cmdPre.SetArgs([]string{"upgrade", "maven", "org.example:lib", "5.3.0", "--include-prerelease", "--json", "--no-cache"})
	var outPre bytes.Buffer
	cmdPre.SetOut(&outPre)
	cmdPre.SetErr(&errBuf)
	if err := cmdPre.Execute(); err != nil {
		t.Fatalf("upgrade --include-prerelease failed: %v", err)
	}
	var reportPre upgradeReport
	if err := json.Unmarshal(outPre.Bytes(), &reportPre); err != nil {
		t.Fatalf("decode upgrade --include-prerelease JSON: %v", err)
	}
	if reportPre.NearestOverall == nil || reportPre.NearestOverall.Version != "6.0.0-M1" {
		t.Fatalf("with --include-prerelease nearest_clean_overall = %+v, want 6.0.0-M1", reportPre.NearestOverall)
	}
}
