// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type ruleCheck struct {
	Rule   string  `json:"rule"`
	Value  float64 `json:"value"`
	Limit  float64 `json:"limit"`
	Passed bool    `json:"passed"`
}

type druglikeRow struct {
	MoleculeChEMBLID string      `json:"molecule_chembl_id"`
	Name             string      `json:"pref_name"`
	LipinskiPass     bool        `json:"lipinski_pass"`
	LipinskiFails    int         `json:"lipinski_violations"`
	VeberPass        bool        `json:"veber_pass"`
	QED              string      `json:"qed_weighted"`
	ChEMBLRO5        string      `json:"chembl_num_ro5_violations"`
	Checks           []ruleCheck `json:"checks"`
	Note             string      `json:"note,omitempty"`
}

// assessDruglike applies Lipinski's rule of five (at most one violation
// passes) and Veber's oral-bioavailability rules to ChEMBL molecule properties.
func assessDruglike(id, name string, props map[string]any) druglikeRow {
	row := druglikeRow{MoleculeChEMBLID: id, Name: name, Checks: []ruleCheck{}}
	if props == nil {
		row.Note = "no calculated properties (biologic or unparsable structure)"
		return row
	}
	row.QED, row.ChEMBLRO5 = str(props["qed_weighted"]), str(props["num_ro5_violations"])
	type rule struct {
		name, field string
		limit       float64
		lipinski    bool
	}
	rules := []rule{
		{"MW <= 500", "mw_freebase", 500, true},
		{"ALogP <= 5", "alogp", 5, true},
		{"HBD <= 5", "hbd", 5, true},
		{"HBA <= 10", "hba", 10, true},
		{"Rotatable bonds <= 10", "rtb", 10, false},
		{"PSA <= 140", "psa", 140, false},
	}
	veber := true
	for _, r := range rules {
		val, ok := num(props[r.field])
		if !ok {
			continue
		}
		pass := val <= r.limit
		row.Checks = append(row.Checks, ruleCheck{Rule: r.name, Value: val, Limit: r.limit, Passed: pass})
		if !pass {
			if r.lipinski {
				row.LipinskiFails++
			} else {
				veber = false
			}
		}
	}
	if len(row.Checks) == 0 {
		row.Note = "no computed properties in ChEMBL for this record; rules not assessed"
		return row
	}
	row.LipinskiPass = row.LipinskiFails <= 1
	row.VeberPass = veber
	return row
}

func newMoleculeDruglikeCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "druglike [molecule...]",
		Short: "Lipinski rule-of-five and Veber drug-likeness checks from ChEMBL properties",
		Long: "Fetches calculated properties for one or more molecules (ChEMBL IDs or names) and reports each Lipinski and Veber rule with its value, plus ChEMBL's QED score.\n" +
			"Lipinski passes with at most one violation; Veber needs rotatable bonds <= 10 and PSA <= 140.",
		Example: strings.Trim(`
  chembl-pp-cli molecule druglike CHEMBL25 CHEMBL941 --agent
  chembl-pp-cli molecule druglike atorvastatin`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "molecule=CHEMBL25"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "molecule druglike")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one molecule ChEMBL ID or name is required"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ids := make([]string, 0, len(args))
			for _, a := range args {
				id, _, err := resolveMoleculeID(ctx, c, a)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if id == "" {
					return notFoundErr(fmt.Errorf("no ChEMBL molecule matches %q", a))
				}
				ids = append(ids, id)
			}
			mols, err := chemblSetFetch(ctx, c, "molecule", "molecules", "molecule_chembl_id", ids, "molecule_chembl_id,pref_name,molecule_properties")
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			rows := make([]druglikeRow, 0, len(ids))
			for _, id := range ids {
				m := mols[id]
				if m == nil {
					rows = append(rows, druglikeRow{MoleculeChEMBLID: id, Checks: []ruleCheck{}, Note: "molecule not returned by ChEMBL"})
					continue
				}
				rows = append(rows, assessDruglike(id, str(m["pref_name"]), nested(m, "molecule_properties")))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			items := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				items = append(items, map[string]any{"molecule": r.MoleculeChEMBLID, "name": r.Name, "lipinski": r.LipinskiPass, "violations": r.LipinskiFails, "veber": r.VeberPass, "qed": r.QED})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	return cmd
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		if parent, _, err := root.Find([]string{"molecule"}); err == nil && parent != nil && parent.Name() == "molecule" {
			addNovelCommandIfAbsent(parent, newMoleculeDruglikeCmd(flags))
		}
	})
}
