// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelBookCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "book",
		Short:       "Order book liquidity (depth bands) and slippage (impact) analytics",
		Example:     "  kraken-pp-cli book depth BTC/USD --bands 0.1,0.5,1 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelBookDepthCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelBookImpactCmd(flags))
	return cmd
}
