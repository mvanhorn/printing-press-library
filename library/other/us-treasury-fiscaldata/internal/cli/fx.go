// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelFxCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "fx",
		Short:       "Treasury reporting exchange-rate answers",
		Example:     "  us-treasury-fiscaldata-pp-cli fx rate canada --as-of 2026-11-15 --amount 2500 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelFxRateCmd(flags))
	return cmd
}
