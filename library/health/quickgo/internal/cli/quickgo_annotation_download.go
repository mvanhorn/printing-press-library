// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: QuickGO /annotation/downloadSearch returns GAF, GPAD or TSV text,
// which the generated JSON endpoint surface does not emit.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var qgDownloadFormats = map[string]string{
	"tsv":  "text/tsv",
	"gaf":  "text/gaf",
	"gpad": "text/gpad",
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		for _, c := range root.Commands() {
			if c.Name() == "annotation" {
				addNovelCommandIfAbsent(c, newAnnotationDownloadCmd(flags))
			}
		}
	})
}

func newAnnotationDownloadCmd(flags *rootFlags) *cobra.Command {
	var flagFormat, flagGeneProduct, flagGoID, flagGoUsage, flagAspect, flagTaxon, flagEvidence, flagFields string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "download",
		Short: "Download GO annotations as TSV, GAF or GPAD text",
		Long: "Streams QuickGO's annotation download (downloadSearch) to stdout in TSV, GAF 2.2 or GPAD format. With --json or --agent the text is wrapped as {format, rows, content}. " +
			"Use the same filters as 'annotation search'. At least one of --gene-product-id, --go-id or --taxon-id is required " +
			"so a download is never the whole GOA database.",
		Example:     "  quickgo-pp-cli annotation download --gene-product-id P04637 --format gaf --limit 100\n  quickgo-pp-cli annotation download --go-id GO:0006915 --go-usage descendants --taxon-id 9606 --format tsv",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			accept, ok := qgDownloadFormats[strings.ToLower(flagFormat)]
			if !ok {
				return usageErr(fmt.Errorf("--format must be tsv, gaf or gpad"))
			}
			if flagGeneProduct == "" && flagGoID == "" && flagTaxon == "" {
				return usageErr(fmt.Errorf("set at least one of --gene-product-id, --go-id or --taxon-id"))
			}
			if flagLimit < 1 || flagLimit > 50000 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 50000"))
			}
			params := map[string]string{"downloadLimit": strconv.Itoa(flagLimit)}
			for k, v := range map[string]string{"geneProductId": flagGeneProduct, "goId": flagGoID, "goUsage": flagGoUsage, "aspect": flagAspect, "taxonId": flagTaxon, "evidenceCode": flagEvidence, "selectedFields": flagFields} {
				if v != "" {
					params[k] = v
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "annotation download")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, err := c.GetWithHeaders(cmd.Context(), "/annotation/downloadSearch", params, map[string]string{"Accept": accept})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if flags.asJSON || flags.agent {
				text := string(data)
				lines := 0
				for _, l := range strings.Split(text, "\n") {
					if l != "" && !strings.HasPrefix(l, "!") {
						lines++
					}
				}
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"format": strings.ToLower(flagFormat), "rows": lines, "content": text}, flags)
			}
			_, err = cmd.OutOrStdout().Write(data)
			return err
		},
	}
	cmd.Flags().StringVar(&flagFormat, "format", "tsv", "Output format: tsv, gaf or gpad")
	cmd.Flags().StringVar(&flagGeneProduct, "gene-product-id", "", "Comma-separated gene product IDs, e.g. P04637")
	cmd.Flags().StringVar(&flagGoID, "go-id", "", "Comma-separated GO term IDs")
	cmd.Flags().StringVar(&flagGoUsage, "go-usage", "", "How --go-id is matched: exact, descendants or slim")
	cmd.Flags().StringVar(&flagAspect, "aspect", "", "Comma-separated aspects")
	cmd.Flags().StringVar(&flagTaxon, "taxon-id", "", "Comma-separated NCBI taxon IDs")
	cmd.Flags().StringVar(&flagEvidence, "evidence-code", "", "Comma-separated ECO evidence codes")
	cmd.Flags().StringVar(&flagFields, "selected-fields", "", "TSV only: comma-separated columns, e.g. geneProductId,symbol,goId,goName")
	cmd.Flags().IntVar(&flagLimit, "limit", 1000, "Maximum annotations to download (1-50000)")
	return cmd
}
