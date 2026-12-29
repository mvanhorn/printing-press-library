// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newWaitCmd(flags *rootFlags) *cobra.Command {
	var maxWait string

	cmd := &cobra.Command{
		Use:   "wait [job-id]",
		Short: "Wait until a job succeeds, fails or is cancelled, then print the job",
		Long: strings.TrimSpace(`
Wait for one job to reach a terminal status using the gateway's 30-second
status long-poll, then print the full job snapshot (result files, billing,
final provider) and record it in the local ledger.

Exit codes: 0 succeeded, 2 usage error, 4 auth error, 5 job failed,
cancelled or still running when --max-wait ran out.`),
		Example: strings.Trim(`
  yir-pp-cli wait job_123
  yir-pp-cli wait job_123 --max-wait 20m --agent --select status,result.files.url,billing.total_charged_by_yir`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:typed-exit-codes": "0,2,4,5",
			"pp:data-source":      "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "wait")
			}
			if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("job-id is required"))
			}
			limit, err := yirMaxWait(maxWait)
			if err != nil {
				return usageErr(err)
			}
			id := strings.TrimSpace(args[0])
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), limit+flags.timeout)
			defer cancel()
			raw, err := yirWaitJob(ctx, c, id, limit, cmd.ErrOrStderr())
			if err != nil {
				return yirAPIError(cmd.OutOrStdout(), err, flags)
			}
			job, err := yirParseJob(raw)
			if err != nil {
				return apiErr(err)
			}
			yirRecordJob(cmd.Context(), raw, map[string]any{"waited_by": "wait"}, cmd.ErrOrStderr())
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %s\n", job.ID, job.Status, job.Model)
				if job.FinalProvider != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "served by: %s\n", job.FinalProvider)
				}
				if job.Billing != nil {
					fmt.Fprintf(cmd.OutOrStdout(), "charged: $%s (%s)\n", job.Billing.TotalChargedByYir, job.Billing.Status)
				}
				if job.Result != nil {
					for _, f := range job.Result.Files {
						fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", f.MediaType, f.URL)
					}
				}
			} else if err := printJSONFiltered(cmd.OutOrStdout(), json.RawMessage(raw), flags); err != nil {
				return err
			}
			return yirJobOutcomeErr(job)
		},
	}
	cmd.Flags().StringVar(&maxWait, "max-wait", "10m", "Give up after this long (90s, 10m, 1h); the job keeps running on the gateway")
	return cmd
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newWaitCmd(flags))
	})
}
