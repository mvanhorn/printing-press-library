// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelDebtCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "debt",
		Short:       "Debt answers: change between dates and debt-limit headroom",
		Example:     "  us-treasury-fiscaldata-pp-cli debt change --from 2025-01-01 --to 2025-12-31 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelDebtChangeCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelDebtLimitCmd(flags))
	return cmd
}
