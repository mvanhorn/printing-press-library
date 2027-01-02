// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source computed

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/health/npi-registry/internal/npi"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newValidateCmd(flags))
	})
}

type validateRow struct {
	NPI    string `json:"npi"`
	Valid  bool   `json:"valid"`
	Reason string `json:"reason,omitempty"`
}

func newValidateCmd(flags *rootFlags) *cobra.Command {
	var failInvalid bool
	cmd := &cobra.Command{
		Use:   "validate [npi...]",
		Short: "Check NPI check digits offline (Luhn over the 80840 prefix); no API call",
		Long: strings.Trim(`
Check that each NPI is 10 digits, starts with 1 or 2, and carries the correct
Luhn check digit computed over the "80840" prefix. Runs offline and spends no
registry queries. A valid check digit does not mean the NPI was ever issued;
use 'providers get' or 'roster check' to confirm it exists and is active.`, "\n"),
		Example: strings.Trim(`
  npi-registry-pp-cli validate 1003000126 1234567890
  npi-registry-pp-cli validate 1003000126,1174173272 --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "computed",
			"pp:happy-args":  "npi=1003000126",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "validate")
			}
			numbers := splitNPIArgs(args, "")
			if len(numbers) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one NPI is required"))
			}
			rows := make([]validateRow, 0, len(numbers))
			bad := 0
			for _, n := range numbers {
				ok, why := npi.ValidCheckDigit(n)
				if !ok {
					bad++
				}
				rows = append(rows, validateRow{NPI: n, Valid: ok, Reason: why})
			}
			if err := emitRows(cmd, flags, rows, "No NPIs given."); err != nil {
				return err
			}
			if failInvalid && bad > 0 {
				return usageErr(fmt.Errorf("%d of %d NPIs failed check-digit validation", bad, len(numbers)))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&failInvalid, "fail-invalid", false, "Exit 2 when any NPI fails validation (for scripts and CI)")
	return cmd
}
