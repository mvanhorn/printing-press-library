// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

type batchSummary struct {
	Input    string         `json:"input"`
	Output   string         `json:"output"`
	Rows     int            `json:"rows"`
	Chunks   int            `json:"chunks_sent"`
	Statuses map[string]int `json:"result_status_counts"`
}

func newBatchCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "batch",
		Short: "Chunked batch geocoding for large CSV files",
		Example: strings.Trim(`
  ban-adresse-pp-cli batch geocode examples/sample-addresses.csv --columns adresse,ville --postcode-column cp --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newBatchGeocodeCmd(flags))
	return cmd
}

func statusCounts(t csvTable) map[string]int {
	counts := map[string]int{}
	for _, row := range t.Rows {
		s := strings.TrimSpace(t.get(row, "result_status"))
		if s == "" {
			s = "unknown"
		}
		counts[s]++
	}
	return counts
}

func newBatchGeocodeCmd(flags *rootFlags) *cobra.Command {
	var columns, postcodeColumn, citycodeColumn, output string
	var chunkSize int

	cmd := &cobra.Command{
		Use:   "geocode <addresses.csv>",
		Short: "Geocode a CSV of French addresses in chunks and write one merged enriched CSV",
		Long: strings.Trim(`
Split a CSV of French addresses into chunks of --chunk-size rows, send each
chunk to the Base Adresse Nationale /search/csv endpoint (paced by the
client rate limiter, 50 requests/second per IP upstream, 50 MB per file),
and merge the results into one CSV with the result_* columns appended.

With --output the CSV is written to that file and a summary is printed.
Without --output, the merged CSV goes to stdout, or JSON rows under --json
or --agent.`, "\n"),
		Example: strings.Trim(`
  ban-adresse-pp-cli batch geocode examples/sample-addresses.csv --columns adresse,ville --postcode-column cp --json
  ban-adresse-pp-cli batch geocode addresses.csv --columns adresse,cp,ville --chunk-size 5000 --output results.csv`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only": "true",
			// Reads a local CSV path; MCP runs in an empty sandbox dir, so hide it there.
			"mcp:hidden":     "true",
			"pp:data-source": "live",
			"pp:happy-args":  "file=examples/sample-addresses.csv;--columns=adresse,ville;--postcode-column=cp",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "batch geocode")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("an address CSV file argument is required"))
			}
			if chunkSize <= 0 {
				return usageErr(fmt.Errorf("--chunk-size must be positive"))
			}
			in, err := readCSVFile(args[0])
			if err != nil {
				return usageErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			merged, chunks, err := geocodeCSVChunked(cmd.Context(), c, in, csvGeocodeOptions{
				Columns: splitList(columns), PostcodeColumn: postcodeColumn, CitycodeColumn: citycodeColumn, ChunkSize: chunkSize,
			})
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			if output != "" {
				f, err := os.Create(output) // #nosec G304 -- output is the user-chosen --output path
				if err != nil {
					return err
				}
				werr := writeCSVTable(f, merged)
				cerr := f.Close()
				if werr != nil {
					return werr
				}
				if cerr != nil {
					return cerr
				}
				sum := batchSummary{Input: args[0], Output: output, Rows: len(merged.Rows), Chunks: chunks, Statuses: statusCounts(merged)}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), sum, flags)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "wrote %d rows to %s (%d chunks); statuses: %v\n", sum.Rows, output, chunks, sum.Statuses)
				return nil
			}
			if flags.asJSON || flags.agent || flags.selectFields != "" {
				return printJSONFiltered(cmd.OutOrStdout(), tableRecords(merged), flags)
			}
			return writeCSVTable(cmd.OutOrStdout(), merged)
		},
	}
	cmd.Flags().StringVar(&columns, "columns", "", "Columns concatenated into the address query (comma-separated), e.g. adresse,ville")
	cmd.Flags().StringVar(&postcodeColumn, "postcode-column", "", "Column holding a postal code used as a filter")
	cmd.Flags().StringVar(&citycodeColumn, "citycode-column", "", "Column holding an INSEE commune code used as a filter")
	cmd.Flags().IntVar(&chunkSize, "chunk-size", 2000, "Rows per /search/csv request")
	cmd.Flags().StringVarP(&output, "output", "o", "", "Write the merged CSV to this file instead of stdout")
	return cmd
}
