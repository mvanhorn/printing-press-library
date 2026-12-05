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
	Input    string         `json:"input"`
	Mode     string         `json:"mode"`
	ICD9Name string         `json:"icd9_name,omitempty"`
	Rows     []crosswalkRow `json:"rows"`
	Note     string         `json:"note"`
}

func newNovelCrosswalkCmd(flags *rootFlags) *cobra.Command {
	var max int
	cmd := &cobra.Command{
		Use:   "crosswalk <query>",
		Short: "Map a legacy ICD-9 code or consumer condition name to suggested ICD-10-CM codes.",
		Long: "Map a legacy ICD-9-CM code or a condition/procedure name (the <query>) to suggested ICD-10-CM codes using the " +
			"conditions and procedures tables' crosswalk fields. Suggestions only, not CMS GEMs; codes ending in '?' need an episode character. " +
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
			isICD9 := false
			icd9Table := ""
			for _, ct := range nlm.CandidateTables(input) {
				if (ct == "icd9cm-dx" || ct == "icd9cm-sg") && icd9Table == "" {
					isICD9 = true
					icd9Table = ct
				}
			}
			queryCode := input
			if isICD9 {
				// term_icd9_code stores the dotted form; normalize 25000 -> 250.00.
				variants := nlm.CodeVariants(icd9Table, input)
				queryCode = variants[len(variants)-1]
			}
			ef := "primary_name,icd10cm,term_icd9_code,term_icd9_text"
			for _, name := range []string{"conditions", "procedures"} {
				t, _ := nlm.Lookup(name)
				params := map[string]string{"terms": input, "maxList": itoa(max), "ef": ef}
				if isICD9 {
					params["terms"] = queryCode
					params["sf"] = "term_icd9_code"
					params["q"] = nlm.ExactQuery("term_icd9_code", queryCode)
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
				for _, name := range []string{"icd9cm-dx", "icd9cm-sg"} {
					t9, _ := nlm.Lookup(name)
					if item, _, err := nlmExact(ctx, c, t9, input); err == nil && item != nil {
						view.ICD9Name = item.Name(t9)
						break
					}
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if view.ICD9Name != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "ICD-9 %s: %s\n", input, view.ICD9Name)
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
