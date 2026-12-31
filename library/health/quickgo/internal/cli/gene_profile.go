// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type geneProfileRow struct {
	Gene        string   `json:"gene"`
	Symbol      string   `json:"symbol"`
	Aspect      string   `json:"aspect"`
	GoID        string   `json:"go_id"`
	GoName      string   `json:"go_name"`
	Qualifier   string   `json:"qualifier"`
	Evidence    []string `json:"evidence"`
	Annotations int      `json:"annotations"`
	order       int
}

func newNovelGeneProfileCmd(flags *rootFlags) *cobra.Command {
	var flagFile, flagAspect string
	var flagMax int
	var flagTSV bool

	cmd := &cobra.Command{
		Use:   "profile [accession...]",
		Short: "See every GO annotation for one or many genes with term names filled in and grouped by aspect.",
		Long: "Use this command for the full, name-resolved GO annotations of one or more genes. " +
			"Do NOT use it for slim-level counts; use 'gene slim'. Do NOT use it for experimental vs electronic support counts; use 'gene evidence'.\n\n" +
			"Pages QuickGO annotation search per gene product, fills in the GO term names QuickGO returns as null, " +
			"and collapses duplicate rows into one line per gene, term and qualifier with the evidence codes that support it.",
		Example:     "  quickgo-pp-cli gene profile P04637 P38398 --agent\n  quickgo-pp-cli gene profile --file hits.txt --aspect biological_process --tsv",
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
			if err := qgCheckMax(flagMax); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "gene profile")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			var rows []geneProfileRow
			var goIDs []string
			for gi, id := range ids {
				params := map[string]string{"geneProductId": id}
				if flagAspect != "" {
					params["aspect"] = flagAspect
				}
				anns, total, err := qgAnnotations(ctx, c, params, flagMax)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				qgNoteTruncated(cmd, qgGeneKey(id)+": ", len(anns), total)
				idx := map[string]int{}
				var geneRows []geneProfileRow
				for _, a := range anns {
					key := a.GoID + "|" + a.Qualifier
					i, ok := idx[key]
					if !ok {
						geneRows = append(geneRows, geneProfileRow{Gene: qgGeneKey(a.GeneProductID), Symbol: a.Symbol, Aspect: a.GoAspect, GoID: a.GoID, Qualifier: a.Qualifier, order: gi})
						i = len(geneRows) - 1
						idx[key] = i
						goIDs = append(goIDs, a.GoID)
					}
					r := &geneRows[i]
					r.Annotations++
					if a.GoEvidence != "" && !containsString(r.Evidence, a.GoEvidence) {
						r.Evidence = append(r.Evidence, a.GoEvidence)
					}
				}
				rows = append(rows, geneRows...)
			}
			names, err := qgTermNames(ctx, c, goIDs)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			for i := range rows {
				rows[i].GoName = names[rows[i].GoID].Name
				sort.Strings(rows[i].Evidence)
			}
			sort.SliceStable(rows, func(i, j int) bool {
				if rows[i].order != rows[j].order {
					return rows[i].order < rows[j].order // keep input gene order
				}
				if rows[i].Aspect != rows[j].Aspect {
					return rows[i].Aspect < rows[j].Aspect
				}
				return rows[i].GoName < rows[j].GoName
			})
			if flagTSV {
				w := cmd.OutOrStdout()
				fmt.Fprintln(w, "gene\tsymbol\taspect\tgo_id\tgo_name\tqualifier\tevidence\tannotations")
				for _, r := range rows {
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\n", r.Gene, r.Symbol, r.Aspect, r.GoID, r.GoName, r.Qualifier, strings.Join(r.Evidence, ","), r.Annotations)
				}
				return nil
			}
			if rows == nil {
				rows = []geneProfileRow{}
			}
			return qgEmit(cmd, flags, rows)
		},
	}
	cmd.Flags().StringVar(&flagFile, "file", "", "File with one accession per line ('#' comments allowed)")
	cmd.Flags().StringVar(&flagAspect, "aspect", "", "Limit to aspects: biological_process, molecular_function, cellular_component (comma-separated)")
	cmd.Flags().IntVar(&flagMax, "max", 2000, "Maximum annotation rows fetched per gene (0 = all)")
	cmd.Flags().BoolVar(&flagTSV, "tsv", false, "Write tab-separated rows instead of JSON or a table")
	return cmd
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
