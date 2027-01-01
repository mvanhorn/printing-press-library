// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelRoadWeatherCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "road-weather",
		Short:       "Work with road weather",
		Example:     "  digitraffic-fi-pp-cli road-weather near 61.4978,23.7610 --n 3",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelRoadWeatherNearCmd(flags))
	return cmd
}
