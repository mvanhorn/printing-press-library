// Copyright 2026 bobe and contributors. Licensed under Apache-2.0.
// pp:data-source local
package cli

import (
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/ops"
	"github.com/spf13/cobra"
	"strings"
	"time"
)

func newNovelOpsReadinessCmd(flags *rootFlags) *cobra.Command {
	var f opsFlags
	cmd := &cobra.Command{Use: "readiness", Short: "Find scheduled posts exposed to unhealthy or unknown profile connections.",
		Long: "Use this command to find upcoming scheduled posts on profiles whose connection status is not healthy. Do NOT use it for historical record changes; use 'ops changes' instead. Exact vendor health states and status_detail are preserved. Missing status stays unknown; an exposure does not predict a definite publication failure.",
		Example: strings.Trim(`
  vistasocial-pp-cli ops readiness --agent
  vistasocial-pp-cli ops readiness --profile-ids 12345 --from 2026-11-02 --to 2026-11-08 --agent`, "\n"), Annotations: opsAnnotations(""),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "ops readiness")
			}
			if err := validateOpsInputs(cmd, args, flags, f); err != nil {
				return err
			}
			if _, err := ops.Readiness(nil, nil, f.window, time.Now()); err != nil {
				return usageErr(err)
			}
			history, reason, err := loadOpsObservations(cmd, flags, f.path)
			if err != nil {
				return err
			}
			result, err := ops.Readiness(scheduledOpsWindowSnapshot(history, f.window), latestOps(history, "profilesSearch", nil), f.window, time.Now())
			if err != nil {
				return usageErr(err)
			}
			return printOps(cmd, flags, result, reason)
		}}
	addOpsFlags(cmd, &f, true)
	return cmd
}
