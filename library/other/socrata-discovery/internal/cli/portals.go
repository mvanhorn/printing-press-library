// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

type portalGroup struct {
	Domain        string       `json:"domain"`
	Count         int          `json:"count"`
	ViewsTotal    int64        `json:"views_total"`
	LatestUpdate  string       `json:"latest_data_update,omitempty"`
	TopAsset      assetSummary `json:"top_asset"`
	officialCount int
}

// groupByPortal groups catalog hits by portal domain, ordered by match count.
func groupByPortal(results []catalogResult) []portalGroup {
	groups := map[string]*portalGroup{}
	for _, r := range results {
		d := r.Metadata.Domain
		if d == "" {
			d = "(unknown)"
		}
		g, ok := groups[d]
		if !ok {
			g = &portalGroup{Domain: d, TopAsset: summarize(r)}
			groups[d] = g
		}
		g.Count++
		views := int64(r.Resource.PageViews.Total)
		g.ViewsTotal += views
		if views > g.TopAsset.ViewsTotal {
			g.TopAsset = summarize(r)
		}
		if t, ok := dataUpdated(r); ok {
			ts := t.UTC().Format("2006-01-02T15:04:05Z")
			if ts > g.LatestUpdate {
				g.LatestUpdate = ts
			}
		}
	}
	out := make([]portalGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		if out[i].ViewsTotal != out[j].ViewsTotal {
			return out[i].ViewsTotal > out[j].ViewsTotal
		}
		return out[i].Domain < out[j].Domain
	})
	return out
}

func newNovelPortalsCmd(flags *rootFlags) *cobra.Command {
	var flagOnly, flagDomains, flagCategories, flagProvenance string
	var flagMax, flagLimit int

	cmd := &cobra.Command{
		Use:   "portals <query>",
		Short: "See which city, state and federal portals publish a topic, with a count, the most-viewed asset and the latest update for each",
		Long: `Search every Socrata portal's catalog for a topic and group the matches by portal.

Use this command to see which portals publish a topic. Do NOT use this command for a flat ranked list of assets; use 'assets list' instead.`,
		Example:     "  socrata-discovery-pp-cli portals 'building permits' --only dataset --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "query=eviction;--only=dataset"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if done, err := requireArgsOrHelp(cmd, flags, args, 1, "a topic query"); done {
				return err
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				return usageErr(fmt.Errorf("topic query must not be empty"))
			}
			if err := validateMax("--max", flagMax); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "portals")
			}
			params, err := catalogFilterParams(flagOnly, flagDomains)
			if err != nil {
				return err
			}
			params["q"] = query
			if flagCategories != "" {
				params["categories"] = flagCategories
			}
			if flagProvenance != "" {
				params["provenance"] = flagProvenance
			}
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
			groups := groupByPortal(results)
			portalCount := len(groups)
			if flagLimit > 0 && len(groups) > flagLimit {
				groups = groups[:flagLimit]
			}
			if handled, err := emitRows(cmd, flags, groups); handled {
				return err
			}
			if wantsJSONOutput(cmd, flags) {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"query":         query,
					"total_matches": total,
					// resultSetSize is capped at 10000.
					"total_is_lower_bound": totalIsLowerBound(total),
					"scanned":              len(results),
					"truncated":            truncated,
					"portal_count":         portalCount,
					"portals":              groups,
				}, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%d portals publish %q (scanned %d of %s matches)\n\n", portalCount, terminalText(w, query), len(results), totalLabel(total))
			tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "PORTAL\tMATCHES\tLATEST DATA\tTOP ASSET")
			for _, g := range groups {
				latest := g.LatestUpdate
				if len(latest) >= 10 {
					latest = latest[:10]
				}
				fmt.Fprintf(tw, "%s\t%d\t%s\t%s (%s)\n", terminalText(w, g.Domain), g.Count, latest, terminalText(w, truncate(g.TopAsset.Name, 60)), terminalText(w, g.TopAsset.ID))
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			if truncated {
				fmt.Fprintf(cmd.ErrOrStderr(), "\nOnly the first %d of %s matches were grouped; %s.\n", len(results), totalLabel(total), moreHint(total))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagOnly, "only", "", "Comma-separated asset types to include, e.g. dataset or dataset,map")
	cmd.Flags().StringVar(&flagDomains, "domains", "", "Comma-separated portal domains to limit the search to")
	cmd.Flags().StringVar(&flagCategories, "categories", "", "Category to match, e.g. Public Safety")
	cmd.Flags().StringVar(&flagProvenance, "provenance", "", "official or community")
	cmd.Flags().IntVar(&flagMax, "max", 500, "Maximum matches to scan before grouping (API window caps at 10000)")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "Show only the top N portals (0 shows all)")
	return cmd
}
