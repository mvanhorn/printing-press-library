// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

// Rolling feeds must never be pruned by a full sync: sync only sees the latest
// window, so whole-table reconcile would delete older matches the user saved.
func TestRollingFeedsAreUpsertOnly(t *testing.T) {
	for _, r := range []string{"pro-matches", "public-matches", "parsed-matches", "top-players", "matches", "peers", "pros"} {
		if mode := resourceReconcileMode(r); mode != "" {
			t.Errorf("resourceReconcileMode(%q) = %q, want \"\" (upsert-only)", r, mode)
		}
	}
	for _, r := range []string{"heroes", "hero-stats", "leagues", "pro-players", "teams"} {
		if mode := resourceReconcileMode(r); mode != "flat_global" {
			t.Errorf("resourceReconcileMode(%q) = %q, want flat_global", r, mode)
		}
	}
	for _, r := range defaultSyncResources() {
		if r == "public-matches" || r == "parsed-matches" || r == "top-players" || r == "live" {
			t.Errorf("default sync includes sampled feed %q", r)
		}
	}
}
