// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
)

// TestNovelCreditsRunwayHelpWires smoke-tests that the credits runway command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelCreditsRunwayHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"credits", "runway", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("credits runway --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "runway"} {
		if !strings.Contains(help, want) {
			t.Fatalf("credits runway --help missing %q in output:\n%s", want, help)
		}
	}
}

func runwayFake(t *testing.T, entStatus int) *fakeFlow {
	return newFakeFlow(t, func(rpcid string, in map[string]any) (int, any) {
		switch rpcid {
		case "nzlxg":
			return 200, map[string]any{"balance": 50, "refresh_at": "2026-12-22T18:00:00Z"}
		case "HTrJv":
			return 200, testCatalog()
		case "yBhWQ":
			if entStatus != 200 {
				return entStatus, map[string]any{"error": "boom"}
			}
			return 200, []map[string]any{{"feature": "macaron_cookie", "enabled": true}, {"feature": "veo_3_1_lite", "enabled": true}, {"feature": "paper_volcano", "enabled": true}}
		}
		return 404, map[string]any{"error": "unexpected rpc " + rpcid}
	})
}

func TestCreditsRunwayLiveReport(t *testing.T) {
	testenv.Isolate(t)
	fake := runwayFake(t, 200)
	out, _, err := runCLI(t, "credits", "runway", "--agent")
	if err != nil {
		t.Fatalf("runway: %v\n%s", err, out)
	}
	var r runwayReport
	decodeResults(t, out, &r)
	if r.Balance != 50 || r.Tier != "max" || r.TierNote == "" || !r.EntitlementsKnown {
		t.Fatalf("header = %+v", r)
	}
	if r.Expiry.AtRiskAtRefresh != 50 || r.Expiry.Rollover != "unknown" || r.Expiry.RefreshAt != "2026-12-22T18:00:00Z" {
		t.Fatalf("expiry = %+v", r.Expiry)
	}
	sawOmni := false
	for _, m := range r.Models {
		if m.Family == "veo_3_1_upsampler_4k" || m.Family == "harbor_seal" {
			t.Fatalf("listed a family the plan does not unlock: %+v", m)
		}
		if m.Variants[0] == "macaron_cookie_t2v_8s" {
			sawOmni = m.Clips == 2 && m.Seconds == 16
		}
	}
	if !sawOmni {
		t.Fatalf("missing omni 8s row with 2 clips: %+v", r.Models)
	}
	if len(r.RetirementWarnings) != 1 || !strings.Contains(r.RetirementWarnings[0], "Nano Banana Pro") {
		t.Fatalf("retirement warnings = %v", r.RetirementWarnings)
	}
	if fake.count("nzlxg") != 1 || fake.count("HTrJv") != 1 || fake.count("yBhWQ") != 1 {
		t.Fatalf("rpc calls = %v", fake.calls)
	}
	// The catalog is cached for offline pricing.
	s := seedStore(t)
	if snap, ok := loadCatalogSnapshot(s); !ok || len(snap.Models) != len(testCatalog()) {
		t.Fatalf("catalog snapshot not cached: %+v %v", snap, ok)
	}
}

func TestCreditsRunwayEntitlementFailureAndBadTier(t *testing.T) {
	testenv.Isolate(t)
	runwayFake(t, 500)
	out, _, err := runCLI(t, "credits", "runway", "--json", "--tier", "1")
	if err != nil {
		t.Fatalf("runway with failing entitlements should still report: %v", err)
	}
	var r runwayReport
	decodeResults(t, out, &r)
	if r.EntitlementsKnown || len(r.Warnings) == 0 || r.TierNote != "" || r.Tier != "1" {
		t.Fatalf("report = %+v", r)
	}
	for _, m := range r.Models {
		if m.DurationSec == 15 {
			t.Fatalf("tier 1 must not list a tier-2/3-only variant: %+v", m)
		}
	}
	_, _, err = runCLI(t, "credits", "runway", "--tier", "gold")
	if err == nil || ExitCode(err) != 2 {
		t.Fatalf("bad --tier should be a usage error (exit 2), got %v", err)
	}
}
