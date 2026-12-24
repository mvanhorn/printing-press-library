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
	LipinskiPass     *bool       `json:"lipinski_pass"`
	LipinskiVerdict  string      `json:"lipinski_verdict"`
	LipinskiFails    int         `json:"lipinski_violations"`
	VeberPass        *bool       `json:"veber_pass"`
	VeberVerdict     string      `json:"veber_verdict"`
	MissingInputs    []string    `json:"missing_inputs"`
	QED              string      `json:"qed_weighted"`
	ChEMBLRO5        string      `json:"chembl_num_ro5_violations"`
	Checks           []ruleCheck `json:"checks"`
	Note             string      `json:"note,omitempty"`
}

// assessDruglike applies Lipinski's rule of five (at most one violation
// passes) and Veber's oral-bioavailability rules to ChEMBL molecule properties.
// ChEMBL properties can be null independently. A missing input never counts as
// a pass: a rule set is "pass" only when every input is present, "fail" when
// the known values already decide it, and "unknown" otherwise (pass fields null).
func assessDruglike(id, name string, props map[string]any) druglikeRow {
	row := druglikeRow{MoleculeChEMBLID: id, Name: name, Checks: []ruleCheck{}, MissingInputs: []string{}, LipinskiVerdict: verdictUnknown, VeberVerdict: verdictUnknown}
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
	lipMissing, veberMissing := 0, 0
	for _, r := range rules {
		val, ok := num(props[r.field])
		if !ok {
			row.MissingInputs = append(row.MissingInputs, r.field)
			if r.lipinski {
				lipMissing++
			} else {
				veberMissing++
			}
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
	switch {
	case row.LipinskiFails > 1:
		row.LipinskiVerdict = verdictFail
	case lipMissing == 0:
		row.LipinskiVerdict = verdictPass
	}
	switch {
	case !veber:
		row.VeberVerdict = verdictFail
	case veberMissing == 0:
		row.VeberVerdict = verdictPass
	}
	row.LipinskiPass, row.VeberPass = verdictBool(row.LipinskiVerdict), verdictBool(row.VeberVerdict)
	if len(row.MissingInputs) > 0 {
		row.Note = "missing ChEMBL properties: " + strings.Join(row.MissingInputs, ", ") + "; affected rule sets are unknown unless already failed"
	}
	return row
}

const (
	verdictPass    = "pass"
	verdictFail    = "fail"
	verdictUnknown = "unknown"
)

// verdictBool maps a verdict to a nullable pass flag: nil means unknown.
func verdictBool(v string) *bool {
	switch v {
	case verdictPass:
		t := true
		return &t
	case verdictFail:
		f := false
		return &f
	}
	return nil
}

func newMoleculeDruglikeCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "druglike [molecule...]",
		Short: "Lipinski rule-of-five and Veber drug-likeness checks from ChEMBL properties",
		Long: "Fetches calculated properties for one or more molecules (ChEMBL IDs or names) and reports each Lipinski and Veber rule with its value, plus ChEMBL's QED score.\n" +
			"Lipinski passes with at most one violation; Veber needs rotatable bonds <= 10 and PSA <= 140.\n" +
			"A missing (null) property never counts as a pass: the rule set reports verdict \"unknown\" and a null pass flag unless the known values already fail it.",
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
					rows = append(rows, druglikeRow{MoleculeChEMBLID: id, Checks: []ruleCheck{}, MissingInputs: []string{}, LipinskiVerdict: verdictUnknown, VeberVerdict: verdictUnknown, Note: "molecule not returned by ChEMBL"})
					continue
				}
				rows = append(rows, assessDruglike(id, str(m["pref_name"]), nested(m, "molecule_properties")))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "note", "missing_inputs", "lipinski_verdict", "veber_verdict", "lipinski_pass", "veber_pass")
			}
			items := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				items = append(items, map[string]any{"molecule": r.MoleculeChEMBLID, "name": r.Name, "lipinski": r.LipinskiVerdict, "violations": r.LipinskiFails, "veber": r.VeberVerdict, "qed": r.QED})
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
