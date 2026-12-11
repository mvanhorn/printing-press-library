// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newNovelLineageCmd(flags *rootFlags) *cobra.Command {
	var flagMax int

	cmd := &cobra.Command{
		Use:   "lineage <id>",
		Short: "Resolve a filtered view or chart to its parent dataset and list the views derived from a dataset",
		Long: `Show where a catalog asset sits in its derivation tree: the parent dataset(s) it is built from, and the views, maps and charts derived from it.

Run SODA queries against the parent dataset, not a filtered view.`,
		Example:     "  socrata-discovery-pp-cli lineage ijzp-q8t2 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "id=ijzp-q8t2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if done, err := requireArgsOrHelp(cmd, flags, args, 1, "a 4x4 asset id"); done {
				return err
			}
			ids, err := normalizeAssetIDs(args[:1])
			if err != nil {
				return usageErr(err)
			}
			if len(ids) != 1 {
				return usageErr(fmt.Errorf("lineage takes exactly one 4x4 id"))
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("lineage takes exactly one 4x4 id, got %d", len(args)))
			}
			if err := validateMax("--max", flagMax); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "lineage")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			found, missing, err := fetchCatalogByIDs(ctx, c, ids)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(missing) > 0 {
				return notFoundErr(fmt.Errorf("not found in the catalog: %s", ids[0]))
			}
			asset := found[0]
			parents := []assetSummary{}
			var unresolved []string
			if len(asset.Resource.ParentFxf) > 0 {
				pids, perr := normalizeAssetIDs(asset.Resource.ParentFxf)
				if perr != nil {
					unresolved = append(unresolved, asset.Resource.ParentFxf...)
				} else if len(pids) > 0 {
					pf, pm, err := fetchCatalogByIDs(ctx, c, pids)
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					parents = summaries(pf)
					unresolved = pm
				}
			}
			children, total, truncated, err := fetchCatalog(ctx, c, map[string]string{"parent_ids": ids[0]}, flagMax)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			kids := summaries(children)
			if unresolved == nil {
				unresolved = []string{}
			}
			lineageRows := make([]map[string]any, 0, len(parents)+len(kids))
			for _, p := range parents {
				lineageRows = append(lineageRows, map[string]any{"relation": "parent", "id": p.ID, "name": p.Name, "type": p.Type, "domain": p.Domain})
			}
			for _, k := range kids {
				lineageRows = append(lineageRows, map[string]any{"relation": "child", "id": k.ID, "name": k.Name, "type": k.Type, "domain": k.Domain})
			}
			if handled, err := emitRows(cmd, flags, lineageRows); handled {
				return err
			}
			if wantsJSONOutput(cmd, flags) {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"asset":              summarize(asset),
					"is_derived":         len(asset.Resource.ParentFxf) > 0,
					"parents":            parents,
					"unresolved_parents": unresolved,
					"children_total":     total,
					"children_truncated": truncated,
					"children":           kids,
				}, flags)
			}
			w := cmd.OutOrStdout()
			for _, p := range parents {
				fmt.Fprintf(w, "%s  %s  [%s] (parent)\n", terminalText(w, p.ID), terminalText(w, truncate(p.Name, 60)), terminalText(w, p.Type))
			}
			for _, id := range unresolved {
				fmt.Fprintf(w, "%s  (parent not visible in the public catalog)\n", terminalText(w, id))
			}
			indent := ""
			if len(parents)+len(unresolved) > 0 {
				indent = "  └─ "
			}
			a := summarize(asset)
			fmt.Fprintf(w, "%s%s  %s  [%s] (%s)\n", indent, terminalText(w, a.ID), terminalText(w, truncate(a.Name, 60)), terminalText(w, a.Type), terminalText(w, a.Domain))
			pad := strings.Repeat(" ", len([]rune(indent)))
			for _, k := range kids {
				fmt.Fprintf(w, "%s  ├─ %s  %s  [%s]\n", pad, terminalText(w, k.ID), terminalText(w, truncate(k.Name, 60)), terminalText(w, k.Type))
			}
			if truncated {
				fmt.Fprintf(cmd.ErrOrStderr(), "\nShowing %d of %s derived assets; %s.\n", len(kids), totalLabel(total), moreHint(total))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&flagMax, "max", 100, "Maximum derived assets to list")
	return cmd
}
