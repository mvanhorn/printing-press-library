// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

type staleAsset struct {
	assetSummary
	AgeDays        int    `json:"age_days"`
	ViewsLastMonth int64  `json:"views_last_month"`
	Owner          string `json:"owner,omitempty"`
}

// staleAssets keeps assets whose data is older than cutoff, ranked by
// last-month views (most-viewed stale data first).
func staleAssets(results []catalogResult, cutoff, now time.Time) []staleAsset {
	var out []staleAsset
	for _, r := range results {
		t, ok := dataUpdated(r)
		if !ok || !t.Before(cutoff) {
			continue
		}
		out = append(out, staleAsset{
			assetSummary:   summarize(r),
			AgeDays:        int(math.Floor(now.Sub(t).Hours() / 24)),
			ViewsLastMonth: int64(r.Resource.PageViews.LastMonth),
			Owner:          r.Owner.DisplayName,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ViewsLastMonth != out[j].ViewsLastMonth {
			return out[i].ViewsLastMonth > out[j].ViewsLastMonth
		}
		return out[i].AgeDays > out[j].AgeDays
	})
	return out
}

func newNovelStaleCmd(flags *rootFlags) *cobra.Command {
	var flagDomain, flagOlderThan, flagOnly string
	var flagMax, flagLimit int

	cmd := &cobra.Command{
		Use:   "stale",
		Short: "List a portal's datasets whose data has not been updated within a cutoff, ranked by how much they are still viewed",
		Long: `Scan a portal's catalog and list assets whose data was last updated before the cutoff, most-viewed first.

Use this command for a per-asset list of out-of-date datasets. Do NOT use this command for a portal overview; use 'overview' instead.`,
		Example:     "  socrata-discovery-pp-cli stale --domain data.cityofchicago.org --older-than 365d --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if flagDomain == "" {
				if !flags.asJSON && !hasChangedLocalFlags(cmd) {
					return cmd.Help()
				}
				return usageErr(fmt.Errorf("--domain is required (e.g. --domain data.cityofchicago.org)"))
			}
			domain, err := normalizeDomain(flagDomain)
			if err != nil {
				return usageErr(err)
			}
			age, err := parseAge(flagOlderThan)
			if err != nil {
				return usageErr(err)
			}
			if err := validateMax("--max", flagMax); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "stale")
			}
			params, err := catalogFilterParams(flagOnly, domain)
			if err != nil {
				return err
			}
			params["order"] = "updatedAt ASC"
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			results, total, truncated, err := fetchCatalog(ctx, c, params, flagMax)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			now := time.Now().UTC()
			cutoff := now.Add(-age)
			stale := staleAssets(results, cutoff, now)
			staleCount := len(stale)
			if flagLimit > 0 && len(stale) > flagLimit {
				stale = stale[:flagLimit]
			}
			if stale == nil {
				stale = []staleAsset{}
			}
			if handled, err := emitRows(cmd, flags, stale); handled {
				return err
			}
			if wantsJSONOutput(cmd, flags) {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"domain":               domain,
					"older_than":           flagOlderThan,
					"cutoff":               cutoff.Format(time.RFC3339),
					"total":                total,
					"total_is_lower_bound": totalIsLowerBound(total),
					"scanned":              len(results),
					"truncated":            truncated,
					"stale_count":          staleCount,
					// A truncated scan reads the least recently modified assets
					// (by metadata); assets with old data but newer metadata
					// may be outside it, so the count is a lower bound.
					"stale_count_is_lower_bound": truncated,
					"stale":                      stale,
				}, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%d of %d scanned assets on %s have data older than %s\n\n", staleCount, len(results), terminalText(w, domain), terminalText(w, flagOlderThan))
			tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tAGE (DAYS)\tVIEWS/MONTH\tOWNER\tNAME")
			for _, s := range stale {
				fmt.Fprintf(tw, "%s\t%d\t%d\t%s\t%s\n", terminalText(w, s.ID), s.AgeDays, s.ViewsLastMonth, terminalText(w, truncate(s.Owner, 24)), terminalText(w, truncate(s.Name, 60)))
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			if truncated {
				fmt.Fprintf(cmd.ErrOrStderr(), "\nScanned the %d least recently modified (by metadata) of %s assets, so the stale count is a lower bound; %s.\n", len(results), totalLabel(total), moreHint(total))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagDomain, "domain", "", "Portal domain to audit, e.g. data.cityofchicago.org")
	cmd.Flags().StringVar(&flagOlderThan, "older-than", "365d", "Data age cutoff, e.g. 365d, 8w, 1y, 36h")
	cmd.Flags().StringVar(&flagOnly, "only", "dataset", "Comma-separated asset types to audit")
	cmd.Flags().IntVar(&flagMax, "max", 2000, "Maximum assets to scan, least recently updated first")
	cmd.Flags().IntVar(&flagLimit, "limit", 50, "Show only the top N stale assets (0 shows all)")
	return cmd
}
