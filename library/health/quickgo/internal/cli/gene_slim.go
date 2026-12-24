// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// qgGenericSlim is the GO Consortium goslim_generic subset.
// pp:novel-static-reference goslim_generic, GO release 2026-07-26 (current.geneontology.org/ontology/subsets/goslim_generic.obo).
var qgGenericSlim = []string{
	"GO:0000228", "GO:0000278", "GO:0000910", "GO:0001618", "GO:0002181", "GO:0002376", "GO:0003012", "GO:0003013",
	"GO:0003014", "GO:0003016", "GO:0003677", "GO:0003723", "GO:0003774", "GO:0003824", "GO:0003924", "GO:0005198",
	"GO:0005215", "GO:0005576", "GO:0005618", "GO:0005634", "GO:0005635", "GO:0005654", "GO:0005694", "GO:0005730",
	"GO:0005739", "GO:0005764", "GO:0005768", "GO:0005773", "GO:0005777", "GO:0005783", "GO:0005794", "GO:0005811",
	"GO:0005815", "GO:0005829", "GO:0005840", "GO:0005856", "GO:0005886", "GO:0005929", "GO:0005975", "GO:0006091",
	"GO:0006260", "GO:0006281", "GO:0006310", "GO:0006325", "GO:0006351", "GO:0006355", "GO:0006399", "GO:0006457",
	"GO:0006520", "GO:0006575", "GO:0006629", "GO:0006766", "GO:0006790", "GO:0006886", "GO:0006913", "GO:0006914",
	"GO:0006954", "GO:0007005", "GO:0007010", "GO:0007018", "GO:0007031", "GO:0007040", "GO:0007059", "GO:0007155",
	"GO:0007163", "GO:0008092", "GO:0008289", "GO:0009101", "GO:0009536", "GO:0009579", "GO:0009975", "GO:0012501",
	"GO:0015979", "GO:0016071", "GO:0016073", "GO:0016192", "GO:0016209", "GO:0016491", "GO:0016740", "GO:0016787",
	"GO:0016829", "GO:0016853", "GO:0016874", "GO:0022414", "GO:0022600", "GO:0023052", "GO:0030154", "GO:0030163",
	"GO:0030198", "GO:0030312", "GO:0031012", "GO:0031047", "GO:0031386", "GO:0031410", "GO:0032200", "GO:0034330",
	"GO:0038024", "GO:0042060", "GO:0042254", "GO:0042393", "GO:0043226", "GO:0044183", "GO:0044782", "GO:0045182",
	"GO:0045735", "GO:0048018", "GO:0048856", "GO:0048870", "GO:0050877", "GO:0050886", "GO:0051604", "GO:0055085",
	"GO:0055086", "GO:0060089", "GO:0060090", "GO:0061007", "GO:0061024", "GO:0065003", "GO:0071554", "GO:0071941",
	"GO:0072659", "GO:0090729", "GO:0098542", "GO:0098631", "GO:0098754", "GO:0098772", "GO:0120274", "GO:0140013",
	"GO:0140014", "GO:0140053", "GO:0140096", "GO:0140097", "GO:0140098", "GO:0140104", "GO:0140110", "GO:0140223",
	"GO:0140299", "GO:0140313", "GO:0140657", "GO:1901135",
}

type geneSlimRow struct {
	Gene        string `json:"gene"`
	SlimID      string `json:"slim_id"`
	SlimName    string `json:"slim_name"`
	Aspect      string `json:"aspect"`
	Annotations int    `json:"annotations"`
	Terms       int    `json:"terms"`
}

func newNovelGeneSlimCmd(flags *rootFlags) *cobra.Command {
	var flagFile, flagSlimIDs, flagAspect string
	var flagMax int

	cmd := &cobra.Command{
		Use:   "slim [accession...]",
		Short: "Count each gene's annotations against the generic GO slim.",
		Long: "Use this command for coarse, slim-level counts per gene. " +
			"Do NOT use it for individual annotated terms; use 'gene profile'.\n\n" +
			"Runs QuickGO annotation search with goUsage=slim against the goslim_generic subset (or --slim-ids) " +
			"and counts, per gene and slim term (NOT-qualified annotations excluded), the annotations and distinct annotated terms that map up to it.",
		Example:     "  quickgo-pp-cli gene slim P04637 --agent\n  quickgo-pp-cli gene slim P04637 --slim-ids GO:0012501,GO:0003677",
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
			slim := qgGenericSlim
			if strings.TrimSpace(flagSlimIDs) != "" {
				slim, _ = qgSplitIDs([]string{flagSlimIDs}, "")
				if len(slim) == 0 {
					return usageErr(fmt.Errorf("--slim-ids must list at least one GO ID"))
				}
			}
			if err := qgCheckMax(flagMax); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "gene slim")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			type agg struct {
				anns  int
				terms map[string]bool
			}
			rows := []geneSlimRow{}
			var slimHit []string
			for _, id := range ids {
				params := map[string]string{"geneProductId": id, "goUsage": "slim", "goId": strings.Join(slim, ",")}
				if flagAspect != "" {
					params["aspect"] = flagAspect
				}
				anns, total, err := qgAnnotations(ctx, c, params, flagMax)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				counts := map[string]*agg{}
				qgNoteTruncated(cmd, qgGeneKey(id)+": ", len(anns), total)
				for _, a := range anns {
					if qgIsNotQualifier(a.Qualifier) {
						continue
					}
					for _, s := range a.SlimmedIDs {
						g := counts[s]
						if g == nil {
							g = &agg{terms: map[string]bool{}}
							counts[s] = g
						}
						g.anns++
						g.terms[a.GoID] = true
					}
				}
				var geneRows []geneSlimRow
				for s, g := range counts {
					geneRows = append(geneRows, geneSlimRow{Gene: qgGeneKey(id), SlimID: s, Annotations: g.anns, Terms: len(g.terms)})
					slimHit = append(slimHit, s)
				}
				sort.Slice(geneRows, func(i, j int) bool {
					if geneRows[i].Annotations != geneRows[j].Annotations {
						return geneRows[i].Annotations > geneRows[j].Annotations
					}
					return geneRows[i].SlimID < geneRows[j].SlimID
				})
				rows = append(rows, geneRows...)
			}
			names, err := qgTermNames(ctx, c, slimHit)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			for i := range rows {
				rows[i].SlimName = names[rows[i].SlimID].Name
				rows[i].Aspect = names[rows[i].SlimID].Aspect
			}
			return qgEmit(cmd, flags, rows)
		},
	}
	cmd.Flags().StringVar(&flagFile, "file", "", "File with one accession per line ('#' comments allowed)")
	cmd.Flags().StringVar(&flagSlimIDs, "slim-ids", "", "Comma-separated GO IDs to use as the slim instead of goslim_generic")
	cmd.Flags().StringVar(&flagAspect, "aspect", "", "Limit to aspects: biological_process, molecular_function, cellular_component (comma-separated)")
	cmd.Flags().IntVar(&flagMax, "max", 5000, "Maximum annotation rows fetched per gene (0 = all)")
	return cmd
}
