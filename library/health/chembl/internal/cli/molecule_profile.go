// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/chembl/internal/cliutil"

	"github.com/spf13/cobra"
)

type profileIndication struct {
	Term     string  `json:"efo_term"`
	MeSH     string  `json:"mesh_heading,omitempty"`
	MaxPhase float64 `json:"max_phase_for_indication"`
}

type profileMechanism struct {
	Mechanism  string `json:"mechanism_of_action"`
	ActionType string `json:"action_type"`
	TargetID   string `json:"target_chembl_id"`
}

type profileWarning struct {
	Class   string `json:"warning_class"`
	Type    string `json:"warning_type"`
	Country string `json:"warning_country,omitempty"`
	Year    string `json:"warning_year,omitempty"`
}

type moleculeProfileView struct {
	MoleculeChEMBLID string              `json:"molecule_chembl_id"`
	MatchedBy        string              `json:"matched_by,omitempty"`
	Name             string              `json:"pref_name"`
	MoleculeType     string              `json:"molecule_type"`
	MaxPhase         *float64            `json:"max_phase"`
	FirstApproval    string              `json:"first_approval"`
	ATC              []string            `json:"atc_classifications"`
	Formula          string              `json:"full_molformula"`
	MolWeight        *float64            `json:"mw_freebase"`
	ALogP            *float64            `json:"alogp"`
	RO5Violations    *float64            `json:"num_ro5_violations"`
	QED              *float64            `json:"qed_weighted"`
	SMILES           string              `json:"canonical_smiles"`
	InChIKey         string              `json:"standard_inchi_key"`
	Mechanisms       []profileMechanism  `json:"mechanisms"`
	Indications      []profileIndication `json:"indications"`
	IndicationCount  int                 `json:"indication_count"`
	Warnings         []profileWarning    `json:"warnings"`
	TopTargets       []targetRollup      `json:"top_targets"`
	TopTargetsScan   targetScanMeta      `json:"top_targets_scan"`
	FetchFailures    []string            `json:"fetch_failures,omitempty"`
}

func newNovelMoleculeProfileCmd(flags *rootFlags) *cobra.Command {
	var top, maxIndications int
	cmd := &cobra.Command{
		Use:   "profile [molecule]",
		Short: "One-call compound dossier: properties, approval, mechanisms, indications, warnings, top targets",
		Long: "Use this command for a full one-page summary of a single compound. Do NOT use it for a complete ranked target list; use 'molecule targets' instead.\n\n" +
			"Accepts a ChEMBL ID, InChIKey or name, resolves it to the parent molecule, and joins the molecule card with mechanisms, indications, safety warnings and the most potent targets by pChEMBL.",
		Example: strings.Trim(`
  chembl-pp-cli molecule profile CHEMBL25 --agent
  chembl-pp-cli molecule profile imatinib --select pref_name,max_phase,mechanisms,top_targets`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "molecule=CHEMBL25"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "molecule profile")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a molecule ChEMBL ID, InChIKey or name is required, e.g. molecule profile CHEMBL25"))
			}
			if top < 0 || maxIndications < 0 {
				return usageErr(fmt.Errorf("--top and --max-indications must be zero or more"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			molID, how, err := resolveMoleculeID(ctx, c, args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if molID == "" {
				return notFoundErr(fmt.Errorf("no ChEMBL molecule matches %q; try 'lookup resolve %s'", args[0], args[0]))
			}
			mol, err := chemblGetObject(ctx, c, "/molecule/"+molID, nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			v := moleculeProfileView{
				MoleculeChEMBLID: str(mol["molecule_chembl_id"]), Name: str(mol["pref_name"]), MoleculeType: str(mol["molecule_type"]),
				MaxPhase: optNum(mol["max_phase"]), FirstApproval: str(mol["first_approval"]), ATC: []string{},
				Mechanisms: []profileMechanism{}, Indications: []profileIndication{}, Warnings: []profileWarning{}, TopTargets: []targetRollup{},
			}
			if how != "chembl_id" {
				v.MatchedBy = how
			}
			if atc, ok := mol["atc_classifications"].([]any); ok {
				for _, a := range atc {
					v.ATC = append(v.ATC, str(a))
				}
			}
			if p := nested(mol, "molecule_properties"); p != nil {
				v.Formula, v.MolWeight, v.ALogP = str(p["full_molformula"]), optNum(p["mw_freebase"]), optNum(p["alogp"])
				v.RO5Violations, v.QED = optNum(p["num_ro5_violations"]), optNum(p["qed_weighted"])
			}
			if s := nested(mol, "molecule_structures"); s != nil {
				v.SMILES, v.InChIKey = str(s["canonical_smiles"]), str(s["standard_inchi_key"])
			}
			parent := parentOf(mol)
			pages := 2
			if cliutil.IsDogfoodEnv() {
				pages = 1
			}
			var mechs, inds, warns []map[string]any
			var indTotal int
			var tops []targetRollup
			var topScanned, topTotal int
			var mechErr, indErr, warnErr, topErr error
			runParallel(
				func() {
					mechs, _, mechErr = chemblPage(ctx, c, "/mechanism", "mechanisms", map[string]string{"parent_molecule_chembl_id": parent, "limit": "100"})
				},
				func() {
					inds, indTotal, indErr = chemblPage(ctx, c, "/drug_indication", "drug_indications", map[string]string{"parent_molecule_chembl_id": parent, "order_by": "-max_phase_for_ind", "limit": fmt.Sprint(maxIndications)})
				},
				func() {
					warns, _, warnErr = chemblPage(ctx, c, "/drug_warning", "drug_warnings", map[string]string{"parent_molecule_chembl_id": parent, "limit": "50"})
				},
				func() {
					tops, topScanned, topTotal, topErr = fetchMoleculeTargets(ctx, c, parent, nil, 0, pages, targetFilter{MinMeasurements: 1, Want: top})
				},
			)
			fail := func(what string, err error) {
				v.FetchFailures = append(v.FetchFailures, what+": "+err.Error())
			}
			if mechErr != nil {
				fail("mechanisms", mechErr)
			}
			for _, m := range mechs {
				v.Mechanisms = append(v.Mechanisms, profileMechanism{Mechanism: str(m["mechanism_of_action"]), ActionType: str(m["action_type"]), TargetID: str(m["target_chembl_id"])})
			}
			if indErr != nil {
				fail("indications", indErr)
			} else {
				v.IndicationCount = indTotal
			}
			for _, i := range inds {
				p, _ := num(i["max_phase_for_ind"])
				v.Indications = append(v.Indications, profileIndication{Term: str(i["efo_term"]), MeSH: str(i["mesh_heading"]), MaxPhase: p})
			}
			if warnErr != nil {
				fail("warnings", warnErr)
			}
			for _, w := range warns {
				v.Warnings = append(v.Warnings, profileWarning{Class: str(w["warning_class"]), Type: str(w["warning_type"]), Country: str(w["warning_country"]), Year: str(w["warning_year"])})
			}
			if topErr != nil {
				fail("top targets", topErr)
			} else {
				if top >= 0 && len(tops) > top {
					tops = tops[:top]
				}
				v.TopTargets = tops
				v.TopTargetsScan = newTargetScanMeta(topScanned, topTotal)
				if v.TopTargetsScan.Partial {
					fmt.Fprintf(cmd.ErrOrStderr(), "note: %s\n", v.TopTargetsScan.Note)
				}
			}
			if len(v.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of 4 dossier sections failed to load: %s\n", len(v.FetchFailures), strings.Join(v.FetchFailures, "; "))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), v, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s  %s  (%s)\n", v.MoleculeChEMBLID, v.Name, v.MoleculeType)
			fmt.Fprintf(w, "max phase %s, first approval %s, ATC %s\n", fmtOptNum(v.MaxPhase), v.FirstApproval, strings.Join(v.ATC, ","))
			fmt.Fprintf(w, "%s  MW %s  ALogP %s  Ro5 violations %s  QED %s\n", v.Formula, fmtOptNum(v.MolWeight), fmtOptNum(v.ALogP), fmtOptNum(v.RO5Violations), fmtOptNum(v.QED))
			fmt.Fprintln(w, "\nMechanisms:")
			for _, m := range v.Mechanisms {
				fmt.Fprintf(w, "  %s (%s) -> %s\n", m.Mechanism, m.ActionType, m.TargetID)
			}
			fmt.Fprintf(w, "\nIndications (%d total, top %d):\n", v.IndicationCount, len(v.Indications))
			for _, i := range v.Indications {
				fmt.Fprintf(w, "  phase %g  %s\n", i.MaxPhase, i.Term)
			}
			fmt.Fprintf(w, "\nWarnings: %d\n", len(v.Warnings))
			for _, x := range v.Warnings {
				fmt.Fprintf(w, "  %s (%s) %s\n", x.Class, x.Type, x.Country)
			}
			fmt.Fprintln(w, "\nTop protein targets by median pChEMBL:")
			if v.TopTargetsScan.Partial {
				fmt.Fprintf(w, "  (partial: %s)\n", v.TopTargetsScan.Note)
			}
			for _, t := range v.TopTargets {
				fmt.Fprintf(w, "  %.2f  %s  %s (%s)\n", t.MedianPChEMBL, t.TargetChEMBLID, t.TargetName, t.Organism)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&top, "top", 5, "Number of top targets to include")
	cmd.Flags().IntVar(&maxIndications, "max-indications", 15, "Maximum indications to include (highest phase first)")
	return cmd
}

// targetScanMeta records how much of a compound's activity data the top-target
// ranking saw. Partial is true when the scan cap stopped before total_count, so
// medians and measurement counts come from the most potent subset only.
type targetScanMeta struct {
	ScannedActivities int    `json:"scanned_activities"`
	TotalActivities   int    `json:"total_activities"`
	Partial           bool   `json:"partial"`
	Note              string `json:"note,omitempty"`
}

func newTargetScanMeta(scanned, total int) targetScanMeta {
	m := targetScanMeta{ScannedActivities: scanned, TotalActivities: total}
	if total > scanned {
		m.Partial = true
		m.Note = fmt.Sprintf("top_targets ranked from the %d most potent of %d activities; medians and counts are partial, use 'molecule targets --max-scan-pages' for full coverage", scanned, total)
	}
	return m
}
