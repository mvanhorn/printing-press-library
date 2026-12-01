// Copyright 2026 bobe and contributors. Licensed under Apache-2.0.
// pp:data-source local
package cli

import (
	"fmt"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/ops"
	"github.com/spf13/cobra"
)

func newNovelOpsCoverageCmd(flags *rootFlags) *cobra.Command {
	var f opsFlags
	var minimum int
	var statuses []string
	cmd := &cobra.Command{Use: "coverage", Short: "Find profile/day publishing shortfalls against an explicit target.",
		Long: "Use this command to find missing volume against an explicit profile/day publishing target. Do NOT use it for duplicate time slots; use 'ops collisions' instead. Cells below the target stay unknown unless snapshot scope, timezone, statuses and completeness establish the requested window.",
		Example: strings.Trim(`
  vistasocial-pp-cli ops coverage --from 2026-11-02 --to 2026-11-08 --timezone America/Monterrey --minimum 1 --agent
  vistasocial-pp-cli ops coverage --from 2026-11-02 --to 2026-11-08 --timezone America/Monterrey --minimum 2 --status SCHEDULED,PUBLISHED --profile-ids 12345 --agent`, "\n"),
		Annotations: opsAnnotations("--from=2026-11-02;--to=2026-11-08;--timezone=America/Monterrey;--minimum=1"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "ops coverage")
			}
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if err := validateOpsInputs(cmd, args, flags, f); err != nil {
				return err
			}
			if f.window.From == "" || f.window.To == "" || !cmd.Flags().Changed("timezone") || !cmd.Flags().Changed("minimum") {
				return usageErr(fmt.Errorf("--from, --to, --timezone and --minimum must be supplied explicitly"))
			}
			o := ops.CoverageOptions{WindowOptions: f.window, Minimum: minimum, Statuses: statuses}
			if _, err := ops.Coverage(nil, nil, o); err != nil {
				return usageErr(err)
			}
			history, reason, err := loadOpsObservations(cmd, flags, f.path)
			if err != nil {
				return err
			}
			result, err := ops.Coverage(coverageOpsSnapshot(history, o), latestOps(history, "profilesSearch", nil), o)
			if err != nil {
				return usageErr(err)
			}
			return printOps(cmd, flags, result, reason)
		}}
	addOpsFlags(cmd, &f, true)
	cmd.Flags().IntVar(&minimum, "minimum", 1, "Explicit minimum qualifying publications per profile per local calendar day")
	cmd.Flags().StringSliceVar(&statuses, "status", []string{"SCHEDULED"}, "Exact publication statuses counted toward the explicit publishing target")
	return cmd
}
