// Copyright 2026 bobe and contributors. Licensed under Apache-2.0.
// pp:data-source local
package cli

import (
	"fmt"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/ops"
	"github.com/spf13/cobra"
	"strings"
	"time"
)

func newNovelOpsWaitingCmd(flags *rootFlags) *cobra.Command {
	var f opsFlags
	var older string
	cmd := &cobra.Command{Use: "waiting", Short: "List oldest unanswered inbound items with profile and evidence links.",
		Long: "Inspect the latest compatible inbox snapshot captured with has_replies=false. Seen/read and acknowledged/completed are not evidence of a reply. Age is measured from the received timestamp; partial snapshots never establish a complete backlog count.",
		Example: strings.Trim(`
  vistasocial-pp-cli ops waiting --older-than 24h --agent
  vistasocial-pp-cli ops waiting --older-than 2d --profile-ids 12345 --limit 20 --agent`, "\n"), Annotations: opsAnnotations(""),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "ops waiting")
			}
			if err := validateOpsInputs(cmd, args, flags, f); err != nil {
				return err
			}
			d, err := cliutil.ParseDurationLoose(older)
			if err != nil || d < 0 {
				return usageErr(fmt.Errorf("--older-than must be a nonnegative duration such as 24h or 2d"))
			}
			o := ops.WaitingOptions{WindowOptions: f.window, Now: time.Now(), OlderThan: d}
			if _, err = ops.Waiting(nil, nil, o); err != nil {
				return usageErr(err)
			}
			history, reason, err := loadOpsObservations(cmd, flags, f.path)
			if err != nil {
				return err
			}
			result, err := ops.Waiting(unansweredOpsWindowSnapshot(history, o), latestOps(history, "profilesSearch", nil), o)
			if err != nil {
				return usageErr(err)
			}
			return printOps(cmd, flags, result, reason)
		}}
	addOpsFlags(cmd, &f, true)
	cmd.Flags().StringVar(&older, "older-than", "0h", "Only show unanswered items at least this old, such as 24h or 2d")
	return cmd
}
