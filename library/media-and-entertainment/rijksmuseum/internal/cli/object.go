// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelObjectCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "object",
		Short:       "Resolve objects and get their images, citations, and related works",
		Example:     "  rijksmuseum-pp-cli object cite SK-C-5 --style chicago",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelObjectCiteCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelObjectRelatedCmd(flags))
	return cmd
}
