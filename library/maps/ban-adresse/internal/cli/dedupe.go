// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type dedupeMember struct {
	Line   int               `json:"line"`
	Score  float64           `json:"result_score"`
	Fields map[string]string `json:"input"`
}

type dedupeGroup struct {
	BanID   string         `json:"ban_id"`
	Label   string         `json:"label"`
	Count   int            `json:"count"`
	Members []dedupeMember `json:"rows"`
}

type dedupeReport struct {
	File       string        `json:"file"`
	Rows       int           `json:"rows"`
	Geocoded   int           `json:"geocoded_above_floor"`
	Groups     []dedupeGroup `json:"duplicate_groups"`
	Duplicates int           `json:"duplicate_rows"`
	ChunksSent int           `json:"chunks_sent"`
	MinScore   float64       `json:"min_score"`
}

// groupDuplicates groups enriched rows by BAN identifier, keeping groups of 2+.
// enriched.Rows must align 1:1 with original.Rows (geocodeCSVChunked enforces
// this). Each member's input fields come from the original row: the geocoder
// overwrites input columns such as latitude/longitude in its response.
func groupDuplicates(enriched, original csvTable, minScore float64) ([]dedupeGroup, int) {
	byKey := map[string]*dedupeGroup{}
	order := make([]string, 0)
	above := 0
	for i, row := range enriched.Rows {
		key := strings.TrimSpace(enriched.get(row, "result_banId"))
		if key == "" {
			key = strings.TrimSpace(enriched.get(row, "result_id"))
		}
		score := parseFloatOr(enriched.get(row, "result_score"), 0)
		if key == "" || score < minScore || enriched.get(row, "result_status") != "ok" {
			continue
		}
		above++
		g, ok := byKey[key]
		if !ok {
			g = &dedupeGroup{BanID: key, Label: enriched.get(row, "result_label")}
			byKey[key] = g
			order = append(order, key)
		}
		input := map[string]string{}
		if i < len(original.Rows) {
			src := original.Rows[i]
			for j, h := range original.Header {
				if j < len(src) {
					input[h] = src[j]
				}
			}
		}
		g.Members = append(g.Members, dedupeMember{Line: enriched.lineOf(i), Score: score, Fields: input})
		g.Count++
	}
	groups := make([]dedupeGroup, 0)
	for _, k := range order {
		if byKey[k].Count > 1 {
			groups = append(groups, *byKey[k])
		}
	}
	sort.SliceStable(groups, func(a, b int) bool { return groups[a].Count > groups[b].Count })
	return groups, above
}

func newNovelDedupeCmd(flags *rootFlags) *cobra.Command {
	var columns, postcodeColumn, citycodeColumn string
	var minScore float64
	var chunkSize int

	cmd := &cobra.Command{
		Use:   "dedupe <addresses.csv>",
		Short: "Find rows in an address file that point to the same BAN address even when spelled differently.",
		Long: strings.Trim(`
Geocode a CSV of French addresses through the Base Adresse Nationale batch
endpoint and group the rows that resolve to the same BAN address identifier
(banId) with a score at or above --min-score. Only groups with two or more
rows are reported, largest first.

Use this command to find rows that are the same place. Do NOT use this command to judge match quality; use 'triage' instead.`, "\n"),
		Example: strings.Trim(`
  ban-adresse-pp-cli dedupe examples/sample-addresses.csv --columns adresse,ville --postcode-column cp
  ban-adresse-pp-cli dedupe customers.csv --columns adresse,cp,ville --min-score 0.8 --agent`, "\n"),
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
			if err := requireFiniteFlags(map[string]float64{"min-score": minScore}); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "dedupe")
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
			enriched, chunks, err := geocodeCSVChunked(cmd.Context(), c, in, csvGeocodeOptions{
				Columns: splitList(columns), PostcodeColumn: postcodeColumn, CitycodeColumn: citycodeColumn, ChunkSize: chunkSize,
			})
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			if enriched.index("result_status") < 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: the geocoder response had no result_* columns; no rows could be grouped")
			}
			groups, above := groupDuplicates(enriched, in, minScore)
			rep := dedupeReport{File: args[0], Rows: len(in.Rows), Geocoded: above, Groups: groups, ChunksSent: chunks, MinScore: minScore}
			for _, g := range groups {
				rep.Duplicates += g.Count - 1
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%d rows, %d geocoded at score >= %.2f, %d duplicate groups\n", rep.Rows, above, minScore, len(groups))
			for _, g := range groups {
				lines := make([]string, 0, len(g.Members))
				for _, m := range g.Members {
					lines = append(lines, fmt.Sprintf("%d", m.Line))
				}
				fmt.Fprintf(w, "  %s  x%d  lines %s\n", g.Label, g.Count, strings.Join(lines, ","))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&columns, "columns", "", "Columns concatenated into the address query (comma-separated), e.g. adresse,ville")
	cmd.Flags().StringVar(&postcodeColumn, "postcode-column", "", "Column holding a postal code used as a filter")
	cmd.Flags().StringVar(&citycodeColumn, "citycode-column", "", "Column holding an INSEE commune code used as a filter")
	cmd.Flags().Float64Var(&minScore, "min-score", 0.5, "Ignore matches below this score when grouping")
	cmd.Flags().IntVar(&chunkSize, "chunk-size", 2000, "Rows per /search/csv request")
	return cmd
}
