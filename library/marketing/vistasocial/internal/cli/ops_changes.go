// Copyright 2026 bobe and contributors. Licensed under Apache-2.0.
// pp:data-source local
package cli

import (
	"fmt"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/ops"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
	"strings"
)

func newNovelOpsChangesCmd(flags *rootFlags) *cobra.Command {
	var f opsFlags
	var operation string
	cmd := &cobra.Command{Use: "changes", Short: "Compare compatible observations without confusing scope departure with deletion.",
		Long: "Use this command to inspect observed record changes between two compatible snapshots. Do NOT use it for current connection risks; use 'ops readiness' instead. The latest snapshot is compared only to an older snapshot with the same operation, filters, projection and account scope. Departures from partial snapshots are suppressed; left_scope never proves deletion.",
		Example: strings.Trim(`
  vistasocial-pp-cli ops changes --agent
  vistasocial-pp-cli ops changes --operation profilesSearch --limit 50 --agent`, "\n"), Annotations: opsAnnotations(""),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "ops changes")
			}
			if err := validateOpsInputs(cmd, args, flags, f); err != nil {
				return err
			}
			op, ok := vista.Lookup(operation)
			if !ok || !op.ReadOnly {
				return usageErr(fmt.Errorf("--operation must name a known read-only operation; use api operations"))
			}
			history, reason, err := loadOpsObservations(cmd, flags, f.path)
			if err != nil {
				return err
			}
			selected := make([]snapshots.Snapshot, 0)
			for _, s := range history {
				if s.Operation == op.OperationID {
					selected = append(selected, s)
				}
			}
			return printOps(cmd, flags, ops.Changes(selected, f.window.Limit), reason)
		}}
	addOpsFlags(cmd, &f, false)
	cmd.Flags().StringVar(&operation, "operation", "postsSearch", "Read operation whose two compatible retained observations should be compared")
	return cmd
}
