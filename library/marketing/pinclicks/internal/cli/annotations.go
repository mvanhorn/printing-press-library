// Copyright 2026 ElizabethcStone and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelAnnotationsCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "annotations",
		Short:       "Work with annotations",
		Example:     "  pinclicks-pp-cli annotations gap 191051209189753405 --keyword 'self care' --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelAnnotationsGapCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelAnnotationsTopCmd(flags))
	return cmd
}
