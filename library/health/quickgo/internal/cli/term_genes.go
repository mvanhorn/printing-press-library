// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type termGeneRow struct {
	Term        string `json:"term"`
	Gene        string `json:"gene"`
	Symbol      string `json:"symbol"`
	TaxonID     int    `json:"taxon_id"`
	Terms       int    `json:"terms"`
	Annotations int    `json:"annotations"`
}

func newNovelTermGenesCmd(flags *rootFlags) *cobra.Command {
	var flagTaxon, flagEvidence, flagUsage string
	var flagMax int
	var flagReviewed bool

	cmd := &cobra.Command{
		Use:   "genes <GO-ID>",
		Short: "List the distinct genes annotated to a GO term and its descendants in a taxon.",
		Long: "Use this command for the distinct genes annotated to a term and its descendants. " +
			"Do NOT use it for raw annotation rows; use 'annotation search'.\n\n" +
			"Pages annotation search (goUsage=descendants by default), skips NOT-qualified rows, and collapses rows into one line per gene product " +
			"with the number of distinct supporting terms and annotations, ranked by annotation count. By default only reviewed (Swiss-Prot) proteins are counted; use --reviewed=false to include TrEMBL and non-protein gene products. QuickGO returns rows in accession order, so ranking is only complete when every row is scanned: --max caps rows scanned (0 = all) and a note on stderr says when the scan was truncated.",
		Example:     "  quickgo-pp-cli term genes GO:0008630 --taxon 9606 --agent\n  quickgo-pp-cli term genes GO:0008630 --taxon 9606 --evidence experimental",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "go-id=GO:0008630;--taxon=9606"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageErr(fmt.Errorf("a GO term ID is required\nUsage: %s", cmd.UseLine()))
			}
			params := map[string]string{"goId": strings.TrimSpace(args[0]), "goUsage": flagUsage}
			if flagTaxon != "" {
				params["taxonId"] = flagTaxon
			}
			if flagReviewed {
				params["geneProductType"], params["geneProductSubset"] = "protein", "Swiss-Prot"
			}
			switch strings.ToLower(flagEvidence) {
			case "", "any":
			case "experimental":
				params["evidenceCode"], params["evidenceCodeUsage"] = "ECO:0000006", "descendants"
			case "manual":
				params["evidenceCode"], params["evidenceCodeUsage"] = "ECO:0000352", "descendants"
			default:
				if !strings.HasPrefix(strings.ToUpper(flagEvidence), "ECO:") {
					return usageErr(fmt.Errorf("--evidence must be any, experimental, manual, or an ECO ID"))
				}
				params["evidenceCode"], params["evidenceCodeUsage"] = flagEvidence, "descendants"
			}
			if flagUsage != "descendants" && flagUsage != "exact" {
				return usageErr(fmt.Errorf("--go-usage must be descendants or exact"))
			}
			if err := qgCheckMax(flagMax); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "term genes")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			anns, total, err := qgAnnotations(cmd.Context(), c, params, flagMax)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			type agg struct {
				row   termGeneRow
				terms map[string]bool
			}
			byGene := map[string]*agg{}
			for _, a := range anns {
				if qgIsNotQualifier(a.Qualifier) {
					continue
				}
				g := byGene[a.GeneProductID]
				if g == nil {
					g = &agg{row: termGeneRow{Term: params["goId"], Gene: a.GeneProductID, Symbol: a.Symbol, TaxonID: a.TaxonID}, terms: map[string]bool{}}
					byGene[a.GeneProductID] = g
				}
				g.row.Annotations++
				g.terms[a.GoID] = true
			}
			rows := []termGeneRow{}
			for _, g := range byGene {
				g.row.Terms = len(g.terms)
				rows = append(rows, g.row)
			}
			sort.Slice(rows, func(i, j int) bool {
				if rows[i].Annotations != rows[j].Annotations {
					return rows[i].Annotations > rows[j].Annotations
				}
				return rows[i].Gene < rows[j].Gene
			})
			qgNoteTruncated(cmd, "", len(anns), total)
			return qgEmit(cmd, flags, rows)
		},
	}
	cmd.Flags().StringVar(&flagTaxon, "taxon", "", "NCBI taxon ID(s), comma-separated, e.g. 9606")
	cmd.Flags().StringVar(&flagEvidence, "evidence", "any", "Evidence filter: any, experimental, manual, or an ECO ID (descendants included)")
	cmd.Flags().StringVar(&flagUsage, "go-usage", "descendants", "How the term is matched: descendants or exact")
	cmd.Flags().IntVar(&flagMax, "max", 5000, "Maximum annotation rows scanned (0 = all); ranking is partial when truncated")
	cmd.Flags().BoolVar(&flagReviewed, "reviewed", true, "Only reviewed Swiss-Prot proteins")
	return cmd
}
