// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/internal/cliutil"
)

type relatedItem struct {
	ObjectSummary
	MatchedBy []string `json:"matched_by"`
}

type relatedView struct {
	Source        ObjectSummary  `json:"source"`
	Items         []relatedItem  `json:"items"`
	FetchFailures []FetchFailure `json:"fetch_failures,omitempty"`
	Note          string         `json:"note,omitempty"`
}

func newNovelObjectRelatedCmd(flags *rootFlags) *cobra.Command {
	var by string
	var limit, maxSets, concurrency int
	cmd := &cobra.Command{
		Use:   "related [object-number-or-id]",
		Short: "Find objects that share a maker or a curated set with a given object, tagged with why they match",
		Long: "Resolve one object, then search by each of its makers and sets, dedupe, and return hydrated rows tagged with the match reason. " +
			"Use this command to find objects connected to one known object through a shared maker or set. " +
			"Do NOT use this command to list a maker's full body of work; use 'maker works' instead.",
		Example: strings.Trim(`
  rijksmuseum-pp-cli object related SK-C-5 --by maker --limit 10 --agent
  rijksmuseum-pp-cli object related SK-A-2344 --by maker,set`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "ref=SK-C-5;--by=maker;--limit=3"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("exactly one object number or ID is required, e.g. SK-C-5"))
			}
			useMaker, useSet := false, false
			for _, b := range strings.Split(by, ",") {
				switch strings.TrimSpace(b) {
				case "maker":
					useMaker = true
				case "set":
					useSet = true
				case "":
				default:
					return usageErr(fmt.Errorf("--by accepts maker and/or set, got %q", b))
				}
			}
			if !useMaker && !useSet {
				return usageErr(fmt.Errorf("--by needs maker, set, or maker,set"))
			}
			if limit < 1 {
				return usageErr(fmt.Errorf("--limit must be >= 1"))
			}
			if cliutil.IsDogfoodEnv() && limit > 5 {
				limit = 5
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "object related")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			id, err := resolveObjectRef(ctx, c, args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			src, err := fetchObject(ctx, c, id)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			reasons := map[string][]string{}
			order := make([]string, 0)
			add := func(ids []string, reason string) {
				for _, x := range ids {
					if x == src.ID {
						continue
					}
					if _, ok := reasons[x]; !ok {
						order = append(order, x)
					}
					reasons[x] = append(reasons[x], reason)
				}
			}
			var failures []FetchFailure
			if useMaker {
				for _, mk := range src.Makers {
					if mk.Name == "" || strings.EqualFold(mk.Name, "anonymous") {
						continue
					}
					ids, _, _, err := searchIDs(ctx, c, map[string]string{"creator": mk.Name}, limit+1, relatedSearchPages(limit))
					if err != nil {
						failures = append(failures, FetchFailure{ID: "maker:" + mk.Name, Error: err.Error()})
						continue
					}
					add(ids, "maker:"+mk.Name)
				}
			}
			if useSet {
				for i, set := range src.Sets {
					if i >= maxSets {
						break
					}
					ids, _, _, err := searchIDs(ctx, c, map[string]string{"memberOfSetId": set}, limit+1, relatedSearchPages(limit))
					if err != nil {
						failures = append(failures, FetchFailure{ID: "set:" + set, Error: err.Error()})
						continue
					}
					add(ids, "set:"+set)
				}
			}
			if len(order) > limit {
				order = order[:limit]
			}
			rows, hf := hydrateObjects(ctx, c, order, concurrency)
			failures = append(failures, hf...)
			view := relatedView{Source: src, Items: make([]relatedItem, 0, len(rows)), FetchFailures: failures}
			for _, r := range rows {
				view.Items = append(view.Items, relatedItem{ObjectSummary: r, MatchedBy: reasons[r.ID]})
			}
			if len(view.Items) == 0 {
				view.Note = "no related objects found through the selected makers/sets"
			}
			if len(failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d lookups failed\n", len(failures))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Related to %s %s\n", src.ObjectNumber, src.Title)
			if len(view.Items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			table := make([]map[string]any, 0, len(view.Items))
			for _, it := range view.Items {
				m := objectRowMap(it.ObjectSummary)
				m["matched_by"] = strings.Join(it.MatchedBy, ", ")
				table = append(table, m)
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().StringVar(&by, "by", "maker", "Relation to follow: maker, set, or maker,set")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum related objects to return")
	cmd.Flags().IntVar(&maxSets, "max-sets", 3, "Maximum sets of the source object to search")
	cmd.Flags().IntVar(&concurrency, "concurrency", 6, "Parallel resolve calls")
	return cmd
}

// relatedSearchPages returns how many search pages a maker or set lookup may
// read: enough for limit+1 IDs (the source object can appear in the results).
func relatedSearchPages(limit int) int {
	return (limit + 1 + searchPageSize - 1) / searchPageSize
}
