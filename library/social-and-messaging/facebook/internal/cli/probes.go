// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

// previewCommand reports a --dry-run under the command's canonical path, so an
// alias or a renamed leaf still names the command that would have run.
func previewCommand(cmd *cobra.Command, flags *rootFlags, detail ...string) error {
	path := strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name()+" ")
	return writeDryRun(cmd.OutOrStdout(), flags, strings.Join(append([]string{path}, detail...), " "))
}
