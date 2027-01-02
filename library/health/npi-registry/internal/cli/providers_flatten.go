// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/npi"
)

func newProvidersFlattenCmd(flags *rootFlags) *cobra.Command {
	var by string
	var fromStdin bool
	var dbPath string
	cmd := &cobra.Command{
		Use:   "flatten [npi...]",
		Short: "Flatten NPI records into rows: one per provider, taxonomy, or address",
		Long: strings.Trim(`
Turn nested NPI records into flat rows for spreadsheets and pipelines.
--by provider gives one row per NPI (primary taxonomy and practice location),
--by taxonomy one row per taxonomy with its license, --by address one row per
mailing address and practice location. Pass NPIs to look them up live, or
--stdin to flatten JSON piped from 'providers search --json'.`, "\n"),
		Example: strings.Trim(`
  npi-registry-pp-cli providers flatten 1003000126 --by taxonomy
  npi-registry-pp-cli providers flatten 1003000126 --by address --csv
  npi-registry-pp-cli providers search --last-name smith --state WA --json | npi-registry-pp-cli providers flatten --stdin`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "npi=1003000126;--by=taxonomy",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "providers flatten")
			}
			numbers := splitNPIArgs(args, "")
			if len(numbers) == 0 && !fromStdin {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass one or more NPIs, or --stdin with search JSON"))
			}
			switch by {
			case "provider", "taxonomy", "address":
			default:
				return usageErr(fmt.Errorf("--by must be provider, taxonomy, or address (got %q)", by))
			}
			var providers []npi.Provider
			if fromStdin {
				data, err := io.ReadAll(cmd.InOrStdin())
				if err != nil {
					return err
				}
				ps, err := npi.ParseResults(data)
				if err != nil {
					return usageErr(fmt.Errorf("--stdin expects NPI Registry JSON: %w", err))
				}
				providers = append(providers, ps...)
			}
			if len(numbers) > 0 {
				ctx, cancel := boundCtx(cmd.Context(), flags)
				defer cancel()
				if err := requireValidNPIs(numbers); err != nil {
					return err
				}
				c, err := flags.newClient()
				if err != nil {
					return err
				}
				db, err := openSnapshotStore(ctx, dbPath, flags.dataSource != "local")
				if err != nil {
					return err
				}
				defer closeSnapshotStore(db)
				for _, l := range lookupNPIs(ctx, c, db, numbers, 0, flags.dataSource == "local") {
					switch {
					case l.Invalid != "":
						return usageErr(fmt.Errorf("invalid NPI %s: %s", l.NPI, l.Invalid))
					case l.Err != nil:
						return classifyAPIError(cmd.OutOrStdout(), l.Err, flags)
					case l.Provider != nil:
						providers = append(providers, *l.Provider)
					default:
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: NPI %s not found in the registry\n", l.NPI)
					}
				}
			}
			rows, err := npi.Flatten(providers, by)
			if err != nil {
				return usageErr(err)
			}
			return emitRows(cmd, flags, rows, "No records to flatten.")
		},
	}
	cmd.Flags().StringVar(&by, "by", "provider", "Row grain: provider, taxonomy, or address")
	cmd.Flags().BoolVar(&fromStdin, "stdin", false, "Read NPI Registry JSON (search or get output) from stdin")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
