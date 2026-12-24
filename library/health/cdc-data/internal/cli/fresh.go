// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: recently updated CDC datasets via the catalog API.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type freshDataset struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Category          string `json:"category"`
	DataUpdatedAt     string `json:"data_updated_at"`
	MetadataUpdatedAt string `json:"metadata_updated_at"`
	DataRefreshed     bool   `json:"data_refreshed"`
	Link              string `json:"link"`
}

// parseWindow accepts Go durations plus d (days) and w (weeks) suffixes.
func parseWindow(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	for suffix, unit := range map[string]time.Duration{"d": 24 * time.Hour, "w": 7 * 24 * time.Hour} {
		if strings.HasSuffix(s, suffix) {
			n, err := strconv.Atoi(strings.TrimSuffix(s, suffix))
			if err != nil || n <= 0 {
				return 0, fmt.Errorf("invalid window %q", s)
			}
			return time.Duration(n) * unit, nil
		}
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid window %q (use 7d, 2w or 36h)", s)
	}
	return d, nil
}

func newNovelFreshCmd(flags *rootFlags) *cobra.Command {
	var flagSince, flagCategory string
	var flagDataOnly bool
	var flagMaxPages int

	cmd := &cobra.Command{
		Use:   "fresh",
		Short: "List CDC datasets whose data changed recently, separated from metadata-only edits.",
		Long: "Use this command to see which CDC datasets changed data recently. data_refreshed is true when the rows changed inside the\n" +
			"window, false when only metadata (description, tags) was edited.\n" +
			"Do NOT use this command to find datasets by topic; use 'datasets' instead.",
		Example:     "  cdc-data-pp-cli fresh --since 7d --data-only\n  cdc-data-pp-cli fresh --since 2w --category NNDSS",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			window, err := parseWindow(flagSince)
			if err != nil {
				return usageErr(err)
			}
			if flagMaxPages < 1 {
				return usageErr(fmt.Errorf("--max-pages must be at least 1"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "fresh")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			reachedCutoff := false
			cutoff := time.Now().Add(-window)
			out := []freshDataset{}
			const pageSize = 100
			for page := 0; page < flagMaxPages; page++ {
				params := map[string]string{
					"domains": "data.cdc.gov", "search_context": "data.cdc.gov", "only": "dataset",
					"order": "updatedAt", "limit": strconv.Itoa(pageSize), "offset": strconv.Itoa(page * pageSize),
				}
				if flagCategory != "" {
					params["categories"] = flagCategory
				}
				var resp struct {
					Results []struct {
						Resource struct {
							ID                string `json:"id"`
							Name              string `json:"name"`
							DataUpdatedAt     string `json:"data_updated_at"`
							MetadataUpdatedAt string `json:"metadata_updated_at"`
							UpdatedAt         string `json:"updatedAt"`
						} `json:"resource"`
						Classification struct {
							DomainCategory string `json:"domain_category"`
						} `json:"classification"`
						Link string `json:"link"`
					} `json:"results"`
				}
				if err := getJSON(ctx, flags, "/api/catalog/v1", params, &resp); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				done := len(resp.Results) < pageSize
				for _, r := range resp.Results {
					updated, err := time.Parse(time.RFC3339, r.Resource.UpdatedAt)
					if err != nil {
						continue
					}
					if updated.Before(cutoff) {
						done = true
						break
					}
					dataAt, derr := time.Parse(time.RFC3339, r.Resource.DataUpdatedAt)
					refreshed := derr == nil && !dataAt.Before(cutoff)
					if flagDataOnly && !refreshed {
						continue
					}
					out = append(out, freshDataset{
						ID: r.Resource.ID, Name: r.Resource.Name, Category: r.Classification.DomainCategory,
						DataUpdatedAt: r.Resource.DataUpdatedAt, MetadataUpdatedAt: r.Resource.MetadataUpdatedAt,
						DataRefreshed: refreshed, Link: r.Link,
					})
				}
				if done {
					reachedCutoff = true
					break
				}
			}
			if !reachedCutoff {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: stopped after --max-pages %d before reaching the --since cutoff; results may be incomplete\n", flagMaxPages)
			}
			return emitNovel(cmd, flags, out)
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "7d", "Look-back window, e.g. 24h, 7d, 2w")
	cmd.Flags().StringVar(&flagCategory, "category", "", "Only datasets in this catalog category (see the categories command)")
	cmd.Flags().BoolVar(&flagDataOnly, "data-only", false, "Only datasets whose rows changed, not metadata-only edits")
	cmd.Flags().IntVar(&flagMaxPages, "max-pages", 10, "Max catalog pages (100 datasets each) to scan")
	return cmd
}
