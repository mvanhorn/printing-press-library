// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type rollupGroup struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type rollupView struct {
	By                 string        `json:"by"`
	Total              int           `json:"total"`
	Matched            int           `json:"matched"`
	Unmatched          int           `json:"unmatched"`
	Groups             []rollupGroup `json:"groups"`
	UnmatchedPostcodes []string      `json:"unmatched_postcodes"`
}

func newNovelRollupCmd(flags *rootFlags) *cobra.Command {
	var flagColumn string
	var flagBy string
	var flagPostcodes string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "rollup [file]",
		Short: "Count a list of postcodes per constituency, ward, LSOA, ICB, region or any other area field.",
		Long: strings.Trim(`
Count postcodes per administrative area. Reads a CSV (with a postcode column),
a one-per-line file, stdin ("-"), or --postcodes, looks them all up in bulk
(100 per request) and groups by the --by result field, e.g.
parliamentary_constituency_2024, admin_district, admin_ward, lsoa, msoa, region,
country, or a dotted path like codes.admin_district. Duplicate postcodes are
counted once per occurrence. Unrecognised or malformed postcodes are reported
separately and excluded from the group counts.

Use this command to count postcodes per administrative area. Do NOT use it to
add per-row columns; use 'enrich' instead.`, "\n"),
		Example: strings.Trim(`
  postcodes-io-pp-cli rollup --postcodes "SW1A 2AA,SW1A 1AA,EH1 2NG" --by region
  postcodes-io-pp-cli rollup signers.txt --by parliamentary_constituency_2024 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "--postcodes=SW1A2AA,SW1A1AA,EH12NG;--by=region",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rollup")
			}
			if (len(args) == 0) == (flagPostcodes == "") {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one of a file argument (or - for stdin) or --postcodes"))
			}
			if strings.TrimSpace(flagBy) == "" {
				return usageErr(fmt.Errorf("--by must name a postcode result field"))
			}
			var inputs []string
			if flagPostcodes != "" {
				inputs = splitList(flagPostcodes)
			} else {
				list, err := readPostcodeList(args[0], flagColumn)
				if err != nil {
					return err
				}
				inputs = list
			}
			view := rollupView{By: flagBy, Total: len(inputs), Groups: []rollupGroup{}, UnmatchedPostcodes: []string{}}
			var lookups []string
			for _, in := range inputs {
				if isWellFormedPostcode(in) {
					lookups = append(lookups, in)
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			found, err := bulkLookup(cmd.Context(), c, lookups)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			counts := map[string]int{}
			for _, in := range inputs {
				rec := found[in]
				if rec == nil {
					view.Unmatched++
					view.UnmatchedPostcodes = append(view.UnmatchedPostcodes, in)
					continue
				}
				view.Matched++
				val := fieldString(rec, flagBy)
				if val == "" {
					val = "(none)"
				}
				counts[val]++
			}
			for v, n := range counts {
				view.Groups = append(view.Groups, rollupGroup{Value: v, Count: n})
			}
			sort.Slice(view.Groups, func(i, j int) bool {
				if view.Groups[i].Count != view.Groups[j].Count {
					return view.Groups[i].Count > view.Groups[j].Count
				}
				return view.Groups[i].Value < view.Groups[j].Value
			})
			if flagLimit > 0 && len(view.Groups) > flagLimit {
				view.Groups = view.Groups[:flagLimit]
			}
			if view.Unmatched > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d postcodes were not recognised and are excluded from counts\n", view.Unmatched, view.Total)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := make([]map[string]any, 0, len(view.Groups))
				for _, g := range view.Groups {
					rows = append(rows, map[string]any{flagBy: g.Value, "count": g.Count})
				}
				if len(rows) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "no matched postcodes")
					return nil
				}
				return printAutoTable(cmd.OutOrStdout(), rows)
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&flagColumn, "column", "postcode", "CSV header of the postcode column when the file is a CSV")
	cmd.Flags().StringVar(&flagBy, "by", "admin_district", "Postcode result field to group by (e.g. parliamentary_constituency_2024, admin_ward, lsoa, region)")
	cmd.Flags().StringVar(&flagPostcodes, "postcodes", "", "Comma-separated postcodes instead of a file")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "Max groups to return, largest first (0 for all)")
	return cmd
}
