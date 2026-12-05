// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelTidesCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "tides",
		Short:       "Work with tides",
		Example:     "  noaa-tides-pp-cli tides near --lat 38.0 --lon -122.97 --date tomorrow --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelTidesNearCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelTidesWindowCmd(flags))
	return cmd
}
