// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import "github.com/spf13/cobra"

// Press 4.36.2 omits this guard when learning is off and refresh is on.
// Help must work without creating an index or opening a browser tab.
func commandIsHelpInvocation(cmd *cobra.Command) bool {
	return cmd != nil && (cmd.Name() == "help" || cmd.Flags().Changed("help"))
}
