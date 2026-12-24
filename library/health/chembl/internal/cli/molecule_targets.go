// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/chembl/internal/client"
	"github.com/mvanhorn/printing-press-library/library/health/chembl/internal/cliutil"

	"github.com/spf13/cobra"
)

type targetRollup struct {
	TargetChEMBLID string   `json:"target_chembl_id"`
	TargetName     string   `json:"target_pref_name"`
	Organism       string   `json:"target_organism"`
	TargetType     string   `json:"target_type,omitempty"`
	BestPChEMBL    float64  `json:"best_pchembl"`
	MedianPChEMBL  float64  `json:"median_pchembl"`
	Measurements   int      `json:"n_measurements"`
	StandardTypes  []string `json:"standard_types"`
}

type moleculeTargetsView struct {
	MoleculeChEMBLID  string         `json:"molecule_chembl_id"`
	MatchedBy         string         `json:"matched_by,omitempty"`
	Targets           []targetRollup `json:"targets"`
	SelectivityGap    *float64       `json:"selectivity_gap,omitempty"`
	ScannedActivities int            `json:"scanned_activities"`
	TotalActivities   int            `json:"total_activities"`
	MaxScanPages      int            `json:"max_scan_pages"`
	Note              string         `json:"note,omitempty"`
}

// rollupMoleculeTargets groups activity rows by target into best/median
// pChEMBL rollups. Targets with replicate measurements (n >= 2) rank ahead of
// single-measurement targets; within each tier rows sort by median pChEMBL,
// then measurement count, so one outlier value cannot top the list.
func rollupMoleculeTargets(rows []map[string]any, minPChEMBL float64) []targetRollup {
	type acc struct {
		r    targetRollup
		vals []float64
		typs []string
	}
	by := map[string]*acc{}
	for _, row := range rows {
		id := str(row["target_chembl_id"])
		p, ok := num(row["pchembl_value"])
		if id == "" || !ok || p < minPChEMBL {
			continue
		}
		a := by[id]
		if a == nil {
			a = &acc{r: targetRollup{TargetChEMBLID: id, TargetName: str(row["target_pref_name"]), Organism: str(row["target_organism"])}}
			by[id] = a
		}
		a.vals = append(a.vals, p)
		a.typs = append(a.typs, str(row["standard_type"]))
	}
	out := make([]targetRollup, 0, len(by))
	for _, a := range by {
		best := a.vals[0]
		for _, v := range a.vals {
			if v > best {
				best = v
			}
		}
		a.r.BestPChEMBL = round2(best)
		a.r.MedianPChEMBL = round2(median(a.vals))
		a.r.Measurements = len(a.vals)
		a.r.StandardTypes = uniqueSorted(a.typs)
		out = append(out, a.r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if ri, rj := out[i].Measurements >= 2, out[j].Measurements >= 2; ri != rj {
			return ri
		}
		if out[i].MedianPChEMBL != out[j].MedianPChEMBL {
			return out[i].MedianPChEMBL > out[j].MedianPChEMBL
		}
		if out[i].Measurements != out[j].Measurements {
			return out[i].Measurements > out[j].Measurements
		}
		return out[i].TargetChEMBLID < out[j].TargetChEMBLID
	})
	return out
}

// isProteinTargetType reports whether a ChEMBL target_type is a protein
// target (single protein, complex, family, selectivity group and so on), as
// opposed to cell lines, tissues and organisms.
func isProteinTargetType(t string) bool {
	t = strings.ToUpper(t)
	return strings.Contains(t, "PROTEIN") || t == "SELECTIVITY GROUP"
}

// targetFilter narrows rolled-up targets before the limit is applied.
type targetFilter struct {
	MinMeasurements int
	AllTypes        bool
	Want            int // stop once this many targets pass; 0 = no limit
}

// filterTargets drops targets with too few measurements and, unless AllTypes
// is set, non-protein targets. Target types are fetched in ranked batches of
// 50 so only the candidates that can reach the output are looked up.
func filterTargets(ctx context.Context, c *client.Client, in []targetRollup, f targetFilter) ([]targetRollup, error) {
	cands := make([]targetRollup, 0, len(in))
	for _, t := range in {
		if t.Measurements >= f.MinMeasurements {
			cands = append(cands, t)
		}
	}
	if f.AllTypes && f.Want <= 0 {
		return cands, nil
	}
	out := make([]targetRollup, 0, len(cands))
	const batch = 50
	for i := 0; i < len(cands); i += batch {
		end := i + batch
		if end > len(cands) {
			end = len(cands)
		}
		ids := make([]string, 0, end-i)
		for _, t := range cands[i:end] {
			ids = append(ids, t.TargetChEMBLID)
		}
		types, err := chemblSetFetch(ctx, c, "target", "targets", "target_chembl_id", ids, "target_chembl_id,target_type")
		if err != nil {
			return out, err
		}
		for _, t := range cands[i:end] {
			t.TargetType = str(types[t.TargetChEMBLID]["target_type"])
			if !f.AllTypes && !isProteinTargetType(t.TargetType) {
				continue
			}
			out = append(out, t)
		}
		if f.Want > 0 && len(out) >= f.Want {
			break
		}
	}
	return out, nil
}

func fetchMoleculeTargets(ctx context.Context, c *client.Client, molID string, types []string, minP float64, maxPages int, f targetFilter) ([]targetRollup, int, int, error) {
	params := map[string]string{
		"parent_molecule_chembl_id": molID,
		"pchembl_value__isnull":     "false",
		"only":                      "target_chembl_id,target_pref_name,target_organism,pchembl_value,standard_type",
		"order_by":                  "-pchembl_value,activity_id",
	}
	if minP > 0 {
		params["pchembl_value__gte"] = fmt.Sprintf("%g", minP)
	}
	if len(types) == 1 {
		params["standard_type"] = types[0]
	} else if len(types) > 1 {
		params["standard_type__in"] = strings.Join(types, ",")
	}
	rows, scanned, total, err := chemblScan(ctx, c, "/activity", "activities", params, 1000, maxPages)
	if err != nil {
		return nil, scanned, total, err
	}
	out, err := filterTargets(ctx, c, rollupMoleculeTargets(rows, minP), f)
	return out, scanned, total, err
}

func newNovelMoleculeTargetsCmd(flags *rootFlags) *cobra.Command {
	var minP float64
	var typesCSV string
	var limit, maxScanPages, minN int
	var allTypes bool
	cmd := &cobra.Command{
		Use:   "targets [molecule]",
		Short: "Every protein target a compound is active on, one row per target ranked by median pChEMBL",
		Long: "Use this command to list every target a given compound is active on. Do NOT use it to find compounds for a target; use 'target ligands' instead.\n\n" +
			"Pages the compound's activities that carry a pChEMBL value and collapses them to one row per target with best and median pChEMBL, measurement count, assay types and target type. Targets with two or more measurements rank first, then rows sort by median pChEMBL and measurement count. Cell-line, tissue and organism targets are dropped unless --all-target-types is set. selectivity_gap is the top target's median pChEMBL minus the runner-up's.",
		Example: strings.Trim(`
  chembl-pp-cli molecule targets CHEMBL941 --min-pchembl 6 --agent
  chembl-pp-cli molecule targets imatinib --type IC50,Ki --limit 10`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "molecule=CHEMBL941;--min-pchembl=7;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "molecule targets")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a molecule ChEMBL ID or name is required, e.g. molecule targets CHEMBL941"))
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
			molID, how, err := resolveMoleculeID(ctx, c, args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if molID == "" {
				return notFoundErr(fmt.Errorf("no ChEMBL molecule matches %q; try 'lookup resolve %s'", args[0], args[0]))
			}
			rows, scanned, total, err := fetchMoleculeTargets(ctx, c, molID, splitCSV(typesCSV), minP, maxScanPages, targetFilter{MinMeasurements: minN, AllTypes: allTypes})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			view := moleculeTargetsView{MoleculeChEMBLID: molID, Targets: rows, ScannedActivities: scanned, TotalActivities: total, MaxScanPages: maxScanPages}
			if how != "chembl_id" {
				view.MatchedBy = how
			}
			if len(rows) >= 2 {
				gap := round2(rows[0].MedianPChEMBL - rows[1].MedianPChEMBL)
				view.SelectivityGap = &gap
			}
			if limit > 0 && len(view.Targets) > limit {
				view.Targets = view.Targets[:limit]
			}
			if len(rows) == 0 {
				view.Note = fmt.Sprintf("no activities with a pChEMBL value >= %g found for %s", minP, molID)
			} else if scanned < total {
				view.Note = fmt.Sprintf("scanned %d of %d activities; raise --max-scan-pages for full coverage", scanned, total)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Targets) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), view.Note)
				return nil
			}
			items := make([]map[string]any, 0, len(view.Targets))
			for _, t := range view.Targets {
				items = append(items, map[string]any{"target": t.TargetChEMBLID, "name": t.TargetName, "organism": t.Organism, "type": t.TargetType, "median": t.MedianPChEMBL, "best": t.BestPChEMBL, "n": t.Measurements, "types": strings.Join(t.StandardTypes, ",")})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	cmd.Flags().Float64Var(&minP, "min-pchembl", 0, "Minimum pChEMBL value to count (6 = 1 uM, 9 = 1 nM)")
	cmd.Flags().StringVar(&typesCSV, "type", "", "Comma-separated standard types to keep (IC50,Ki,EC50,Kd)")
	cmd.Flags().IntVar(&limit, "limit", 25, "Maximum targets to return")
	cmd.Flags().IntVar(&maxScanPages, "max-scan-pages", 5, "Maximum 1000-row activity pages to scan")
	cmd.Flags().IntVar(&minN, "min-measurements", 1, "Drop targets with fewer pChEMBL measurements than this")
	cmd.Flags().BoolVar(&allTypes, "all-target-types", false, "Keep cell-line, tissue and organism targets as well as protein targets")
	return cmd
}
