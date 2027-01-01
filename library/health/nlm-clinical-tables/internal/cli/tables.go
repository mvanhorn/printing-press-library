// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source computed
// pp:novel-static-reference

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

func newNovelTablesCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tables [table]",
		Short: "List every table with its API version, code field, default display and search fields, and extra fields.",
		Long: "List the Clinical Table Search Service tables this CLI knows, with each table's API path, " +
			"code field, default display (df) and search (sf) fields, and useful extra (ef) fields. " +
			"Pass a table name for one table. The registry is built in; the service has no table-listing endpoint.",
		Example: strings.Trim(`
  nlm-clinical-tables-pp-cli tables
  nlm-clinical-tables-pp-cli tables icd10cm --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "computed"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tables")
			}
			rows := nlm.Tables()
			if len(args) > 0 {
				t, err := lookupTableArg(args[0])
				if err != nil {
					return err
				}
				rows = []nlm.Table{t}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			items := make([]map[string]any, 0, len(rows))
			for _, t := range rows {
				items = append(items, map[string]any{
					"command":    t.Command,
					"title":      t.Title,
					"path":       t.SearchPath(),
					"code_field": t.CodeField,
					"display":    strings.Join(t.Display, ","),
				})
			}
			if err := printAutoTable(cmd.OutOrStdout(), items); err != nil {
				return err
			}
			if len(rows) == 1 {
				t := rows[0]
				fmt.Fprintf(cmd.OutOrStdout(), "\nsearch fields: %s\nextra fields: %s\ndocs: %s\n", strings.Join(t.Search, ","), strings.Join(t.Extra, ","), t.Doc)
			}
			return nil
		},
	}
	return cmd
}
