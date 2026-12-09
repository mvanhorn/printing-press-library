// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/cliutil"
)

func newDownloadCmd(flags *rootFlags) *cobra.Command {
	var outDir string

	cmd := &cobra.Command{
		Use:   "download [job-id]",
		Short: "Save a succeeded job's result files and a JSON sidecar before the signed URLs expire",
		Long: strings.TrimSpace(`
Read the job, fetch fresh short-lived result URLs and save every result file
as <job-id>-<n>.<ext> under --out, plus <job-id>.json with the model, serving
channel and charged amount. The job is recorded in the local ledger with the
saved paths.

Exit codes: 0 saved, 2 usage error, 3 job not found, 4 auth error, 5 the job
has not succeeded or a download failed.`),
		Example: strings.Trim(`
  yir-pp-cli download job_123
  yir-pp-cli download job_123 --out ./assets --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:local-write":     "true",
			"pp:data-source":      "live",
			"pp:typed-exit-codes": "0,2,3,4,5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "download")
			}
			if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("job-id is required"))
			}
			id := strings.TrimSpace(args[0])
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.GetNoCache(cmd.Context(), yirJobPath(id), nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			job, err := yirParseJob(raw)
			if err != nil {
				return apiErr(err)
			}
			if job.Status != "succeeded" {
				hint := ""
				if !yirTerminal(job.Status) {
					hint = fmt.Sprintf("; run 'yir-pp-cli wait %s' first", id)
				}
				return apiErr(fmt.Errorf("job %s is %s, nothing to download%s", id, job.Status, hint))
			}
			if cliutil.IsVerifyEnv() {
				return printJSONFiltered(cmd.OutOrStdout(), yirJobSummary(job), flags)
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), 30*time.Minute)
			defer cancel()
			saved, sidecar, err := yirDownloadResults(ctx, flags, job, outDir)
			if err != nil {
				return apiErr(err)
			}
			paths := make([]string, 0, len(saved))
			for _, f := range saved {
				paths = append(paths, f.Path)
			}
			yirRecordJob(cmd.Context(), raw, map[string]any{"saved_files": paths, "sidecar": sidecar}, cmd.ErrOrStderr())
			out := yirJobSummary(job)
			out["files"] = saved
			out["sidecar"] = sidecar
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				for _, f := range saved {
					fmt.Fprintf(cmd.OutOrStdout(), "saved %s (%s, %d bytes)\n", f.Path, f.MediaType, f.Bytes)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "sidecar %s\n", sidecar)
				return nil
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), out, flags, "job_id", "files", "sidecar", "charged_usd", "final_provider")
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "./yir-output", "Directory to save result files and the JSON sidecar into")
	return cmd
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newDownloadCmd(flags))
	})
}
