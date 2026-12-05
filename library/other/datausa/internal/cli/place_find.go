// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type placeFindView struct {
	Query          string         `json:"query"`
	Matches        []placeRef     `json:"matches"`
	FetchFailures  []levelFailure `json:"fetch_failures,omitempty"`
	LevelsSearched []string       `json:"levels_searched"`
}

func newNovelPlaceFindCmd(flags *rootFlags) *cobra.Command {
	var flagLevel string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "find [name]",
		Short: "Turn a place name like Seattle into Data USA geo IDs across Place, County, MSA, State, Congressional District and Nation levels in one call.",
		Long: strings.Trim(`
Search Data USA geography members by name across Place, County, MSA, State,
Congressional District and Nation levels in one call, ranked by exact match,
then "Name, ST" prefix match, then level (Place first).

Use this command to turn a place name into Data USA geo IDs across all geography levels. Do NOT use this command for non-geography members such as occupations or industries; use 'members' instead.`, "\n"),
		Example: strings.Trim(`
  datausa-pp-cli place find Seattle --agent
  datausa-pp-cli place find "King County" --level county
  datausa-pp-cli place find Texas --level state --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "name=Seattle"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "place find")
			}
			if len(args) == 0 || strings.TrimSpace(strings.Join(args, " ")) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a place name argument is required, e.g. 'place find Seattle'"))
			}
			if flagLimit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1"))
			}
			levels := geoLevels
			if flagLevel != "" {
				l, err := lookupGeoLevel(flagLevel)
				if err != nil {
					return usageErr(err)
				}
				levels = []geoLevel{l}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			query := strings.Join(args, " ")
			matches, failures := findPlaces(ctx, c, query, levels, flagLimit)
			if len(failures) == len(levels) {
				return apiErr(fmt.Errorf("every level search failed; first error: %s", failures[0].Error))
			}
			if len(failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d level searches failed; results cover the rest\n", len(failures), len(levels))
			}
			if len(matches) > flagLimit {
				matches = matches[:flagLimit]
			}
			view := placeFindView{Query: query, Matches: matches, FetchFailures: failures}
			for _, l := range levels {
				view.LevelsSearched = append(view.LevelsSearched, l.Name)
			}
			if view.Matches == nil {
				view.Matches = []placeRef{}
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := make([][]string, 0, len(matches))
				for _, m := range matches {
					rows = append(rows, []string{m.ID, m.Name, m.Level})
				}
				if err := flags.printTable(cmd, []string{"ID", "NAME", "LEVEL"}, rows); err != nil {
					return err
				}
			} else if err := flags.printJSON(cmd, view); err != nil {
				return err
			}
			if len(matches) == 0 {
				return notFoundErr(fmt.Errorf("no Data USA geography matches %q", query))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagLevel, "level", "", "Only search one geography level: place, county, msa, state, congressional-district or nation")
	cmd.Flags().IntVar(&flagLimit, "limit", 10, "Maximum matches to return")
	return cmd
}
