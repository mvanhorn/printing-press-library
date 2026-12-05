// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type targetDrugRow struct {
	MoleculeChEMBLID string   `json:"molecule_chembl_id"`
	ParentChEMBLID   string   `json:"parent_molecule_chembl_id"`
	Name             string   `json:"pref_name"`
	ActionType       string   `json:"action_type"`
	Mechanism        string   `json:"mechanism_of_action"`
	MaxPhase         *float64 `json:"max_phase"`
	FirstApproval    string   `json:"first_approval"`
}

type targetDrugsView struct {
	TargetChEMBLID string          `json:"target_chembl_id"`
	MatchedBy      string          `json:"matched_by,omitempty"`
	Drugs          []targetDrugRow `json:"drugs"`
	FetchFailures  []string        `json:"fetch_failures,omitempty"`
	Note           string          `json:"note,omitempty"`
}

func sortTargetDrugs(rows []targetDrugRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		pi, pj := -2.0, -2.0 // missing phase sorts below ChEMBL's -1 "unknown"
		if rows[i].MaxPhase != nil {
			pi = *rows[i].MaxPhase
		}
		if rows[j].MaxPhase != nil {
			pj = *rows[j].MaxPhase
		}
		if pi != pj {
			return pi > pj
		}
		if ai, aj := rows[i].FirstApproval, rows[j].FirstApproval; ai != aj {
			if ai == "" || aj == "" {
				return aj == "" // known approval years before unknown ones
			}
			return ai < aj
		}
		return rows[i].ParentChEMBLID < rows[j].ParentChEMBLID
	})
}

func newNovelTargetDrugsCmd(flags *rootFlags) *cobra.Command {
	var organism string
	var minPhase float64
	cmd := &cobra.Command{
		Use:   "drugs [target]",
		Short: "Approved and clinical drugs with a curated mechanism on a target",
		Long: "Use this command for drugs with a curated mechanism on a target. Do NOT use it for measured potency of research compounds; use 'target ligands' instead.\n\n" +
			"Reads ChEMBL mechanism records for the target and joins each drug's name, max phase and first approval year, sorted by phase then approval year.",
		Example: strings.Trim(`
  chembl-pp-cli target drugs CHEMBL203 --agent
  chembl-pp-cli target drugs EGFR --min-phase 4`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "target=CHEMBL203"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "target drugs")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a target ChEMBL ID, UniProt accession or gene symbol is required, e.g. target drugs CHEMBL203"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			tid, how, err := resolveTargetID(ctx, c, args[0], organism)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if tid == "" {
				return notFoundErr(fmt.Errorf("no ChEMBL target matches %q; try 'lookup resolve %s'", args[0], args[0]))
			}
			mechs, _, _, err := chemblScan(ctx, c, "/mechanism", "mechanisms", map[string]string{"target_chembl_id": tid}, 1000, 3)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			view := targetDrugsView{TargetChEMBLID: tid, Drugs: make([]targetDrugRow, 0)}
			if how != "chembl_id" {
				view.MatchedBy = how
			}
			seen := map[string]bool{}
			ids := []string{}
			for _, m := range mechs {
				parent := str(m["parent_molecule_chembl_id"])
				if parent == "" {
					parent = str(m["molecule_chembl_id"])
				}
				key := parent + "|" + str(m["action_type"])
				if seen[key] {
					continue
				}
				seen[key] = true
				view.Drugs = append(view.Drugs, targetDrugRow{MoleculeChEMBLID: str(m["molecule_chembl_id"]), ParentChEMBLID: parent, ActionType: str(m["action_type"]), Mechanism: str(m["mechanism_of_action"])})
				ids = append(ids, parent)
			}
			ids = uniqueSorted(ids)
			if len(ids) > 0 {
				mols, ferr := chemblSetFetch(ctx, c, "molecule", "molecules", "molecule_chembl_id", ids, "molecule_chembl_id,pref_name,max_phase,first_approval")
				if ferr != nil {
					view.FetchFailures = append(view.FetchFailures, "molecule details: "+ferr.Error())
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: molecule detail fetch failed; names and phases may be missing: %v\n", ferr)
				}
				for i := range view.Drugs {
					if m := mols[view.Drugs[i].ParentChEMBLID]; m != nil {
						view.Drugs[i].Name = str(m["pref_name"])
						view.Drugs[i].MaxPhase = optNum(m["max_phase"])
						view.Drugs[i].FirstApproval = str(m["first_approval"])
					}
				}
			}
			mechCount := len(view.Drugs)
			phaseFilterSkipped := minPhase > 0 && len(view.FetchFailures) > 0
			if phaseFilterSkipped {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: --min-phase not applied because molecule phases could not be fetched")
			}
			if minPhase > 0 && !phaseFilterSkipped {
				kept := make([]targetDrugRow, 0, len(view.Drugs))
				for _, d := range view.Drugs {
					if d.MaxPhase != nil && *d.MaxPhase >= minPhase {
						kept = append(kept, d)
					}
				}
				view.Drugs = kept
			}
			sortTargetDrugs(view.Drugs)
			switch {
			case len(view.Drugs) == 0 && mechCount > 0:
				view.Note = fmt.Sprintf("%d drug mechanisms on %s, but none at phase >= %g; lower --min-phase", mechCount, tid, minPhase)
			case len(view.Drugs) == 0:
				view.Note = fmt.Sprintf("no curated drug mechanisms on %s; for research compounds use 'target ligands %s'", tid, tid)
			case phaseFilterSkipped:
				view.Note = "molecule phases could not be fetched, so --min-phase was not applied"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Drugs) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			items := make([]map[string]any, 0, len(view.Drugs))
			for _, d := range view.Drugs {
				items = append(items, map[string]any{"drug": d.ParentChEMBLID, "name": d.Name, "action": d.ActionType, "phase": fmtOptNum(d.MaxPhase), "approved": d.FirstApproval})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	cmd.Flags().StringVar(&organism, "organism", "Homo sapiens", "Organism used when resolving a gene symbol")
	cmd.Flags().Float64Var(&minPhase, "min-phase", 0, "Only drugs at or above this max phase (4 = approved)")
	return cmd
}
