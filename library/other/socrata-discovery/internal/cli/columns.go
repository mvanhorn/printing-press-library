// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

type matchedColumn struct {
	Field string `json:"field"`
	Name  string `json:"name"`
	Type  string `json:"type"`
}

type columnMatch struct {
	assetSummary
	Matched []matchedColumn `json:"matched"`
}

func normalizeColumnKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer(" ", "_", "-", "_", ".", "_").Replace(s)
	return s
}

// matchColumns returns the asset's columns matching every wanted column, or
// nil when any wanted column is missing. Matching is case-insensitive on
// either the API field name or the display name.
func matchColumns(r catalogResult, wanted []string) []matchedColumn {
	res := r.Resource
	var out []matchedColumn
	for _, w := range wanted {
		key := normalizeColumnKey(w)
		found := false
		for i := range res.ColumnsFieldName {
			field := res.ColumnsFieldName[i]
			name := ""
			if i < len(res.ColumnsName) {
				name = res.ColumnsName[i]
			}
			if normalizeColumnKey(field) == key || normalizeColumnKey(name) == key {
				typ := ""
				if i < len(res.ColumnsDatatype) {
					typ = res.ColumnsDatatype[i]
				}
				out = append(out, matchedColumn{Field: field, Name: name, Type: typ})
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	return out
}

// fetchColumnCandidates queries the column filter, which matches display
// names. A field-style name such as primary_type is also tried as
// "primary type", and the two result sets are merged by asset id.
func fetchColumnCandidates(ctx context.Context, c catalogGetter, base map[string]string, column string, max int) ([]catalogResult, int, bool, error) {
	forms := []string{column}
	if spaced := strings.ReplaceAll(column, "_", " "); spaced != column {
		forms = append(forms, spaced)
	}
	seen := map[string]bool{}
	var out []catalogResult
	total := 0
	truncated := false
	for _, form := range forms {
		params := make(map[string]string, len(base)+1)
		for k, v := range base {
			params[k] = v
		}
		params["column_names"] = form
		results, t, trunc, err := fetchCatalog(ctx, c, params, max)
		if err != nil {
			return out, total, truncated, err
		}
		if t > total {
			total = t
		}
		truncated = truncated || trunc
		for _, r := range results {
			if !seen[r.Resource.ID] {
				seen[r.Resource.ID] = true
				out = append(out, r)
			}
		}
	}
	if len(out) > total {
		total = len(out)
	}
	return out, total, truncated, nil
}

func newNovelColumnsCmd(flags *rootFlags) *cobra.Command {
	var flagDomains, flagOnly string
	var flagMax, flagLimit int

	cmd := &cobra.Command{
		Use:   "columns <column> [column...]",
		Short: "Find datasets that contain every column you name, with matching field names and types, grouped by portal",
		Long: `Find catalog assets whose schema contains every named column. The server-side filter matches display names (a field-style name like primary_type is also tried as "primary type"); every column is then checked case-insensitively against field and display names.

Use this command to find datasets that carry given columns. Do NOT use this command to compare two known datasets; use 'joinable' instead.`,
		Example:     "  socrata-discovery-pp-cli columns latitude longitude --domains data.cityofchicago.org --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "column=latitude;--domains=data.cityofchicago.org"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if done, err := requireArgsOrHelp(cmd, flags, args, 1, "at least one column name"); done {
				return err
			}
			var wanted []string
			for _, a := range args {
				for _, p := range strings.Split(a, ",") {
					if strings.TrimSpace(p) != "" {
						wanted = append(wanted, strings.TrimSpace(p))
					}
				}
			}
			if len(wanted) == 0 {
				return usageErr(fmt.Errorf("column names must not be empty"))
			}
			if err := validateMax("--max", flagMax); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "columns")
			}
			params, err := catalogFilterParams(flagOnly, flagDomains)
			if err != nil {
				return err
			}
			// The API filters on one column's display name; the rest are
			// intersected locally against field and display names.
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			results, total, truncated, err := fetchColumnCandidates(ctx, c, params, wanted[0], flagMax)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(results) == 0 {
				return notFoundErr(fmt.Errorf("no catalog assets have a column named %q with these filters", wanted[0]))
			}
			var matches []columnMatch
			byDomain := map[string]int{}
			for _, r := range results {
				m := matchColumns(r, wanted)
				if m == nil {
					continue
				}
				matches = append(matches, columnMatch{assetSummary: summarize(r), Matched: m})
				byDomain[r.Metadata.Domain]++
			}
			sort.SliceStable(matches, func(i, j int) bool {
				if matches[i].Domain != matches[j].Domain {
					return byDomain[matches[i].Domain] > byDomain[matches[j].Domain] ||
						(byDomain[matches[i].Domain] == byDomain[matches[j].Domain] && matches[i].Domain < matches[j].Domain)
				}
				return matches[i].ViewsTotal > matches[j].ViewsTotal
			})
			matchCount := len(matches)
			if flagLimit > 0 && len(matches) > flagLimit {
				matches = matches[:flagLimit]
			}
			if matches == nil {
				matches = []columnMatch{}
			}
			if handled, err := emitRows(cmd, flags, matches); handled {
				return err
			}
			if wantsJSONOutput(cmd, flags) {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"columns":                   wanted,
					"candidates":                total,
					"candidates_is_lower_bound": totalIsLowerBound(total),
					"scanned":                   len(results),
					"truncated":                 truncated,
					"match_count":               matchCount,
					"by_portal":                 sortedCounts(byDomain, 0),
					"matches":                   matches,
				}, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%d assets contain %s (scanned %d of %s with %q)\n\n", matchCount, terminalText(w, strings.Join(wanted, " + ")), len(results), totalLabel(total), terminalText(w, wanted[0]))
			tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "PORTAL\tID\tNAME\tMATCHED")
			for _, m := range matches {
				var parts []string
				for _, mc := range m.Matched {
					parts = append(parts, mc.Field+":"+mc.Type)
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", terminalText(w, m.Domain), terminalText(w, m.ID), terminalText(w, truncate(m.Name, 50)), terminalText(w, strings.Join(parts, ", ")))
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			if truncated {
				fmt.Fprintf(cmd.ErrOrStderr(), "\nOnly %d of %s candidates were checked; %s.\n", len(results), totalLabel(total), moreHint(total))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagDomains, "domains", "", "Comma-separated portal domains to search, e.g. data.cityofchicago.org")
	cmd.Flags().StringVar(&flagOnly, "only", "dataset", "Comma-separated asset types to include")
	cmd.Flags().IntVar(&flagMax, "max", 1000, "Maximum candidates (assets with the first column) to check")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "Show only the first N matches (0 shows all)")
	return cmd
}
