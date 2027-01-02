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

type ligandRow struct {
	MoleculeChEMBLID string   `json:"molecule_chembl_id"`
	Name             string   `json:"pref_name"`
	BestPChEMBL      float64  `json:"best_pchembl"`
	Measurements     int      `json:"n_measurements"`
	StandardTypes    []string `json:"standard_types"`
	MaxPhase         *float64 `json:"max_phase"`
	MolWeight        *float64 `json:"mw_freebase"`
	ALogP            *float64 `json:"alogp"`
	QED              *float64 `json:"qed_weighted"`
}

type targetLigandsView struct {
	TargetChEMBLID    string      `json:"target_chembl_id"`
	MatchedBy         string      `json:"matched_by,omitempty"`
	MinPChEMBL        float64     `json:"min_pchembl"`
	Ligands           []ligandRow `json:"ligands"`
	ScannedActivities int         `json:"scanned_activities"`
	TotalActivities   int         `json:"total_activities"`
	MaxScanPages      int         `json:"max_scan_pages"`
	CountsPartial     bool        `json:"counts_partial,omitempty"`
	FetchFailures     []string    `json:"fetch_failures,omitempty"`
	Note              string      `json:"note,omitempty"`
}

// bestLigands keeps the best pChEMBL per molecule and sorts by potency.
func bestLigands(rows []map[string]any) []ligandRow {
	by := map[string]*ligandRow{}
	types := map[string][]string{}
	for _, r := range rows {
		id := str(r["molecule_chembl_id"])
		p, ok := num(r["pchembl_value"])
		if id == "" || !ok {
			continue
		}
		l := by[id]
		if l == nil {
			l = &ligandRow{MoleculeChEMBLID: id, Name: str(r["molecule_pref_name"])}
			by[id] = l
		}
		l.Measurements++
		if p > l.BestPChEMBL {
			l.BestPChEMBL = round2(p)
		}
		types[id] = append(types[id], str(r["standard_type"]))
	}
	out := make([]ligandRow, 0, len(by))
	for id, l := range by {
		l.StandardTypes = uniqueSorted(types[id])
		out = append(out, *l)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].BestPChEMBL != out[j].BestPChEMBL {
			return out[i].BestPChEMBL > out[j].BestPChEMBL
		}
		return out[i].MoleculeChEMBLID < out[j].MoleculeChEMBLID
	})
	return out
}

func newNovelTargetLigandsCmd(flags *rootFlags) *cobra.Command {
	var minP float64
	var typesCSV, organism string
	var limit, maxScanPages int
	cmd := &cobra.Command{
		Use:   "ligands [target]",
		Short: "Most potent measured compounds for a target, one row per molecule with name and phase",
		Long: "Use this command to find the most potent measured compounds for a target. Do NOT use it for approved drugs by mechanism; use 'target drugs' instead.\n\n" +
			"Accepts a target ChEMBL ID, UniProt accession or gene symbol. Keeps each molecule's best pChEMBL and joins name, max phase, molecular weight, ALogP and QED.",
		Example: strings.Trim(`
  chembl-pp-cli target ligands CHEMBL203 --min-pchembl 8 --limit 20 --agent
  chembl-pp-cli target ligands EGFR --type IC50 --min-pchembl 9`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "target=CHEMBL203;--min-pchembl=9;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "target ligands")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a target ChEMBL ID, UniProt accession or gene symbol is required, e.g. target ligands CHEMBL203"))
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
			tid, how, err := resolveTargetID(ctx, c, args[0], organism)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if tid == "" {
				return notFoundErr(fmt.Errorf("no ChEMBL target matches %q; try 'lookup resolve %s'", args[0], args[0]))
			}
			params := map[string]string{
				"target_chembl_id":   tid,
				"pchembl_value__gte": fmt.Sprintf("%g", minP),
				"only":               "molecule_chembl_id,molecule_pref_name,pchembl_value,standard_type",
				"order_by":           "-pchembl_value,activity_id",
			}
			types := splitCSV(typesCSV)
			if len(types) == 1 {
				params["standard_type"] = types[0]
			} else if len(types) > 1 {
				params["standard_type__in"] = strings.Join(types, ",")
			}
			pageSize := limit * 5
			if pageSize < 100 {
				pageSize = 100
			}
			if pageSize > 1000 || limit <= 0 {
				pageSize = 1000
			}
			enough := func(rows []map[string]any) bool {
				if limit <= 0 {
					return false
				}
				seen := map[string]bool{}
				for _, r := range rows {
					if id := str(r["molecule_chembl_id"]); id != "" {
						if _, ok := num(r["pchembl_value"]); ok {
							seen[id] = true
						}
					}
				}
				return len(seen) > limit
			}
			rows, scanned, total, err := chemblScanUntil(ctx, c, "/activity", "activities", params, pageSize, maxScanPages, enough)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			ligands := bestLigands(rows)
			if limit > 0 && len(ligands) > limit {
				ligands = ligands[:limit]
			}
			view := targetLigandsView{TargetChEMBLID: tid, MinPChEMBL: minP, Ligands: ligands, ScannedActivities: scanned, TotalActivities: total, MaxScanPages: maxScanPages}
			if how != "chembl_id" {
				view.MatchedBy = how
			}
			if len(ligands) > 0 {
				ids := make([]string, 0, len(ligands))
				for _, l := range ligands {
					ids = append(ids, l.MoleculeChEMBLID)
				}
				mols, ferr := chemblSetFetch(ctx, c, "molecule", "molecules", "molecule_chembl_id", ids, "molecule_chembl_id,pref_name,max_phase,molecule_properties")
				if ferr != nil {
					view.FetchFailures = append(view.FetchFailures, "molecule details: "+ferr.Error())
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: molecule detail fetch failed; names and properties may be missing: %v\n", ferr)
				}
				for i := range view.Ligands {
					m := mols[view.Ligands[i].MoleculeChEMBLID]
					if m == nil {
						continue
					}
					if view.Ligands[i].Name == "" {
						view.Ligands[i].Name = str(m["pref_name"])
					}
					view.Ligands[i].MaxPhase = optNum(m["max_phase"])
					if p := nested(m, "molecule_properties"); p != nil {
						view.Ligands[i].MolWeight = optNum(p["mw_freebase"])
						view.Ligands[i].ALogP = optNum(p["alogp"])
						view.Ligands[i].QED = optNum(p["qed_weighted"])
					}
				}
			}
			if len(ligands) == 0 {
				view.Note = fmt.Sprintf("no activities with pChEMBL >= %g for %s; lower --min-pchembl", minP, tid)
			} else if scanned < total {
				view.CountsPartial = true
				view.Note = fmt.Sprintf("scanned the %d most potent of %d activities; results are the top %d molecules by best pChEMBL, but n_measurements and standard_types only count the scanned rows", scanned, total, len(ligands))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Ligands) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			items := make([]map[string]any, 0, len(view.Ligands))
			for _, l := range view.Ligands {
				items = append(items, map[string]any{"molecule": l.MoleculeChEMBLID, "name": l.Name, "best": l.BestPChEMBL, "n": l.Measurements, "phase": fmtOptNum(l.MaxPhase), "mw": fmtOptNum(l.MolWeight)})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	cmd.Flags().Float64Var(&minP, "min-pchembl", 6, "Minimum pChEMBL value (6 = 1 uM, 9 = 1 nM)")
	cmd.Flags().StringVar(&typesCSV, "type", "", "Comma-separated standard types to keep (IC50,Ki,EC50,Kd)")
	cmd.Flags().StringVar(&organism, "organism", "Homo sapiens", "Organism used when resolving a gene symbol")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum molecules to return")
	cmd.Flags().IntVar(&maxScanPages, "max-scan-pages", 5, "Maximum activity pages to scan (page size is 5x --limit, between 100 and 1000 rows)")
	return cmd
}
