// Copyright 2026 bobe and contributors. Licensed under Apache-2.0.
// pp:data-source local
package cli

import (
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/ops"
	"github.com/spf13/cobra"
	"strings"
)

func newNovelOpsCollisionsCmd(flags *rootFlags) *cobra.Command {
	var f opsFlags
	cmd := &cobra.Command{Use: "collisions", Short: "Find distinct scheduled posts sharing a profile and instant.",
		Long: "Use this command to find distinct scheduled posts sharing the same profile and timestamp. Do NOT use it for empty calendar days; use 'ops coverage' instead. Simultaneous posts on different profiles are excluded. Results identify candidates, not accidental intent; partial snapshots cannot clear the whole calendar.",
		Example: strings.Trim(`
  vistasocial-pp-cli ops collisions --agent
  vistasocial-pp-cli ops collisions --profile-ids 12345 --from 2026-11-02 --to 2026-11-08 --agent`, "\n"), Annotations: opsAnnotations(""),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "ops collisions")
			}
			if err := validateOpsInputs(cmd, args, flags, f); err != nil {
				return err
			}
			if _, err := ops.Collisions(nil, f.window); err != nil {
				return usageErr(err)
			}
			history, reason, err := loadOpsObservations(cmd, flags, f.path)
			if err != nil {
				return err
			}
			result, err := ops.Collisions(scheduledOpsWindowSnapshot(history, f.window), f.window)
			if err != nil {
				return usageErr(err)
			}
			return printOps(cmd, flags, result, reason)
		}}
	addOpsFlags(cmd, &f, true)
	return cmd
}
