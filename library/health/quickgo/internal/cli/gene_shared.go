// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"sort"

	"github.com/spf13/cobra"
)

type geneSharedRow struct {
	GoID    string   `json:"go_id"`
	GoName  string   `json:"go_name"`
	Aspect  string   `json:"aspect"`
	Genes   int      `json:"genes"`
	Of      int      `json:"of"`
	Members []string `json:"members"`
}

func newNovelGeneSharedCmd(flags *rootFlags) *cobra.Command {
	var flagFile, flagAspect string
	var flagMin, flagMax int

	cmd := &cobra.Command{
		Use:   "shared [accession...]",
		Short: "Rank the GO terms shared by at least N genes in a set.",
		Long: "Fetches each gene's GO annotations, then counts how many genes in the set carry each term " +
			"(directly annotated terms only, not ancestors). Terms carried by at least --min genes are ranked by gene count. " +
			"This is a count-only overlap; it does not compute enrichment p-values.",
		Example:     "  quickgo-pp-cli gene shared P04637 P38398 Q00987 --min 2 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "mcp:read-flags": "file"},
		RunE: func(cmd *cobra.Command, args []string) error {
			ids, err := qgSplitIDs(args, flagFile)
			if err != nil {
				return usageErr(err)
			}
			ids = qgDedupeGenes(ids)
			if len(ids) < 2 {
				return usageErr(errMinTwoGenes(cmd))
			}
			if flagMin < 1 {
				flagMin = 1
			}
			if err := qgCheckMax(flagMax); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "gene shared")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			members := map[string][]string{}
			aspects := map[string]string{}
			for _, id := range ids {
				params := map[string]string{"geneProductId": id}
				if flagAspect != "" {
					params["aspect"] = flagAspect
				}
				anns, total, err := qgAnnotations(ctx, c, params, flagMax)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				qgNoteTruncated(cmd, qgGeneKey(id)+": ", len(anns), total)
				seen := map[string]bool{}
				for _, a := range anns {
					if qgIsNotQualifier(a.Qualifier) {
						continue
					}
					if seen[a.GoID] {
						continue
					}
					seen[a.GoID] = true
					members[a.GoID] = append(members[a.GoID], qgGeneKey(id))
					aspects[a.GoID] = a.GoAspect
				}
			}
			var shared []string
			for goID, m := range members {
				if len(m) >= flagMin {
					shared = append(shared, goID)
				}
			}
			names, err := qgTermNames(ctx, c, shared)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			rows := []geneSharedRow{}
			for _, goID := range shared {
				rows = append(rows, geneSharedRow{GoID: goID, GoName: names[goID].Name, Aspect: aspects[goID], Genes: len(members[goID]), Of: len(ids), Members: members[goID]})
			}
			sort.Slice(rows, func(i, j int) bool {
				if rows[i].Genes != rows[j].Genes {
					return rows[i].Genes > rows[j].Genes
				}
				return rows[i].GoID < rows[j].GoID
			})
			return qgEmit(cmd, flags, rows)
		},
	}
	cmd.Flags().StringVar(&flagFile, "file", "", "File with one accession per line ('#' comments allowed)")
	cmd.Flags().StringVar(&flagAspect, "aspect", "", "Limit to aspects: biological_process, molecular_function, cellular_component (comma-separated)")
	cmd.Flags().IntVar(&flagMin, "min", 2, "Minimum number of genes that must share a term")
	cmd.Flags().IntVar(&flagMax, "max", 2000, "Maximum annotation rows fetched per gene (0 = all)")
	return cmd
}
