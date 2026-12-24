// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelMergeRequestsCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "merge-requests",
		Short:       "Work with merge requests",
		Example:     "  gitlab-pp-cli merge-requests digest gitlab-org/gitlab-runner 1 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelMergeRequestsDigestCmd(flags))
	return cmd
}
