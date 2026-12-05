// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelGeneCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "gene",
		Short:       "Work with gene",
		Example:     "  quickgo-pp-cli gene evidence P04637 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelGeneEvidenceCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelGeneProfileCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelGeneSharedCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelGeneSlimCmd(flags))
	return cmd
}
