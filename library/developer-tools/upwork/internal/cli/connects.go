// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
// pp:data-source live
package cli

import "github.com/spf13/cobra"

func newNovelConnectsCmd(flags *rootFlags) *cobra.Command {
	var value string
	cmd := &cobra.Command{Use: "connects", Short: "Calculate the Connects shortfall for a job without applying", Example: "upwork-pp-cli connects --id ~022138013448138754940 --json", Args: cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "connects")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.Get(cmd.Context(), "/listings/detail", map[string]string{"id": value})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			result, err := analyzePage("connects", raw)
			if err != nil {
				return err
			}

			return flags.printJSON(cmd, result)
		}}
	cmd.Flags().StringVar(&value, "id", "~022138013448138754940", "Job ID or URL")
	return cmd
}
