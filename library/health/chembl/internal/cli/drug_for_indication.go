// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/chembl/internal/cliutil"

	"github.com/spf13/cobra"
)

type indicationDrugRow struct {
	ParentChEMBLID string   `json:"parent_molecule_chembl_id"`
	Name           string   `json:"pref_name"`
	MaxPhaseForInd float64  `json:"max_phase_for_indication"`
	Indications    []string `json:"matched_indications"`
	Mechanisms     []string `json:"mechanisms"`
	ActionTypes    []string `json:"action_types"`
}

type forIndicationView struct {
	Query          string              `json:"query"`
	Field          string              `json:"matched_field"`
	MatchMode      string              `json:"match_mode"`
	Drugs          []indicationDrugRow `json:"drugs"`
	ScannedRecords int                 `json:"scanned_indication_records"`
	TotalRecords   int                 `json:"total_indication_records"`
	FetchFailures  []string            `json:"fetch_failures,omitempty"`
	Note           string              `json:"note,omitempty"`
}

// collapseIndications folds indication rows into one row per parent molecule.
func collapseIndications(rows []map[string]any, termField string) []indicationDrugRow {
	by := map[string]*indicationDrugRow{}
	terms := map[string][]string{}
	for _, r := range rows {
		id := str(r["parent_molecule_chembl_id"])
		if id == "" {
			id = str(r["molecule_chembl_id"])
		}
		if id == "" {
			continue
		}
		d := by[id]
		if d == nil {
			d = &indicationDrugRow{ParentChEMBLID: id}
			by[id] = d
		}
		if p, ok := num(r["max_phase_for_ind"]); ok && p > d.MaxPhaseForInd {
			d.MaxPhaseForInd = p
		}
		terms[id] = append(terms[id], str(r[termField]))
	}
	out := make([]indicationDrugRow, 0, len(by))
	for id, d := range by {
		d.Indications = uniqueSorted(terms[id])
		d.Mechanisms = []string{}
		d.ActionTypes = []string{}
		out = append(out, *d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].MaxPhaseForInd != out[j].MaxPhaseForInd {
			return out[i].MaxPhaseForInd > out[j].MaxPhaseForInd
		}
		return out[i].ParentChEMBLID < out[j].ParentChEMBLID
	})
	return out
}

func newNovelDrugForIndicationCmd(flags *rootFlags) *cobra.Command {
	var minPhase float64
	var mesh, fuzzy bool
	var limit, maxScanPages int
	cmd := &cobra.Command{
		Use:   "for-indication [disease]",
		Short: "Drugs for a disease, one row per drug with highest phase and mechanism",
		Long: "Use this command to list drugs for a disease. Do NOT use it to find drugs for a protein target; use 'target drugs' instead.\n\n" +
			"Matches the disease name exactly (case-insensitive) against EFO terms, or MeSH headings with --mesh, so 'hypertension' does not pull in ocular or pulmonary hypertension. --fuzzy switches to substring matching; an exact query with no hits falls back to substring matching and says so in match_mode. Indication rows collapse to one per parent drug with drug names and mechanisms of action joined in.",
		Example: strings.Trim(`
  chembl-pp-cli drug for-indication hypertension --min-phase 4 --agent
  chembl-pp-cli drug for-indication 'Atrial Fibrillation' --mesh`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "disease=atrial fibrillation;--min-phase=4;--limit=10"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if minPhase < 0 {
				return usageErr(fmt.Errorf("--min-phase must be zero or more"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "drug for-indication")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a disease or indication is required, e.g. drug for-indication hypertension"))
			}
			if cliutil.IsDogfoodEnv() && maxScanPages > 1 {
				maxScanPages = 1
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			field := "efo_term"
			if mesh {
				field = "mesh_heading"
			}
			scan := func(op string) ([]map[string]any, int, int, error) {
				params := map[string]string{field + "__" + op: query, "order_by": "-max_phase_for_ind,drugind_id"}
				if minPhase > 0 {
					params["max_phase_for_ind__gte"] = fmt.Sprintf("%g", minPhase)
				}
				return chemblScan(ctx, c, "/drug_indication", "drug_indications", params, 1000, maxScanPages)
			}
			mode := "exact"
			if fuzzy {
				mode = "substring"
			}
			op := map[string]string{"exact": "iexact", "substring": "icontains"}[mode]
			rows, scanned, total, err := scan(op)
			if err == nil && len(rows) == 0 && !fuzzy {
				mode = "substring-fallback"
				rows, scanned, total, err = scan("icontains")
			}
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			drugs := collapseIndications(rows, field)
			if limit > 0 && len(drugs) > limit {
				drugs = drugs[:limit]
			}
			view := forIndicationView{Query: query, Field: field, MatchMode: mode, Drugs: drugs, ScannedRecords: scanned, TotalRecords: total}
			if len(drugs) > 0 {
				ids := make([]string, 0, len(drugs))
				for _, d := range drugs {
					ids = append(ids, d.ParentChEMBLID)
				}
				var mols map[string]map[string]any
				var mechs []map[string]any
				var ferr, merr error
				runParallel(
					func() {
						mols, ferr = chemblSetFetch(ctx, c, "molecule", "molecules", "molecule_chembl_id", ids, "molecule_chembl_id,pref_name")
					},
					func() {
						// Batch the __in filter: hundreds of IDs in one query string
						// make ChEMBL answer HTTP 400.
						for i := 0; i < len(ids) && merr == nil; i += 50 {
							end := i + 50
							if end > len(ids) {
								end = len(ids)
							}
							var part []map[string]any
							part, _, _, merr = chemblScan(ctx, c, "/mechanism", "mechanisms", map[string]string{"parent_molecule_chembl_id__in": strings.Join(ids[i:end], ","), "only": "parent_molecule_chembl_id,mechanism_of_action,action_type", "order_by": "mec_id"}, 1000, 2)
							mechs = append(mechs, part...)
						}
					},
				)
				if ferr != nil {
					view.FetchFailures = append(view.FetchFailures, "molecule names: "+ferr.Error())
				}
				if merr != nil {
					view.FetchFailures = append(view.FetchFailures, "mechanisms: "+merr.Error())
				}
				if len(view.FetchFailures) > 0 {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of 2 enrichment fetches failed; names or mechanisms may be missing\n", len(view.FetchFailures))
				}
				mm := map[string][]string{}
				ma := map[string][]string{}
				for _, m := range mechs {
					id := str(m["parent_molecule_chembl_id"])
					mm[id] = append(mm[id], str(m["mechanism_of_action"]))
					ma[id] = append(ma[id], str(m["action_type"]))
				}
				for i := range view.Drugs {
					id := view.Drugs[i].ParentChEMBLID
					if m := mols[id]; m != nil {
						view.Drugs[i].Name = str(m["pref_name"])
					}
					view.Drugs[i].Mechanisms = uniqueSorted(mm[id])
					view.Drugs[i].ActionTypes = uniqueSorted(ma[id])
				}
			}
			if len(drugs) == 0 {
				view.Note = fmt.Sprintf("no drug indications match %s %q; try --mesh or a broader term", field, query)
			} else if mode == "substring-fallback" {
				view.Note = fmt.Sprintf("no exact %s match for %q; showing substring matches", field, query)
			} else if scanned < total {
				view.Note = fmt.Sprintf("scanned %d of %d indication records; raise --max-scan-pages for full coverage", scanned, total)
			}
			if len(view.Drugs) == 0 {
				return notFoundErr(fmt.Errorf("%s", view.Note))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			items := make([]map[string]any, 0, len(view.Drugs))
			for _, d := range view.Drugs {
				items = append(items, map[string]any{"drug": d.ParentChEMBLID, "name": d.Name, "phase": d.MaxPhaseForInd, "mechanism": strings.Join(d.Mechanisms, "; ")})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	cmd.Flags().Float64Var(&minPhase, "min-phase", 0, "Only indications at or above this phase (4 = approved)")
	cmd.Flags().BoolVar(&mesh, "mesh", false, "Match MeSH headings instead of EFO terms")
	cmd.Flags().BoolVar(&fuzzy, "fuzzy", false, "Substring match instead of exact term match (broader, noisier)")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum drugs to return")
	cmd.Flags().IntVar(&maxScanPages, "max-scan-pages", 5, "Maximum 1000-row indication pages to scan")
	return cmd
}
