// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/internal/cliutil"
)

type makerWorksView struct {
	Maker         MakerSummary    `json:"maker"`
	TotalWorks    int             `json:"total_works"`
	Returned      int             `json:"returned"`
	Items         []ObjectSummary `json:"items"`
	FetchFailures []FetchFailure  `json:"fetch_failures,omitempty"`
	Note          string          `json:"note,omitempty"`
}

func newNovelMakerWorksCmd(flags *rootFlags) *cobra.Command {
	var limit, concurrency int
	var typ, sortBy string
	cmd := &cobra.Command{
		Use:   "works [maker-id-or-name]",
		Short: "List a maker's works in the collection with life dates in the header, sorted by date within the returned page",
		Long: "Resolve a maker (numeric ID or name), search the collection by that creator, and return hydrated rows. " +
			"Use this command to list every work by one maker given a maker PID or name. " +
			"Do NOT use this command for multi-filter searches that are not anchored on a maker; use 'collection rows' instead.",
		Example: strings.Trim(`
  rijksmuseum-pp-cli maker works 2103429 --limit 5 --agent
  rijksmuseum-pp-cli maker works "Johannes Vermeer" --type painting`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "maker=2103429;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "maker works")
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("one maker ID (e.g. 2103429) or name (e.g. \"Rembrandt van Rijn\") is required"))
			}
			if sortBy != "date" && sortBy != "relevance" {
				return usageErr(fmt.Errorf("--sort must be date or relevance"))
			}
			if limit < 1 {
				return usageErr(fmt.Errorf("--limit must be >= 1"))
			}
			if cliutil.IsDogfoodEnv() && limit > 5 {
				limit = 5
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			maker := MakerSummary{Name: args[0], Authorities: map[string]string{}}
			if isNumericID(args[0]) {
				maker, err = fetchMaker(ctx, c, args[0])
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
			}
			if maker.Name == "" {
				return notFoundErr(fmt.Errorf("maker %s has no name to search by", args[0]))
			}
			params := map[string]string{"creator": maker.Name}
			if typ != "" {
				params["type"] = typ
			}
			ids, total, _, err := searchIDs(ctx, c, params, limit, (limit+searchPageSize-1)/searchPageSize)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if total == 0 && typ == "" && !isNumericID(args[0]) {
				return notFoundErr(fmt.Errorf("no works found for maker name %q; try the surname alone or a numeric maker ID", args[0]))
			}
			rows, failures := hydrateObjects(ctx, c, ids, concurrency)
			if sortBy == "date" {
				sortObjectsByDate(rows)
			}
			if len(failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d resolves failed\n", len(failures), len(ids))
			}
			view := makerWorksView{Maker: maker, TotalWorks: total, Returned: len(rows), Items: rows, FetchFailures: failures}
			if total > len(rows) {
				view.Note = fmt.Sprintf("showing %d of %d works; raise --limit for more (sorting applies to the returned page only)", len(rows), total)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s", maker.Name)
			if maker.Born != "" || maker.Died != "" {
				fmt.Fprintf(cmd.OutOrStdout(), " (%s - %s)", maker.Born, maker.Died)
			}
			fmt.Fprintf(cmd.OutOrStdout(), ": %d works in the collection\n", total)
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No works found.")
				return nil
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				table = append(table, objectRowMap(r))
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum works to resolve and return")
	cmd.Flags().IntVar(&concurrency, "concurrency", 6, "Parallel resolve calls")
	cmd.Flags().StringVar(&typ, "type", "", "Restrict to an object type, e.g. painting, print, drawing")
	cmd.Flags().StringVar(&sortBy, "sort", "date", "Sort order: date or relevance (search order)")
	return cmd
}
