// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

type crosswalkICD10 struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	NeedsEpisode bool   `json:"needs_episode,omitempty"`
}

type crosswalkRow struct {
	Source    string           `json:"source_table"`
	KeyID     string           `json:"key_id"`
	Condition string           `json:"condition"`
	Primary   string           `json:"primary_name,omitempty"`
	ICD9Code  string           `json:"icd9_code,omitempty"`
	ICD9Text  string           `json:"icd9_text,omitempty"`
	ICD10CM   []crosswalkICD10 `json:"icd10cm"`
}

type crosswalkView struct {
	Input    string `json:"input"`
	Mode     string `json:"mode"`
	ICD9Code string `json:"icd9_code,omitempty"`
	ICD9Name string `json:"icd9_name,omitempty"`
	// ICD9Procedure is set when the input also reads as an ICD-9-CM procedure
	// code; the crosswalk source tables carry only diagnosis codes.
	ICD9Procedure string         `json:"icd9_procedure,omitempty"`
	Rows          []crosswalkRow `json:"rows"`
	Note          string         `json:"note"`
}

func newNovelCrosswalkCmd(flags *rootFlags) *cobra.Command {
	var max int
	cmd := &cobra.Command{
		Use:   "crosswalk <query>",
		Short: "Map a legacy ICD-9 code or consumer condition name to suggested ICD-10-CM codes.",
		Long: "Map a legacy ICD-9-CM code or a condition/procedure name (the <query>) to suggested ICD-10-CM codes using the " +
			"conditions and procedures tables' crosswalk fields. Suggestions only, not CMS GEMs; codes ending in '?' need an episode character. " +
			"The source tables carry ICD-9-CM diagnosis codes only; procedure-shaped input is named in icd9_procedure but not mapped. " +
			"Use this command to map a legacy ICD-9 code or consumer condition name to suggested ICD-10-CM codes. " +
			"Do NOT use it for general multi-table text search; use 'find'.",
		Example: strings.Trim(`
  nlm-clinical-tables-pp-cli crosswalk 250.00 --agent
  nlm-clinical-tables-pp-cli crosswalk "wrist fracture"`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "query=250.00"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "crosswalk")
			}
			input := strings.TrimSpace(strings.Join(args, " "))
			if input == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<icd9-code> or <term> is required"))
			}
			if max < 1 || max > 100 {
				return usageErr(fmt.Errorf("--max must be between 1 and 100"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := crosswalkView{Input: input, Mode: "term", Rows: make([]crosswalkRow, 0),
				Note: "suggested mappings from the NLM conditions/procedures tables; not CMS GEMs"}
			// The conditions and procedures tables store ICD-9-CM *diagnosis*
			// codes in term_icd9_code (even the procedures table), so lookups
			// use the dotted diagnosis form (25000 -> 250.00). An undotted input
			// that also fits the ICD-9 procedure shape (4513 -> 45.13) is named
			// separately so the caller can see the ambiguity.
			dxCode, sgCode := "", ""
			for _, ct := range nlm.CandidateTables(input) {
				variants := nlm.CodeVariants(ct, input)
				switch ct {
				case "icd9cm-dx":
					dxCode = variants[len(variants)-1]
				case "icd9cm-sg":
					sgCode = variants[len(variants)-1]
				}
			}
			isICD9 := dxCode != "" || sgCode != ""
			ef := "primary_name,icd10cm,term_icd9_code,term_icd9_text"
			for _, name := range []string{"conditions", "procedures"} {
				t, _ := nlm.Lookup(name)
				params := map[string]string{"terms": input, "maxList": itoa(max), "ef": ef}
				if isICD9 {
					if dxCode == "" {
						continue
					}
					params["terms"] = dxCode
					params["sf"] = "term_icd9_code"
					params["q"] = nlm.ExactQuery("term_icd9_code", dxCode)
				}
				res, err := nlmSearch(ctx, c, t, params)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), fmt.Errorf("searching %s: %w", name, err), flags)
				}
				for _, it := range res.Items {
					view.Rows = append(view.Rows, crosswalkRowFrom(name, it))
				}
			}
			if isICD9 {
				view.Mode = "icd9"
				view.ICD9Code = dxCode
				if dxCode != "" {
					t9, _ := nlm.Lookup("icd9cm-dx")
					if item, _, err := nlmExact(ctx, c, t9, dxCode); err == nil && item != nil {
						view.ICD9Name = item.Name(t9)
					}
				}
				if sgCode != "" {
					t9, _ := nlm.Lookup("icd9cm-sg")
					if item, _, err := nlmExact(ctx, c, t9, sgCode); err == nil && item != nil {
						view.ICD9Procedure = item.DisplayCode() + " " + item.Name(t9)
					}
				}
				switch {
				case dxCode == "":
					view.Note = "ICD-9-CM procedure codes are not in the crosswalk source tables (they carry diagnosis codes only); " + view.Note
				case view.ICD9Procedure != "":
					view.Note = "input also reads as ICD-9-CM procedure " + view.ICD9Procedure + ", which the crosswalk source tables do not carry; rows are for diagnosis " + dxCode + "; " + view.Note
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if view.ICD9Name != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "ICD-9 diagnosis %s: %s\n", view.ICD9Code, view.ICD9Name)
			}
			if view.ICD9Procedure != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "ICD-9 procedure %s (not covered by the crosswalk tables)\n", view.ICD9Procedure)
			}
			if len(view.Rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No crosswalk suggestions found.")
				return nil
			}
			for _, r := range view.Rows {
				codes := make([]string, 0, len(r.ICD10CM))
				for _, x := range r.ICD10CM {
					codes = append(codes, x.Code)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%-40s ICD-10-CM: %s\n", r.Condition, strings.Join(codes, ", "))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&max, "max", 10, "Maximum conditions/procedures per table (1-100)")
	return cmd
}

func crosswalkRowFrom(source string, it nlm.Item) crosswalkRow {
	row := crosswalkRow{Source: source, KeyID: it.Code(), ICD10CM: make([]crosswalkICD10, 0)}
	row.Condition, _ = it["consumer_name"].(string)
	row.Primary, _ = it["primary_name"].(string)
	row.ICD9Code, _ = it["term_icd9_code"].(string)
	row.ICD9Text, _ = it["term_icd9_text"].(string)
	if arr, ok := it["icd10cm"].([]any); ok {
		for _, x := range arr {
			m, ok := x.(map[string]any)
			if !ok {
				continue
			}
			code, _ := m["code"].(string)
			name, _ := m["name"].(string)
			row.ICD10CM = append(row.ICD10CM, crosswalkICD10{Code: code, Name: name, NeedsEpisode: strings.HasSuffix(code, "?")})
		}
	}
	return row
}
