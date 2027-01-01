// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

const (
	// maxExplainAssocRows bounds association rows fetched per disease in explain-match.
	maxExplainAssocRows = 1000
	// maxCompareTerms caps each termset sent in the compare URL path.
	maxCompareTerms = 200
)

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
	Disease              string               `json:"disease"`
	DiseaseName          string               `json:"disease_name"`
	DiseaseTerms         int                  `json:"disease_phenotype_count"`
	ComparedTerms        int                  `json:"compared_phenotype_count"`
	DiseaseTruncated     bool                 `json:"disease_truncated"`
	PatientDisease       string               `json:"patient_disease,omitempty"`
	PatientTermsTotal    int                  `json:"patient_phenotype_count"`
	PatientComparedTerms int                  `json:"patient_compared_phenotype_count"`
	PatientTruncated     bool                 `json:"patient_truncated"`
	Truncated            bool                 `json:"truncated"`
	Warnings             []string             `json:"warnings,omitempty"`
	AverageScore         float64              `json:"average_score"`
	BestScore            float64              `json:"best_score"`
	MinScore             float64              `json:"min_score"`
	PatientTerms         []explainPatientTerm `json:"patient_terms"`
	Unmatched            []string             `json:"unmatched_patient_terms"`
	MissingFeatures      []explainMissing     `json:"missing_disease_features"`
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
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "explain-match")
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("pass exactly one disease CURIE, e.g. explain-match MONDO:0007947 --patient HP:0001166")))
			}
			patientTerms := splitTerms([]string{patient})
			if len(patientTerms) == 0 {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--patient is required: HPO terms (HP:0001166,HP:0001519) or a disease CURIE")))
			}
			for _, t := range patientTerms {
				if !looksLikeCURIE(t) && len(patientTerms) > 1 {
					return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--patient term %q is not a CURIE; pass HPO IDs like HP:0001166", t)))
				}
			}
			if limit < 1 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--limit must be at least 1, got %d", limit)))
			}
			if math.IsNaN(minScore) || math.IsInf(minScore, 0) || minScore < 0 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--min-score must be a finite number >= 0, got %v", minScore)))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "explain-match")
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
			drowsTotal, drows, err := kgAssocTable(ctx, c, e.ID, kgDiseasePheno, maxExplainAssocRows, true)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			order, dterms := collectPositivePhenotypes(drows, e.ID)
			if len(order) == 0 {
				return notFoundErr(fmt.Errorf("%s has no direct phenotype annotations to compare against", e.ID))
			}
			compareTerms := order
			if len(compareTerms) > maxCompareTerms {
				compareTerms = compareTerms[:maxCompareTerms]
			}
			diseaseFetchIncomplete := drowsTotal > len(drows)
			diseaseTruncated := len(compareTerms) < len(order) || diseaseFetchIncomplete

			// A non-HP patient value is treated as another disease: use its phenotypes.
			patientDisease := ""
			patientAssocTotal := 0
			patientAssocFetched := 0
			patientFetchIncomplete := false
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
					patientDisease = pe.ID
					prowsTotal, prows, err := kgAssocTable(ctx, c, pe.ID, kgDiseasePheno, maxExplainAssocRows, true)
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					patientAssocTotal = prowsTotal
					patientAssocFetched = len(prows)
					patientFetchIncomplete = prowsTotal > len(prows)
					patientTerms, _ = collectPositivePhenotypes(prows, pe.ID)
					if len(patientTerms) == 0 {
						return notFoundErr(fmt.Errorf("%s has no direct phenotype annotations to use as the patient profile", pe.ID))
					}
				default:
					return usageErr(fmt.Errorf("--patient %s is a %s; pass phenotype CURIEs or one disease CURIE", pe.ID, pe.Category))
				}
			}
			patientTermsTotal := len(patientTerms)
			if len(patientTerms) > maxCompareTerms {
				patientTerms = patientTerms[:maxCompareTerms]
			}
			patientTruncated := len(patientTerms) < patientTermsTotal || patientFetchIncomplete

			var warnings []string
			if diseaseTruncated {
				if diseaseFetchIncomplete {
					warnings = append(warnings, fmt.Sprintf("target disease %s truncated: compared %d of %d distinct phenotypes from first %d of %d association rows", e.ID, len(compareTerms), len(order), len(drows), drowsTotal))
				} else {
					warnings = append(warnings, fmt.Sprintf("target disease %s truncated: compared %d of %d phenotypes (compare cap %d reached)", e.ID, len(compareTerms), len(order), maxCompareTerms))
				}
			}
			if patientTruncated {
				switch {
				case patientFetchIncomplete:
					warnings = append(warnings, fmt.Sprintf("patient profile %s truncated: compared %d of %d distinct phenotypes from first %d of %d association rows", patientDisease, len(patientTerms), patientTermsTotal, patientAssocFetched, patientAssocTotal))
				case patientDisease != "":
					warnings = append(warnings, fmt.Sprintf("patient profile %s truncated: compared %d of %d phenotypes (compare cap %d reached)", patientDisease, len(patientTerms), patientTermsTotal, maxCompareTerms))
				default:
					warnings = append(warnings, fmt.Sprintf("patient phenotype list truncated: compared %d of %d phenotypes (compare cap %d reached)", len(patientTerms), patientTermsTotal, maxCompareTerms))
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
			res := explainResult{
				Disease:              e.ID,
				DiseaseName:          name,
				DiseaseTerms:         len(order),
				ComparedTerms:        len(compareTerms),
				DiseaseTruncated:     diseaseTruncated,
				PatientDisease:       patientDisease,
				PatientTermsTotal:    patientTermsTotal,
				PatientComparedTerms: len(patientTerms),
				PatientTruncated:     patientTruncated,
				Truncated:            diseaseTruncated || patientTruncated,
				Warnings:             warnings,
				AverageScore:         cmp.AverageScore,
				BestScore:            cmp.BestScore,
				MinScore:             minScore,
				PatientTerms:         make([]explainPatientTerm, 0),
				Unmatched:            make([]string, 0),
				MissingFeatures:      make([]explainMissing, 0),
			}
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
				res.MissingFeatures = append(res.MissingFeatures, explainMissing{Term: id, Label: dterms[id].Label, Frequency: dterms[id].Freq, BestScore: m.Score})
			}

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if len(res.Warnings) > 0 && (flags.csv || flags.plain || flags.quiet) {
					for _, warn := range res.Warnings {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", scrub(warn))
					}
				}
				return printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, "frequency")
			}
			w := cmd.OutOrStdout()
			for _, warn := range res.Warnings {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", scrub(warn))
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
