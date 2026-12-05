// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// qgEvidenceClasses are ECO root terms; counts use evidenceCodeUsage=descendants.
// pp:novel-static-reference ECO root IDs from the Evidence & Conclusion Ontology.
var qgEvidenceClasses = []struct{ Name, ECO string }{
	{"experimental", "ECO:0000006"},
	{"author_statement", "ECO:0000204"},
	{"curator_inference", "ECO:0000205"},
	{"electronic", "ECO:0000501"},
}

type geneEvidenceRow struct {
	Gene              string  `json:"gene"`
	Total             int     `json:"total"`
	Experimental      int     `json:"experimental"`
	AuthorStatement   int     `json:"author_statement"`
	CuratorInference  int     `json:"curator_inference"`
	Electronic        int     `json:"electronic"`
	Unclassified      int     `json:"unclassified"`
	ExperimentalShare float64 `json:"experimental_share"`
}

func newNovelGeneEvidenceCmd(flags *rootFlags) *cobra.Command {
	var flagFile, flagAspect string

	cmd := &cobra.Command{
		Use:   "evidence [accession...]",
		Short: "Count experimental, author, curator and electronic annotations per gene.",
		Long: "Use this command for how strongly a gene's annotations are supported. " +
			"Do NOT use it for the annotations themselves; use 'gene profile'.\n\n" +
			"Counts annotations under four ECO roots with descendants: experimental (ECO:0000006), " +
			"author statement (ECO:0000204), curator inference (ECO:0000205) and electronic/automatic (ECO:0000501). " +
			"Annotations under none of these roots (for example phylogenetic inference) are reported as unclassified. " +
			"Counts include NOT-qualified annotations, matching QuickGO's own hit totals.",
		Example:     "  quickgo-pp-cli gene evidence P04637 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "mcp:read-flags": "file"},
		RunE: func(cmd *cobra.Command, args []string) error {
			ids, err := qgSplitIDs(args, flagFile)
			if err != nil {
				return usageErr(err)
			}
			ids = qgDedupeGenes(ids)
			if err := qgRequireArgs(cmd, ids, "gene product accession"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "gene evidence")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			rows := []geneEvidenceRow{}
			for _, id := range ids {
				base := map[string]string{"geneProductId": id}
				if flagAspect != "" {
					base["aspect"] = flagAspect
				}
				total, err := qgAnnotationCount(ctx, c, base)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				row := geneEvidenceRow{Gene: qgGeneKey(id), Total: total}
				for _, cls := range qgEvidenceClasses {
					p := map[string]string{"evidenceCode": cls.ECO, "evidenceCodeUsage": "descendants"}
					for k, v := range base {
						p[k] = v
					}
					n, err := qgAnnotationCount(ctx, c, p)
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					switch cls.Name {
					case "experimental":
						row.Experimental = n
					case "author_statement":
						row.AuthorStatement = n
					case "curator_inference":
						row.CuratorInference = n
					case "electronic":
						row.Electronic = n
					}
				}
				if rest := total - row.Experimental - row.AuthorStatement - row.CuratorInference - row.Electronic; rest > 0 {
					row.Unclassified = rest
				}
				if total > 0 {
					row.ExperimentalShare = float64(int(float64(row.Experimental)/float64(total)*1000+0.5)) / 1000
				}
				rows = append(rows, row)
			}
			return qgEmit(cmd, flags, rows)
		},
	}
	cmd.Flags().StringVar(&flagFile, "file", "", "File with one accession per line ('#' comments allowed)")
	cmd.Flags().StringVar(&flagAspect, "aspect", "", "Limit to aspects: biological_process, molecular_function, cellular_component (comma-separated)")
	return cmd
}

func errMinTwoGenes(cmd *cobra.Command) error {
	return fmt.Errorf("at least two gene product accessions are required\nUsage: %s", cmd.UseLine())
}
