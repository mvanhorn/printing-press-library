// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/npi"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		if parent, _, err := root.Find([]string{"providers"}); err == nil && parent != root {
			addNovelCommandIfAbsent(parent, newProvidersSummaryCmd(flags))
			addNovelCommandIfAbsent(parent, newProvidersFlattenCmd(flags))
		}
	})
}

type summaryRow struct {
	npi.Summary
	Found bool   `json:"found"`
	Error string `json:"error,omitempty"`
}

func newProvidersSummaryCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{
		Use:   "summary [npi...]",
		Short: "One line per NPI: name, type, status, primary taxonomy, practice location, phone",
		Long: strings.Trim(`
Look up each NPI live and print a compact summary: name (or organization
name), NPI-1/NPI-2 type, status, primary taxonomy, primary practice location,
and phone. Each record is also cached locally for 'providers diff'.`, "\n"),
		Example: strings.Trim(`
  npi-registry-pp-cli providers summary 1003000126
  npi-registry-pp-cli providers summary 1003000126 1174173272 --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "npi=1003000126",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "providers summary")
			}
			numbers := splitNPIArgs(args, "")
			if len(numbers) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one NPI is required"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			db, err := openSnapshotStore(ctx, dbPath, flags.dataSource != "local")
			if err != nil {
				return err
			}
			defer closeSnapshotStore(db)
			rows := make([]summaryRow, 0, len(numbers))
			invalid, failed, missing := 0, 0, 0
			var firstErr error
			for _, l := range lookupNPIs(ctx, c, db, numbers, 0, flags.dataSource == "local") {
				r := summaryRow{Summary: npi.Summary{NPI: l.NPI}}
				switch {
				case l.Invalid != "":
					r.Error = "invalid NPI: " + l.Invalid
					invalid++
				case l.Err != nil:
					r.Error = l.Err.Error()
					failed++
					if firstErr == nil {
						firstErr = l.Err
					}
				case l.Provider == nil && flags.dataSource == "local":
					r.Error = "not in the local cache (--data-source local makes no registry calls)"
					missing++
				case l.Provider == nil:
					r.Error = "not found in the NPI Registry"
					missing++
				default:
					r.Summary, r.Found = npi.Summarize(*l.Provider), true
				}
				rows = append(rows, r)
			}
			if err := emitRows(cmd, flags, rows, "No NPIs given."); err != nil {
				return err
			}
			// When nothing resolved, exit with the code for the dominant cause.
			if invalid+failed+missing == len(numbers) {
				switch {
				case failed > 0:
					return classifyAPIErrorOnly(firstErr)
				case missing > 0:
					return notFoundErr(fmt.Errorf("none of the %d NPIs were found in the registry", len(numbers)))
				default:
					return usageErr(fmt.Errorf("all %d NPIs have invalid check digits", invalid))
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
