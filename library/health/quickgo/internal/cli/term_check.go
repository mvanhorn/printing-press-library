// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/quickgo/internal/client"
)

type termCheckRow struct {
	Input      string   `json:"input"`
	Status     string   `json:"status"`
	PrimaryID  string   `json:"primary_id"`
	Name       string   `json:"name"`
	ReplacedBy []string `json:"replaced_by"`
	Consider   []string `json:"consider"`
	Suggested  string   `json:"suggested"`
}

func newNovelTermCheckCmd(flags *rootFlags) *cobra.Command {
	var flagFile string
	var flagCleaned bool

	cmd := &cobra.Command{
		Use:   "check [GO-ID...]",
		Short: "Find obsolete or secondary GO IDs in a term list and get the replacement IDs.",
		Long: "Looks up every GO ID and classifies it as ok, secondary (an alternate ID that QuickGO maps to a different primary ID), " +
			"obsolete (with replaced_by and consider suggestions) or not_found. --cleaned prints only the suggested primary IDs, " +
			"one per line, ready to feed back into another command.",
		Example:     "  quickgo-pp-cli term check GO:0000004 GO:0000108 GO:0006915 --agent\n  quickgo-pp-cli term check --file terms.txt --cleaned",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "mcp:read-flags": "file"},
		RunE: func(cmd *cobra.Command, args []string) error {
			ids, err := qgSplitIDs(args, flagFile)
			if err != nil {
				return usageErr(err)
			}
			if err := qgRequireArgs(cmd, ids, "GO term ID"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "term check")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			rows := make([]termCheckRow, 0, len(ids))
			// One request per ID: QuickGO returns the primary term for a secondary ID,
			// so a batched response cannot be mapped back to the inputs reliably.
			for _, id := range ids {
				row := termCheckRow{Input: id, ReplacedBy: []string{}, Consider: []string{}}
				terms, err := qgTerms(ctx, c, []string{id}, "/complete")
				if err != nil {
					var apiErr *client.APIError
					if errors.As(err, &apiErr) && (apiErr.StatusCode == 400 || apiErr.StatusCode == 404) {
						row.Status = "not_found"
						rows = append(rows, row)
						continue
					}
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if len(terms) == 0 {
					row.Status = "not_found"
					rows = append(rows, row)
					continue
				}
				t := terms[0]
				row.PrimaryID, row.Name = t.ID, t.Name
				row.Suggested = t.ID
				switch {
				case t.IsObsolete:
					row.Status = "obsolete"
					row.Suggested = ""
					for _, r := range t.Replacements {
						if r.Type == "replaced_by" {
							row.ReplacedBy = append(row.ReplacedBy, r.ID)
						} else {
							row.Consider = append(row.Consider, r.ID)
						}
					}
					if len(row.ReplacedBy) == 1 {
						row.Suggested = row.ReplacedBy[0]
					}
				case !strings.EqualFold(t.ID, id):
					row.Status = "secondary"
				default:
					row.Status = "ok"
				}
				rows = append(rows, row)
			}
			if flagCleaned {
				seen := map[string]bool{}
				for _, r := range rows {
					if r.Suggested != "" && !seen[r.Suggested] {
						seen[r.Suggested] = true
						fmt.Fprintln(cmd.OutOrStdout(), r.Suggested)
					}
				}
				return nil
			}
			return qgEmit(cmd, flags, rows)
		},
	}
	cmd.Flags().StringVar(&flagFile, "file", "", "File with one GO ID per line ('#' comments allowed)")
	cmd.Flags().BoolVar(&flagCleaned, "cleaned", false, "Print only the cleaned primary ID list, one per line")
	return cmd
}
