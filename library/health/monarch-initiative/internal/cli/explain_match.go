// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// maxCompareTerms caps the disease termset sent in the compare URL path.
const maxCompareTerms = 200

type explainPatientTerm struct {
	Term           string  `json:"term"`
	Label          string  `json:"label"`
	BestMatch      string  `json:"best_match"`
	BestMatchLabel string  `json:"best_match_label"`
	Score          float64 `json:"score"`
	Verdict        string  `json:"verdict"`
}

type explainMissing struct {
	Term      string  `json:"term"`
	Label     string  `json:"label"`
	Frequency string  `json:"frequency,omitempty"`
	BestScore float64 `json:"best_patient_score"`
}

type explainResult struct {
	Disease         string               `json:"disease"`
	DiseaseName     string               `json:"disease_name"`
	DiseaseTerms    int                  `json:"disease_phenotype_count"`
	ComparedTerms   int                  `json:"compared_phenotype_count"`
	Truncated       bool                 `json:"truncated"`
	AverageScore    float64              `json:"average_score"`
	BestScore       float64              `json:"best_score"`
	MinScore        float64              `json:"min_score"`
	PatientTerms    []explainPatientTerm `json:"patient_terms"`
	Unmatched       []string             `json:"unmatched_patient_terms"`
	MissingFeatures []explainMissing     `json:"missing_disease_features"`
}

type semsimBestMatch struct {
	MatchSource      string  `json:"match_source"`
	MatchSourceLabel string  `json:"match_source_label"`
	MatchTarget      string  `json:"match_target"`
	MatchTargetLabel string  `json:"match_target_label"`
	Score            float64 `json:"score"`
}

type semsimCompareResult struct {
	SubjectBestMatches map[string]semsimBestMatch `json:"subject_best_matches"`
	ObjectBestMatches  map[string]semsimBestMatch `json:"object_best_matches"`
	AverageScore       float64                    `json:"average_score"`
	BestScore          float64                    `json:"best_score"`
}

func newNovelExplainMatchCmd(flags *rootFlags) *cobra.Command {
	var patient string
	var minScore float64
	var limit int

	cmd := &cobra.Command{
		Use:   "explain-match [disease-curie]",
		Short: "See which patient phenotypes match a disease, which do not, and which hallmark disease features the patient lacks.",
		Long: "Compare a patient phenotype list (or another disease's phenotypes) against one disease. Reports the best disease match for each patient term, patient terms with no good match, and disease features the patient does not show, most frequent first, as an exam checklist.\n\n" +
			"Use this command to see why one disease does or does not fit a patient and which disease features to check for. Do NOT use it to find candidate diseases; use 'differential' instead.",
		Example: strings.Trim(`
  monarch-initiative-pp-cli explain-match MONDO:0007947 --patient HP:0001166,HP:0001519 --agent
  monarch-initiative-pp-cli explain-match MONDO:0007947 --patient MONDO:0007525 --limit 10`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "disease=MONDO:0007947;--patient=HP:0001166,HP:0001519",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "explain-match")
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass exactly one disease CURIE, e.g. explain-match MONDO:0007947 --patient HP:0001166"))
			}
			patientTerms := splitTerms([]string{patient})
			if len(patientTerms) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--patient is required: HPO terms (HP:0001166,HP:0001519) or a disease CURIE"))
			}
			for _, t := range patientTerms {
				if !looksLikeCURIE(t) && len(patientTerms) > 1 {
					return usageErr(fmt.Errorf("--patient term %q is not a CURIE; pass HPO IDs like HP:0001166", t))
				}
			}
			if limit < 1 {
				return usageErr(fmt.Errorf("--limit must be at least 1, got %d", limit))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			diseaseID, err := kgResolve(ctx, c, args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			e, err := kgGetEntity(ctx, c, diseaseID)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			drowsTotal, drows, err := kgAssocTable(ctx, c, e.ID, kgDiseasePheno, 1000, true)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			type dterm struct{ label, freq, freqID string }
			dterms := map[string]dterm{}
			order := make([]string, 0)
			for _, r := range drows {
				id, label := kgOtherSide(r, e.ID)
				if kgExcluded(r) {
					continue
				}
				if _, ok := dterms[id]; ok || !looksLikeCURIE(id) {
					continue
				}
				dterms[id] = dterm{label, r.FrequencyQualifierLabel, r.FrequencyQualifier}
				order = append(order, id)
			}
			if len(order) == 0 {
				return notFoundErr(fmt.Errorf("%s has no direct phenotype annotations to compare against", e.ID))
			}
			sort.SliceStable(order, func(i, j int) bool {
				return frequencyRank(dterms[order[i]].freqID) < frequencyRank(dterms[order[j]].freqID)
			})
			compareTerms := order
			if len(compareTerms) > maxCompareTerms {
				compareTerms = compareTerms[:maxCompareTerms]
			}

			// A non-HP patient value is treated as another disease: use its phenotypes.
			if len(patientTerms) == 1 && !strings.HasPrefix(strings.ToUpper(patientTerms[0]), "HP:") {
				pid, err := kgResolve(ctx, c, patientTerms[0])
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				pe, err := kgGetEntity(ctx, c, pid)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				switch pe.Category {
				case "biolink:PhenotypicFeature":
					patientTerms = []string{pe.ID}
				case "biolink:Disease":
					_, prows, err := kgAssocTable(ctx, c, pe.ID, kgDiseasePheno, maxCompareTerms, true)
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					patientTerms = make([]string, 0)
					seen := map[string]bool{}
					for _, r := range prows {
						id, _ := kgOtherSide(r, pe.ID)
						if !kgExcluded(r) && !seen[id] && looksLikeCURIE(id) {
							seen[id] = true
							patientTerms = append(patientTerms, id)
						}
					}
					if len(patientTerms) == 0 {
						return notFoundErr(fmt.Errorf("%s has no direct phenotype annotations to use as the patient profile", pe.ID))
					}
				default:
					return usageErr(fmt.Errorf("--patient %s is a %s; pass phenotype CURIEs or one disease CURIE", pe.ID, pe.Category))
				}
			}

			path := replacePathParam(replacePathParam("/v3/api/semsim/compare/{subjects}/{objects}", "subjects", strings.Join(patientTerms, ",")), "objects", strings.Join(compareTerms, ","))
			data, err := c.Get(ctx, path, nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var cmp semsimCompareResult
			if err := json.Unmarshal(data, &cmp); err != nil {
				return fmt.Errorf("decoding semsim compare result: %w", err)
			}

			name := e.Name
			res := explainResult{Disease: e.ID, DiseaseName: name, DiseaseTerms: len(order), ComparedTerms: len(compareTerms), Truncated: len(compareTerms) < len(order) || drowsTotal > len(drows), AverageScore: cmp.AverageScore, BestScore: cmp.BestScore, MinScore: minScore,
				PatientTerms: make([]explainPatientTerm, 0), Unmatched: make([]string, 0), MissingFeatures: make([]explainMissing, 0)}
			for _, t := range patientTerms {
				m, ok := cmp.SubjectBestMatches[t]
				pt := explainPatientTerm{Term: t, Label: m.MatchSourceLabel, BestMatch: m.MatchTarget, BestMatchLabel: m.MatchTargetLabel, Score: m.Score}
				switch {
				case !ok:
					pt.Verdict = "unknown-term"
				case m.MatchTarget == t:
					pt.Verdict = "exact"
				case m.Score >= minScore:
					pt.Verdict = "related"
				default:
					pt.Verdict = "weak"
				}
				if pt.Verdict == "weak" || pt.Verdict == "unknown-term" {
					res.Unmatched = append(res.Unmatched, t)
				}
				res.PatientTerms = append(res.PatientTerms, pt)
			}
			for _, id := range compareTerms {
				m, ok := cmp.ObjectBestMatches[id]
				if ok && (m.MatchTarget == id || m.Score >= minScore) {
					continue
				}
				if len(res.MissingFeatures) >= limit {
					break
				}
				res.MissingFeatures = append(res.MissingFeatures, explainMissing{Term: id, Label: dterms[id].label, Frequency: dterms[id].freq, BestScore: m.Score})
			}

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			w := cmd.OutOrStdout()
			if res.Truncated {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: compared %d of %d disease phenotypes (fetch or compare cap reached)\n", res.ComparedTerms, res.DiseaseTerms)
			}
			fmt.Fprintf(w, "%s  %s  (average score %.2f, %d disease phenotypes)\n\n", scrub(res.Disease), scrub(res.DiseaseName), res.AverageScore, res.DiseaseTerms)
			rows := make([][]string, 0, len(res.PatientTerms))
			for _, p := range res.PatientTerms {
				rows = append(rows, []string{p.Term, p.Label, p.Verdict, p.BestMatchLabel, strconv.FormatFloat(p.Score, 'f', 2, 64)})
			}
			printRows(w, []string{"PATIENT_TERM", "LABEL", "VERDICT", "BEST_DISEASE_MATCH", "SCORE"}, rows)
			fmt.Fprintln(w, "\nDisease features the patient lacks (check for these):")
			if len(res.MissingFeatures) == 0 {
				fmt.Fprintln(w, "  none above the score threshold")
			}
			for _, m := range res.MissingFeatures {
				freq := m.Frequency
				if freq == "" {
					freq = "frequency unknown"
				}
				fmt.Fprintf(w, "  %s  %s  [%s]\n", scrub(m.Term), scrub(m.Label), scrub(freq))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&patient, "patient", "", "Patient phenotypes as comma-separated HPO CURIEs, or one disease CURIE to compare disease against disease")
	cmd.Flags().Float64Var(&minScore, "min-score", 9.0, "Similarity score at or above which a non-identical match counts as related; generic shared ancestors score below about 8")
	cmd.Flags().IntVar(&limit, "limit", 15, "Maximum missing disease features to list")
	return cmd
}
