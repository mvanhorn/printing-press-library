// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelWatchCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "watch",
		Short:       "Work with watch",
		Example:     "  asin-pp-cli watch add B09DFCB66S --target-rule p10:90d --max-credits 1 --dry-run",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelWatchAddCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelWatchSetCmd(flags))
	return cmd
}
