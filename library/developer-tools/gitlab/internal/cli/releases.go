// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelReleasesCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "releases",
		Short:       "Work with releases",
		Example:     "  gitlab-pp-cli releases diff gitlab-org/gitlab-runner v17.5.0 v17.6.0 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelReleasesDiffCmd(flags))
	return cmd
}
