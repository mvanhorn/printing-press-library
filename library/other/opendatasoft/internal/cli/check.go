// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type checkUnknownField struct {
	Clause      string   `json:"clause"`
	Name        string   `json:"name"`
	Suggestions []string `json:"suggestions"`
}

type checkReport struct {
	DatasetID     string              `json:"dataset_id"`
	Valid         bool                `json:"valid"`
	Clauses       map[string]string   `json:"clauses"`
	MatchingCount *int64              `json:"matching_count,omitempty"`
	UnknownFields []checkUnknownField `json:"unknown_fields"`
	APIError      *odsAPIError        `json:"api_error,omitempty"`
	Fields        []string            `json:"available_fields,omitempty"`
}

func newNovelCheckCmd(flags *rootFlags) *cobra.Command {
	var flagWhere, flagSelect, flagGroupBy, flagOrderBy string

	cmd := &cobra.Command{
		Use:   "check [dataset_id]",
		Short: "Validate an ODSQL where/select/group-by/order-by against a dataset schema, with field-name suggestions",
		Long: "Validate an ODSQL clause against the dataset schema and run a zero-row probe against the portal. " +
			"Unknown field names come back with did-you-mean suggestions ranked by edit distance over field names and labels. " +
			"The command exits 0 whether or not the query is valid; read the 'valid' field of the report.\n\n" +
			"Use this command to validate an ODSQL clause and get field-name suggestions before running it. " +
			"Do NOT use it to return results; use 'catalog get-records' instead.",
		Example: strings.Trim(`
  opendatasoft-pp-cli check geonames-all-cities-with-a-population-1000 --where "popultion > 1000000" --agent
  opendatasoft-pp-cli check geonames-all-cities-with-a-population-1000 --select "country_code, count(*) as n" --group-by country_code --order-by "n desc"`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "dataset_id=geonames-all-cities-with-a-population-1000;--where=population > 1000000",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "check")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("dataset_id is required (find one with 'opendatasoft-pp-cli catalog get-datasets')"))
			}
			clauses := map[string]string{}
			for name, v := range map[string]string{"where": flagWhere, "select": flagSelect, "group_by": flagGroupBy, "order_by": flagOrderBy} {
				if strings.TrimSpace(v) != "" {
					clauses[name] = v
				}
			}
			if len(clauses) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass at least one of --where, --select, --group-by, --order-by"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ds, err := fetchODSDataset(ctx, c, args[0])
			if err != nil {
				return err
			}
			known := map[string]bool{}
			names := make([]string, 0, len(ds.Fields))
			for _, f := range ds.Fields {
				known[strings.ToLower(f.Name)] = true
				names = append(names, f.Name)
			}
			aliases := odsqlAliases(flagSelect)
			static := make([]checkUnknownField, 0)
			for _, clause := range []string{"select", "where", "group_by", "order_by"} {
				for _, ident := range odsqlIdentifiers(clauses[clause]) {
					l := strings.ToLower(ident)
					if known[l] || aliases[l] {
						continue
					}
					static = append(static, checkUnknownField{Clause: clause, Name: ident, Suggestions: suggestFields(ident, ds.Fields, 3)})
				}
			}

			params := map[string]string{"limit": "0"}
			for k, v := range clauses {
				params[k] = v
			}
			if _, ok := params["group_by"]; ok {
				params["limit"] = "1"
			}
			report := checkReport{DatasetID: ds.DatasetID, Clauses: clauses, UnknownFields: make([]checkUnknownField, 0)}
			data, probeErr := c.Get(ctx, datasetPath(args[0])+"/records", params)
			if probeErr == nil {
				report.Valid = true
				var page struct {
					TotalCount *int64 `json:"total_count"`
				}
				if _, grouped := clauses["group_by"]; !grouped && json.Unmarshal(data, &page) == nil && page.TotalCount != nil {
					report.MatchingCount = page.TotalCount
				}
			} else {
				odsErr, ok := parseODSError(probeErr)
				if !ok || odsErr.Status != 400 {
					return classifyAPIErrorOnly(probeErr)
				}
				report.APIError = &odsErr
				report.UnknownFields = static
				seen := map[string]bool{}
				for _, u := range static {
					seen[strings.ToLower(u.Name)] = true
				}
				for _, name := range unknownFieldsFromMessage(odsErr.Message) {
					if seen[strings.ToLower(name)] {
						continue
					}
					seen[strings.ToLower(name)] = true
					report.UnknownFields = append(report.UnknownFields, checkUnknownField{Clause: "api", Name: name, Suggestions: suggestFields(name, ds.Fields, 3)})
				}
				report.Fields = names
			}

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), report, flags)
			}
			w := cmd.OutOrStdout()
			if report.Valid {
				if report.MatchingCount != nil {
					fmt.Fprintf(w, "OK: query is valid on %s (%d matching records)\n", ds.DatasetID, *report.MatchingCount)
				} else {
					fmt.Fprintf(w, "OK: query is valid on %s\n", ds.DatasetID)
				}
				return nil
			}
			fmt.Fprintf(w, "INVALID: %s: %s\n", report.APIError.ErrorCode, report.APIError.Message)
			for _, u := range report.UnknownFields {
				if len(u.Suggestions) > 0 {
					fmt.Fprintf(w, "  unknown field %q in %s; did you mean: %s\n", u.Name, u.Clause, strings.Join(u.Suggestions, ", "))
				} else {
					fmt.Fprintf(w, "  unknown field %q in %s\n", u.Name, u.Clause)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagWhere, "where", "", "ODSQL where expression to validate, e.g. \"population > 1000000\"")
	cmd.Flags().StringVar(&flagSelect, "select", "", "ODSQL select expression to validate, e.g. \"name, population\"")
	cmd.Flags().StringVar(&flagGroupBy, "group-by", "", "ODSQL group_by expression to validate, e.g. country_code")
	cmd.Flags().StringVar(&flagOrderBy, "order-by", "", "ODSQL order_by expression to validate, e.g. \"population desc\"")
	return cmd
}
