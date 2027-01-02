// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type ndcAuditRow struct {
	Input         string `json:"input"`
	NDC11         string `json:"ndc11,omitempty"`
	Valid         bool   `json:"format_valid"`
	Status        string `json:"status,omitempty"`
	RxCUI         string `json:"rxcui,omitempty"`
	ConceptName   string `json:"concept_name,omitempty"`
	ConceptStatus string `json:"concept_status,omitempty"`
	Labeler       string `json:"labeler,omitempty"`
	Packaging     string `json:"packaging,omitempty"`
	Error         string `json:"error,omitempty"`
}

func newNovelNdcAuditCmd(flags *rootFlags) *cobra.Command {
	var file string
	var noProps bool
	cmd := &cobra.Command{
		Use:   "audit [ndc...]",
		Short: "Normalize a list of NDCs in any format and report status, RXCUI, and labeler for each.",
		Long: strings.Trim(`
Use this command to check status and RXCUI mapping for lists of NDCs.
Do NOT use this command for RXCUI lists; use 'remap' instead.

Accepts 4-4-2, 5-3-2 and 5-4-1 hyphenated NDCs and 11-digit NDCs, converts each
to NDC11, then reports RxNav NDC status (ACTIVE, OBSOLETE, ALIEN, UNKNOWN), the
mapped RXCUI and concept, and labeler/packaging from NDC properties.`, "\n"),
		Example: strings.Trim(`
  rxnorm-pp-cli ndc audit 0071-0155-23 00069306030 --agent
  rxnorm-pp-cli ndc audit --file claims_ndcs.txt --csv`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "ndc=0071-0155-23"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "ndc audit")
			}
			inputs, err := collectInputs(args, file, cmd.InOrStdin())
			if err != nil {
				return err
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("provide at least one NDC as an argument or via --file"))
			}
			c, err := rxnavClient(flags)
			if err != nil {
				return err
			}
			rows := make([]ndcAuditRow, 0, len(inputs))
			for _, in := range inputs {
				rows = append(rows, func() ndcAuditRow {
					// --timeout bounds each lookup, not the whole batch.
					ctx, cancel := boundCtx(cmd.Context(), flags)
					defer cancel()
					row := ndcAuditRow{Input: in}
					ndc, err := normalizeNDC(in)
					if err != nil {
						row.Error = err.Error()
						return row
					}
					row.NDC11, row.Valid = ndc, true
					var st struct {
						NDCStatus struct {
							Status        string `json:"status"`
							RxCUI         string `json:"rxcui"`
							ConceptName   string `json:"conceptName"`
							ConceptStatus string `json:"conceptStatus"`
						} `json:"ndcStatus"`
					}
					if err := rxGet(ctx, c, "/ndcstatus.json", map[string]string{"ndc": ndc}, &st); err != nil {
						row.Error = err.Error()
						return row
					}
					row.Status, row.RxCUI, row.ConceptName, row.ConceptStatus = st.NDCStatus.Status, st.NDCStatus.RxCUI, st.NDCStatus.ConceptName, st.NDCStatus.ConceptStatus
					if !noProps && row.Status != "" && row.Status != "UNKNOWN" {
						var pr struct {
							List struct {
								Prop []struct {
									Packaging struct {
										Packaging []string `json:"packaging"`
									} `json:"packagingList"`
									Concepts struct {
										Concept []struct {
											Name  string `json:"propName"`
											Value string `json:"propValue"`
										} `json:"propertyConcept"`
									} `json:"propertyConceptList"`
								} `json:"ndcProperty"`
							} `json:"ndcPropertyList"`
						}
						if err := rxGet(ctx, c, "/ndcproperties.json", map[string]string{"id": ndc, "ndcstatus": "all"}, &pr); err != nil {
							row.Error = "ndc properties lookup failed: " + err.Error()
						} else if len(pr.List.Prop) > 0 {
							p := pr.List.Prop[0]
							for _, kv := range p.Concepts.Concept {
								if kv.Name == "LABELER" {
									row.Labeler = kv.Value
								}
							}
							row.Packaging = strings.Join(p.Packaging.Packaging, "; ")
						}
					}
					return row
				}())
			}
			errs := make([]string, 0, len(rows))
			for _, r := range rows {
				errs = append(errs, r.Error)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				t := make([][]string, 0, len(rows))
				for _, r := range rows {
					t = append(t, []string{r.Input, r.NDC11, r.Status, r.RxCUI, r.ConceptName, r.Labeler, r.Error})
				}
				if err := flags.printTable(cmd, []string{"INPUT", "NDC11", "STATUS", "RXCUI", "CONCEPT", "LABELER", "ERROR"}, t); err != nil {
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
	cmd.Flags().StringVar(&file, "file", "", "Read one NDC per line from this file ('-' for stdin)")
	cmd.Flags().BoolVar(&noProps, "no-properties", false, "Skip labeler/packaging lookups (one request per NDC instead of two)")
	return cmd
}
