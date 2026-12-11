// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type fieldIssue struct {
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	Value       string   `json:"value,omitempty"`
	Problem     string   `json:"problem"`
	Suggestions []string `json:"suggestions,omitempty"`
}

type fieldsCheckView struct {
	Result        string       `json:"result"`
	Valid         bool         `json:"valid"`
	FieldsChecked int          `json:"fields_checked"`
	TermsChecked  int          `json:"query_terms_checked"`
	Issues        []fieldIssue `json:"issues"`
}

func newNovelFieldsCheckCmd(flags *rootFlags) *cobra.Command {
	var flagFields string
	var flagQuery string

	cmd := &cobra.Command{
		Use:   "check [result]",
		Short: "Check field names and ENA query terms against the live field catalog and controlled vocabularies",
		Long: `Check field names and ENA query terms against the live field catalog and
controlled vocabularies before running a search.

--fields is checked against the returnable fields for the result type. Field
names in --query are checked against the searchable fields, and quoted values
for controlled-vocabulary fields (library_strategy, instrument_platform, ...)
are checked against the allowed values. Unknown names come back with the
nearest valid names. Exits 2 when anything is invalid.`,
		Example: strings.Trim(`
  ebi-ena-pp-cli fields check read_run --fields run_accession,fastq_ftp --query 'library_strategy="RNA-Seq"' --agent
  ebi-ena-pp-cli fields check sample --fields sample_accesion,country`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "result=read_run;--fields=run_accession,fastq_ftp"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("result type is required (for example read_run, sample, study)"))
			}
			if strings.TrimSpace(flagFields) == "" && strings.TrimSpace(flagQuery) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass --fields, --query, or both"))
			}
			result := strings.TrimSpace(args[0])
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "fields check")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := fieldsCheckView{Result: result, Issues: []fieldIssue{}}

			if fields := splitCSVArg(flagFields); len(fields) > 0 {
				rows, err := enaGetRows(ctx, c, "/returnFields", map[string]string{"result": result})
				if err != nil {
					return classifyAPIError(cmd.ErrOrStderr(), err, flags)
				}
				catalog := columnIDs(rows)
				known := toSet(catalog)
				for _, f := range fields {
					view.FieldsChecked++
					if !known[f] {
						view.Issues = append(view.Issues, fieldIssue{Kind: "return_field", Name: f, Problem: "not a returnable field for " + result, Suggestions: nearestNames(f, catalog)})
					}
				}
			}

			if terms := parseQueryTerms(flagQuery); len(terms) > 0 {
				rows, err := enaGetRows(ctx, c, "/searchFields", map[string]string{"result": result})
				if err != nil {
					return classifyAPIError(cmd.ErrOrStderr(), err, flags)
				}
				catalog := columnIDs(rows)
				known := toSet(catalog)
				vocab := map[string]map[string]bool{}
				vocabNames := map[string][]string{}
				for _, t := range terms {
					view.TermsChecked++
					if !known[t.Field] {
						view.Issues = append(view.Issues, fieldIssue{Kind: "query_field", Name: t.Field, Problem: "not a searchable field for " + result, Suggestions: nearestNames(t.Field, catalog)})
						continue
					}
					if !t.Quote || t.Value == "" || strings.ContainsAny(t.Value, "*") {
						continue
					}
					allowed, seen := vocab[t.Field]
					if !seen {
						var names []string
						// Free text only on a confirmed answer: 200 with [] or ENA's 400
						// for a field that has no vocabulary. Any other failure is
						// reported instead of approving an unchecked value.
						vr, err := enaGetRows(ctx, c, "/controlledVocab", map[string]string{"field": t.Field})
						if err != nil && !isHTTPStatus(err, 400) {
							return classifyAPIError(cmd.ErrOrStderr(), fmt.Errorf("checking allowed values for %s: %w", t.Field, err), flags)
						}
						if err == nil && len(vr) > 0 {
							allowed = map[string]bool{}
							for _, r := range vr {
								v := rowString(r, "value")
								if v == "" {
									continue
								}
								names = append(names, v)
								allowed[strings.ToLower(v)] = true
							}
						}
						if len(names) == 0 {
							allowed = nil
						}
						vocab[t.Field] = allowed
						vocabNames[t.Field] = names
					}
					// ENA matches controlled values case-insensitively.
					if allowed != nil && !allowed[strings.ToLower(t.Value)] {
						list := vocabNames[t.Field]
						view.Issues = append(view.Issues, fieldIssue{Kind: "query_value", Name: t.Field, Value: t.Value, Problem: "not an allowed value for " + t.Field, Suggestions: nearestNames(t.Value, list)})
					}
				}
			}
			view.Valid = len(view.Issues) == 0
			if err := printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "kind", "name", "value", "problem", "suggestions"); err != nil {
				return err
			}
			if !view.Valid {
				return usageErr(fmt.Errorf("%d invalid field(s) or value(s) for %s", len(view.Issues), result))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagFields, "fields", "", "Comma-separated fields to check against the returnable fields (e.g. run_accession,fastq_ftp)")
	cmd.Flags().StringVar(&flagQuery, "query", "", `ENA query whose field names and quoted values to check (e.g. 'library_strategy="RNA-Seq"')`)
	return cmd
}

func columnIDs(rows []map[string]any) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if id := rowString(r, "columnId"); id != "" {
			out = append(out, id)
		}
	}
	return out
}

func toSet(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}
