// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
// pp:data-source live
package cli

import "github.com/spf13/cobra"

func newNovelRestrictionsCmd(flags *rootFlags) *cobra.Command {
	var value string
	cmd := &cobra.Command{Use: "restrictions", Short: "Highlight promotion and contact restrictions alongside the full visible rules", Example: "facebook-pp-cli restrictions --group wpnontech --json", Args: cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "restrictions")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.Get(cmd.Context(), "/groups/info", map[string]string{"group": value})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			result, err := analyzePage("restrictions", raw)
			if err != nil {
				return err
			}

			return flags.printJSON(cmd, result)
		}}
	cmd.Flags().StringVar(&value, "group", "wpnontech", "Group slug or ID")
	return cmd
}
