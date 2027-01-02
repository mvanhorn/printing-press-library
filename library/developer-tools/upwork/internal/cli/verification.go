// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
// pp:data-source live
package cli

import "github.com/spf13/cobra"

func newNovelVerificationCmd(flags *rootFlags) *cobra.Command {
	var value string
	cmd := &cobra.Command{Use: "verification", Short: "Separate verified payments, unverified buyers and missing evidence", Example: "upwork-pp-cli verification --query wordpress --json", Args: cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "verification")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.Get(cmd.Context(), "/listings/find", map[string]string{"query": value})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			result, err := analyzePage("verification", raw)
			if err != nil {
				return err
			}

			return flags.printJSON(cmd, result)
		}}
	cmd.Flags().StringVar(&value, "query", "wordpress", "Search terms")
	return cmd
}
