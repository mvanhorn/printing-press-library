// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// requireExplicitYes gates destructive mutations. It requires --yes to be
// explicitly passed with a true value on the command line rather than trusting
// rootFlags.yes: --agent implies --yes for safe prompts, and neither --agent
// alone nor --yes=false may authorize a destructive call.
func requireExplicitYes(cmd *cobra.Command, action string) error {
	if cmd.Flags().Changed("yes") {
		if yes, err := cmd.Flags().GetBool("yes"); err == nil && yes {
			return nil
		}
	}
	return fmt.Errorf("%s is destructive and irreversible: re-run with an explicit --yes (--agent alone does not authorize it)", action)
}
