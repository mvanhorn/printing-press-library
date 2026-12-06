// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/spf13/cobra"
)

type facetValue struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type facetGroup struct {
	Facet  string       `json:"facet"`
	Count  int          `json:"count"`
	Values []facetValue `json:"values"`
}

type portalOverview struct {
	Domain         string         `json:"domain"`
	TotalAssets    int            `json:"total_assets"`
	AssetTypes     []facetValue   `json:"asset_types"`
	TopCategories  []facetValue   `json:"top_categories"`
	TopTags        []facetValue   `json:"top_tags"`
	MostViewed     []assetSummary `json:"most_viewed"`
	RecentlyUpdate []assetSummary `json:"recently_updated"`
	Datasets       int            `json:"datasets"`
	StaleDatasets  int            `json:"stale_datasets"`
	StaleShare     float64        `json:"stale_share"`
	StaleCutoff    string         `json:"stale_cutoff"`
	StaleScanned   int            `json:"stale_scanned"`
	// StaleShare is stale/StaleScanned. When StaleTruncated is true only the
	// oldest StaleScanned datasets were read, so the share covers that slice.
	StaleTruncated bool `json:"stale_truncated"`
	// StaleCountIsLowerBound is true when the scan stopped before every
	// dataset was read (including at the API's 10000-result cap).
	StaleCountIsLowerBound bool `json:"stale_count_is_lower_bound"`
}

func topFacet(groups []facetGroup, name string, n int) []facetValue {
	for _, g := range groups {
		if g.Facet == name {
			vals := g.Values
			if n > 0 && len(vals) > n {
				vals = vals[:n]
			}
			if vals == nil {
				vals = []facetValue{}
			}
			return vals
		}
	}
	return []facetValue{}
}

func summaries(rs []catalogResult) []assetSummary {
	out := make([]assetSummary, 0, len(rs))
	for _, r := range rs {
		out = append(out, summarize(r))
	}
	return out
}

func buildOverview(ctx context.Context, c catalogGetter, domain string, top, maxScan int, age time.Duration, now time.Time) (portalOverview, error) {
	ov := portalOverview{Domain: domain}
	raw, err := c.Get(ctx, "/v1/domains/"+url.PathEscape(domain)+"/facets", nil)
	if err != nil {
		return ov, err
	}
	var facets []facetGroup
	if err := json.Unmarshal(raw, &facets); err != nil {
		return ov, fmt.Errorf("decoding facets for %s: %w", domain, err)
	}
	ov.AssetTypes = topFacet(facets, "datatypes", 0)
	ov.TopCategories = topFacet(facets, "categories", top)
	ov.TopTags = topFacet(facets, "tags", top)
	for _, v := range ov.AssetTypes {
		ov.TotalAssets += v.Count
	}
	base := map[string]string{"domains": domain, "only": "dataset"}
	withOrder := func(order string) map[string]string {
		p := map[string]string{"order": order}
		for k, v := range base {
			p[k] = v
		}
		return p
	}
	viewed, total, _, err := fetchCatalog(ctx, c, withOrder("page_views_total DESC"), top)
	if err != nil {
		return ov, err
	}
	ov.MostViewed = summaries(viewed)
	ov.Datasets = total
	recent, _, _, err := fetchCatalog(ctx, c, withOrder("updatedAt DESC"), top)
	if err != nil {
		return ov, err
	}
	ov.RecentlyUpdate = summaries(recent)
	cutoff := now.Add(-age)
	ov.StaleCutoff = cutoff.Format(time.RFC3339)
	// Scan oldest-first; data age comes from data_updated_at, which can be
	// older than updatedAt (metadata edits), so the scan does not stop early.
	scan, _, truncated, err := fetchCatalogSized(ctx, c, withOrder("updatedAt ASC"), maxScan, 500)
	if err != nil {
		return ov, err
	}
	stale := 0
	for _, r := range scan {
		if t, ok := dataUpdated(r); ok && t.Before(cutoff) {
			stale++
		}
	}
	ov.StaleScanned = len(scan)
	ov.StaleTruncated = truncated
	ov.StaleCountIsLowerBound = truncated
	ov.StaleDatasets = stale
	if ov.StaleScanned > 0 {
		ov.StaleShare = float64(stale) / float64(ov.StaleScanned)
	}
	return ov, nil
}

func newNovelOverviewCmd(flags *rootFlags) *cobra.Command {
	var flagTop, flagMaxScan int
	var flagOlderThan string

	cmd := &cobra.Command{
		Use:   "overview <domain> [domain...]",
		Short: "Summarize portals: asset types, top categories and tags, most-viewed and recently updated datasets, and stale share",
		Long: `Build a one-screen summary of one or more Socrata portals, side by side.

Use this command for a summary of one or more portals. Do NOT use this command to list every stale dataset; use 'stale' instead.`,
		Example:     "  socrata-discovery-pp-cli overview data.cityofchicago.org data.ny.gov --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "domain=data.cityofchicago.org"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if done, err := requireArgsOrHelp(cmd, flags, args, 1, "at least one portal domain"); done {
				return err
			}
			var domains []string
			seen := map[string]bool{}
			for _, a := range args {
				d, err := normalizeDomain(a)
				if err != nil {
					return usageErr(err)
				}
				if !seen[d] {
					seen[d] = true
					domains = append(domains, d)
				}
			}
			age, err := parseAge(flagOlderThan)
			if err != nil {
				return usageErr(err)
			}
			if flagTop < 1 || flagTop > 100 {
				return usageErr(fmt.Errorf("--top must be between 1 and 100"))
			}
			if err := validateMax("--max-scan", flagMaxScan); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "overview")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			now := time.Now().UTC()
			out := make([]portalOverview, 0, len(domains))
			for _, d := range domains {
				ov, err := buildOverview(ctx, c, d, flagTop, flagMaxScan, age, now)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), fmt.Errorf("%s: %w", d, err), flags)
				}
				out = append(out, ov)
			}
			overviewRows := make([]map[string]any, 0, len(out))
			for _, ov := range out {
				overviewRows = append(overviewRows, map[string]any{
					"domain": ov.Domain, "datasets": ov.Datasets, "stale_datasets": ov.StaleDatasets,
					"stale_share": ov.StaleShare, "stale_scanned": ov.StaleScanned,
					"stale_count_is_lower_bound": ov.StaleCountIsLowerBound,
				})
			}
			if handled, err := emitRows(cmd, flags, overviewRows); handled {
				return err
			}
			if wantsJSONOutput(cmd, flags) {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"older_than": flagOlderThan, "portals": out}, flags)
			}
			w := cmd.OutOrStdout()
			for i, ov := range out {
				if i > 0 {
					fmt.Fprintln(w)
				}
				fmt.Fprintf(w, "%s\n", bold(terminalText(w, ov.Domain)))
				fmt.Fprintf(w, "  assets: %d   datasets: %d   stale (data older than %s): %d of %d scanned (%.0f%%)\n", ov.TotalAssets, ov.Datasets, terminalText(w, flagOlderThan), ov.StaleDatasets, ov.StaleScanned, ov.StaleShare*100)
				if ov.StaleTruncated {
					fmt.Fprintf(w, "  note: only the %d least recently modified datasets were scanned, so the stale share describes that slice, not the whole portal; raise --max-scan for a fuller count\n", ov.StaleScanned)
				}
				fmt.Fprint(w, "  types:")
				for _, v := range ov.AssetTypes {
					fmt.Fprintf(w, " %s=%d", terminalText(w, v.Value), v.Count)
				}
				fmt.Fprint(w, "\n  categories:")
				for _, v := range ov.TopCategories {
					fmt.Fprintf(w, " %s (%d);", terminalText(w, v.Value), v.Count)
				}
				fmt.Fprint(w, "\n  tags:")
				for _, v := range ov.TopTags {
					fmt.Fprintf(w, " %s (%d);", terminalText(w, v.Value), v.Count)
				}
				fmt.Fprintln(w, "\n  most viewed:")
				for _, a := range ov.MostViewed {
					fmt.Fprintf(w, "    %s  %8d  %s\n", terminalText(w, a.ID), a.ViewsTotal, terminalText(w, truncate(a.Name, 60)))
				}
				fmt.Fprintln(w, "  recently updated:")
				for _, a := range ov.RecentlyUpdate {
					day := a.DataUpdatedAt
					if len(day) >= 10 {
						day = day[:10]
					}
					fmt.Fprintf(w, "    %s  %s  %s\n", terminalText(w, a.ID), day, terminalText(w, truncate(a.Name, 60)))
				}
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&flagTop, "top", 5, "How many categories, tags and datasets to list per section (1-100)")
	cmd.Flags().IntVar(&flagMaxScan, "max-scan", 1000, "Maximum datasets to scan for the stale share, least recently updated first")
	cmd.Flags().StringVar(&flagOlderThan, "older-than", "365d", "Data age that counts as stale, e.g. 365d, 8w, 1y")
	return cmd
}
