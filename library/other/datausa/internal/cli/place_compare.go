// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type placeCompareView struct {
	Measures      []string         `json:"measures"`
	Places        []*placeFacts    `json:"places"`
	Unresolved    []string         `json:"unresolved,omitempty"`
	FetchFailures []measureFailure `json:"fetch_failures,omitempty"`
}

func newNovelPlaceCompareCmd(flags *rootFlags) *cobra.Command {
	var flagMeasures string
	var flagLevel string

	cmd := &cobra.Command{
		Use:   "compare [names...]",
		Short: "Side-by-side table of headline measures for two or more places.",
		Long: strings.Trim(`
Resolve two or more places (names or GEOIDs), query each measure's cube once
per geography level for all of them, and join the rows on geo ID into one
side-by-side table.

Use this command to compare two or more places on the same measures. Do NOT use it for one place's profile ('place profile') or one place over time ('place trend').`, "\n"),
		Example: strings.Trim(`
  datausa-pp-cli place compare Seattle Portland Denver --agent
  datausa-pp-cli place compare "Austin, TX" "Raleigh, NC" --measures population,income
  datausa-pp-cli place compare California Texas --level state --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "a=Seattle;b=Denver"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) < 2 && !(dryRunOK(flags) && requiredInputWaived()) {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("give at least two places, e.g. 'place compare Seattle Denver'")))
			}
			if len(args) > 10 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("compare at most 10 places at once (got %d)", len(args))))
			}
			measures := headlineMeasures
			if strings.TrimSpace(flagMeasures) != "" {
				measures = nil
				seenMeasures := map[string]bool{}
				for _, name := range strings.Split(flagMeasures, ",") {
					m, err := lookupHeadline(name)
					if err != nil {
						return dryRunValidationErr(cmd, flags, usageErr(err))
					}
					if !seenMeasures[m.Key] {
						seenMeasures[m.Key] = true
						measures = append(measures, m)
					}
				}
			}
			if flagLevel != "" {
				if _, err := lookupGeoLevel(flagLevel); err != nil {
					return dryRunValidationErr(cmd, flags, usageErr(err))
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "place compare")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			var refs []placeRef
			var unresolved []string
			for _, a := range args {
				ref, err := resolvePlace(ctx, c, a, flagLevel)
				if err != nil {
					unresolved = append(unresolved, fmt.Sprintf("%s: %v", a, err))
					continue
				}
				dup := false
				for _, r := range refs {
					if r.ID == ref.ID {
						dup = true
					}
				}
				if !dup {
					refs = append(refs, ref)
				}
			}
			cancel()
			if len(refs) == 0 {
				return notFoundErr(fmt.Errorf("none of the places resolved: %s", strings.Join(unresolved, "; ")))
			}
			if len(unresolved) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d places did not resolve; see unresolved\n", len(unresolved), len(args))
			}
			facts, failures, err := collectFacts(cmd, flags, refs, measures)
			if err != nil {
				return err
			}
			levelCount := map[string]bool{}
			for _, r := range refs {
				levelCount[r.Level] = true
			}
			if len(failures) > 0 && len(failures) == len(measures)*len(levelCount) {
				return apiErr(fmt.Errorf("every measure query failed; first error: %s", failures[0].Error))
			}
			if len(failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d measure queries failed; see fetch_failures\n", len(failures))
			}
			view := placeCompareView{Places: facts, Unresolved: unresolved, FetchFailures: failures}
			for _, m := range measures {
				view.Measures = append(view.Measures, m.Key)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				headers := []string{"PLACE", "LEVEL"}
				for _, m := range measures {
					headers = append(headers, strings.ToUpper(m.Key))
				}
				rows := [][]string{}
				for _, f := range facts {
					row := []string{f.Name, f.Level}
					for _, m := range measures {
						if n, ok := f.numbers[m.Key]; ok {
							row = append(row, formatNumber(n))
						} else {
							row = append(row, "n/a")
						}
					}
					rows = append(rows, row)
				}
				return flags.printTable(cmd, headers, rows)
			}
			return flags.printJSON(cmd, view)
		},
	}
	cmd.Flags().StringVar(&flagMeasures, "measures", "", "Comma-separated measures to compare (default all): population, median_household_income, median_property_value, wage_gini")
	cmd.Flags().StringVar(&flagLevel, "level", "", "Resolve every name at one geography level: place, county, msa, state, congressional-district or nation")
	return cmd
}
