// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
// pp:data-source live
package cli

import "github.com/spf13/cobra"

func newNovelQuestionsCmd(flags *rootFlags) *cobra.Command {
	var value string
	cmd := &cobra.Command{Use: "questions", Short: "Separate visible questions from other comments and preserve reply labels", Example: "facebook-pp-cli questions --post wpbeginnershelp/29796644726619126 --json", Args: cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "questions")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.Get(cmd.Context(), "/posts/thread", map[string]string{"post": value})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			result, err := analyzePage("questions", raw)
			if err != nil {
				return err
			}

			return flags.printJSON(cmd, result)
		}}
	cmd.Flags().StringVar(&value, "post", "wpbeginnershelp/29796644726619126", "Group/post ID or permalink")
	return cmd
}
