// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelQueueCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "queue",
		Short:       "Plan generations in a local queue file: add, price (estimate), hand off to Flow in the browser, then collect the results",
		Example:     "  flow-pp-cli queue collect shots.json --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelQueueCollectCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelQueueEstimateCmd(flags))
	return cmd
}
