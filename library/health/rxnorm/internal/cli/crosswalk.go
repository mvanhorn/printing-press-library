// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type crosswalkRow struct {
	RxCUI string              `json:"rxcui"`
	Name  string              `json:"name,omitempty"`
	Codes map[string][]string `json:"codes"`
	Error string              `json:"error,omitempty"`
}

func newNovelCrosswalkCmd(flags *rootFlags) *cobra.Command {
	var file, sources string
	cmd := &cobra.Command{
		Use:   "crosswalk [rxcui...]",
		Short: "Map RXCUIs to their source codes such as VUID, MMSL, SNOMED CT, and ATC in one table.",
		Long: strings.Trim(`
Reads the CODES and NAMES property categories for each RXCUI and pivots them
into one row per concept, keyed by source vocabulary (ATC, DRUGBANK, MMSL_CODE,
SNOMEDCT, VUID, UNII_CODE, ...). Use --sources to keep only some vocabularies.`, "\n"),
		Example: strings.Trim(`
  rxnorm-pp-cli crosswalk 83367 617312 --agent
  rxnorm-pp-cli crosswalk --file rxcuis.txt --sources SNOMEDCT,VUID --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "rxcui=83367"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "crosswalk")
			}
			inputs, err := collectInputs(args, file, cmd.InOrStdin())
			if err != nil {
				return err
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("provide at least one RXCUI as an argument or via --file"))
			}
			keep := map[string]bool{}
			if sources != "" {
				keep = parseCSVSet(sources, nil)
			}
			c, err := rxnavClient(flags)
			if err != nil {
				return err
			}
			rows := make([]crosswalkRow, 0, len(inputs))
			for _, in := range inputs {
				rows = append(rows, func() crosswalkRow {
					// --timeout bounds each lookup, not the whole batch.
					ctx, cancel := boundCtx(cmd.Context(), flags)
					defer cancel()
					row := crosswalkRow{RxCUI: in, Codes: map[string][]string{}}
					if !isAllDigits(in) {
						row.Error = "RXCUI must be numeric"
						return row
					}
					var resp struct {
						G struct {
							P []struct {
								Cat   string `json:"propCategory"`
								Name  string `json:"propName"`
								Value string `json:"propValue"`
							} `json:"propConcept"`
						} `json:"propConceptGroup"`
					}
					if err := rxGet(ctx, c, "/rxcui/"+in+"/allProperties.json", map[string]string{"prop": "codes names"}, &resp); err != nil {
						row.Error = err.Error()
						return row
					}
					for _, p := range resp.G.P {
						switch p.Cat {
						case "NAMES":
							if p.Name == "RxNorm Name" && row.Name == "" {
								row.Name = p.Value
							}
						case "CODES":
							if p.Name == "RxCUI" {
								continue
							}
							if len(keep) > 0 && !keep[strings.ToUpper(p.Name)] {
								continue
							}
							row.Codes[p.Name] = append(row.Codes[p.Name], p.Value)
						}
					}
					if len(resp.G.P) == 0 {
						row.Error = "RXCUI not found or has no codes"
					}
					return row
				}())
			}
			errs := make([]string, 0, len(rows))
			for _, r := range rows {
				errs = append(errs, r.Error)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				t := [][]string{}
				for _, r := range rows {
					keys := make([]string, 0, len(r.Codes))
					for k := range r.Codes {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					if len(keys) == 0 {
						t = append(t, []string{r.RxCUI, r.Name, "", "", r.Error})
					}
					for _, k := range keys {
						t = append(t, []string{r.RxCUI, r.Name, k, strings.Join(r.Codes[k], " "), r.Error})
					}
				}
				if err := flags.printTable(cmd, []string{"RXCUI", "NAME", "SOURCE", "CODES", "ERROR"}, t); err != nil {
					return err
				}
				return allRowsFailed(errs)
			}
			if err := printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "error"); err != nil {
				return err
			}
			return allRowsFailed(errs)
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Read one RXCUI per line from this file ('-' for stdin)")
	cmd.Flags().StringVar(&sources, "sources", "", "Comma-separated source vocabularies to keep (e.g. SNOMEDCT,VUID,ATC)")
	return cmd
}
