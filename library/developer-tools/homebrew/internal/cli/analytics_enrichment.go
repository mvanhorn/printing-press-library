// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// liveEnrichmentAllowed reports whether a catalog command may make
// supplementary API calls (install analytics, security feed) on top of the
// synced store. --data-source local promises synced data only, so it never
// does.
func liveEnrichmentAllowed(flags *rootFlags) bool {
	return flags.dataSource != "local"
}

// optionalGroupedCounts fetches grouped analytics used to enrich a
// catalog report. It returns nil, meaning "counts unknown", in local mode
// (without touching the network) or when the fetch fails; failures are
// reported on stderr.
func optionalGroupedCounts(cmd *cobra.Command, flags *rootFlags, category, days string) map[string]int {
	if !liveEnrichmentAllowed(flags) {
		return nil
	}
	c, err := flags.newClient()
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s %s analytics unavailable: %v\n", days, category, err)
		return nil
	}
	counts, err := fetchGroupedCounts(cmd.Context(), c, category, days)
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s %s analytics unavailable: %v\n", days, category, err)
		return nil
	}
	return counts
}

// countOrNil looks up a count, returning nil when the counts themselves
// are unknown so JSON consumers see null instead of a misleading 0.
func countOrNil(counts map[string]int, key string) *int {
	if counts == nil {
		return nil
	}
	v := counts[key]
	return &v
}

// countValue treats an unknown count as 0 for sorting only.
func countValue(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// countCell renders a possibly-unknown count for human tables.
func countCell(p *int) any {
	if p == nil {
		return "unknown"
	}
	return *p
}
