// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written commands: fresh, find, project, bids. Preserved across reprints.

package cli

import (
	"time"

	"github.com/spf13/cobra"
)

// pp:data-source live
func newNovelFindCmd(flags *rootFlags) *cobra.Command {
	o := &searchOpts{}
	cmd := &cobra.Command{
		Use:   "find",
		Short: "Search open projects live, newest first, with budget and employer filters",
		Long: `Search projects that are open for bidding, newest first. The same filters and
output as fresh, without a default time window. For full-text search over a
local copy, use sync and then search.`,
		Example: `  freelancer-pp-cli find --query "wordpress critical error" --type fixed --limit 20 --json
  freelancer-pp-cli find --skills 69 --languages es --max-budget-usd 500 --json
  freelancer-pp-cli find --query laravel --minutes 360 --payment-verified --json`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"pp:data-source": "live", "pp:method": "GET", "pp:path": activeProjectsPath, "mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.validate(); err != nil {
				return usageErr(err)
			}
			if flags.dryRun {
				return writeDryRun(cmd.OutOrStdout(), flags, "GET "+activeProjectsPath)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			report, err := fetchPostings(cmd.Context(), c, *o, time.Now())
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			return emitJSON(cmd, flags, report)
		},
	}
	addSearchFlags(cmd, o)
	cmd.Flags().IntVar(&o.minutes, "minutes", 0, "Only postings submitted in the last N minutes (default: no window)")
	return cmd
}
