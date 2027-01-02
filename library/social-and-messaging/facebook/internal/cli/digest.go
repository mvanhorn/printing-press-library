// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
// pp:data-source live
package cli

import (
	"encoding/json"

	"github.com/spf13/cobra"
)

func digest(posts []map[string]any) map[string]any {
	linked, missing := []map[string]any{}, []map[string]any{}
	seen := map[string]bool{}
	for _, post := range posts {
		link, _ := post["url"].(string)
		if link == "" {
			missing = append(missing, post)
			continue
		}
		if !seen[link] {
			linked = append(linked, post)
			seen[link] = true
		}
	}
	return map[string]any{"linked": linked, "missingLink": missing, "duplicates": len(posts) - len(linked) - len(missing)}
}

func newNovelDigestCmd(flags *rootFlags) *cobra.Command {
	var group string
	cmd := &cobra.Command{Use: "digest", Short: "Separate unique group permalinks from posts missing a link", Example: "facebook-pp-cli digest --group wpbeginnershelp --json", Args: cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "digest")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.Get(cmd.Context(), "/groups/feed", map[string]string{"group": group})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var page struct{ Posts []map[string]any }
			if err = json.Unmarshal(raw, &page); err != nil {
				return err
			}
			result := digest(page.Posts)
			result["group"] = group
			return flags.printJSON(cmd, result)
		}}
	cmd.Flags().StringVar(&group, "group", "wpbeginnershelp", "Accessible group slug or ID")
	return cmd
}
