// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/cliutil"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newWaitCmd(flags))
	})
}

func newWaitCmd(flags *rootFlags) *cobra.Command {
	var flagInterval, flagWaitTimeout, flagSave string

	cmd := &cobra.Command{
		Use:   "wait <job-id>",
		Short: "Block until a download job finishes, with progress, then print (or save) the file",
		Long: `Poll one job until it reaches a final status, backing off from --interval up
to 60s like the official SDKs, and print the finished job. With --save the
hosted file is downloaded into that directory. The job is recorded in local
history.

Exit codes: 0 completed, 3 media not found, 2 request rejected, 5 job failed or
still running at --wait-timeout.

Use this command to block on one job you already submitted. Do NOT use it to
refresh many unfinished jobs; use 'reconcile' instead. Do NOT use it to read a
job once without waiting; use 'huntapi-jobs' instead.`,
		Example: `  huntapi-pp-cli wait 01JD8Q5V4ZK3 --save ./media
  huntapi-pp-cli wait 01JD8Q5V4ZK3 --wait-timeout 10m --json`,
		Annotations: map[string]string{
			"mcp:read-only":   "false",
			"mcp:write-flags": "save",
			"pp:data-source":  "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "wait")
			}
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("wait takes exactly one job id"))
			}
			interval, err := parseLooseDuration(firstNonEmpty(flagInterval, "3s"))
			if err != nil || interval <= 0 {
				return usageErr(fmt.Errorf("invalid --interval %q", flagInterval))
			}
			timeout, err := parseLooseDuration(firstNonEmpty(flagWaitTimeout, "30m"))
			if err != nil {
				return usageErr(fmt.Errorf("invalid --wait-timeout %q", flagWaitTimeout))
			}
			if cliutil.IsDogfoodEnv() && timeout > 25*time.Second {
				timeout = 25 * time.Second
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := jobCtx(cmd, flags)
			defer cancel()
			db := openHuntStoreForWrite(ctx, cmd.ErrOrStderr())
			if db != nil {
				defer db.Close()
			}
			id := strings.TrimSpace(args[0])
			job, waitErr := waitForJob(ctx, c, id, waitOptions{Interval: interval, Timeout: timeout, Quiet: flags.quiet}, cmd.ErrOrStderr())
			if job.ID == "" && httpStatusOf(waitErr) == http.StatusNotFound {
				if err := markJobGone(ctx, db, id); err != nil {
					warnf(cmd.ErrOrStderr(), "%v", err)
				}
			}
			if job.ID == "" {
				if waitErr == nil {
					waitErr = fmt.Errorf("job %s: empty response", id)
				}
				return classifyAPIError(cmd.ErrOrStderr(), waitErr, flags)
			}
			if prior, ok, _ := getHuntJob(ctx, db, job.ID); ok {
				job.LocalPath = firstNonEmpty(job.LocalPath, prior.LocalPath)
				job.SHA256 = firstNonEmpty(job.SHA256, prior.SHA256)
				if job.Bytes == 0 {
					job.Bytes = prior.Bytes
				}
			}
			if err := upsertHuntJob(ctx, db, job); err != nil {
				warnf(cmd.ErrOrStderr(), "%v", err)
			}
			var outcome error
			switch {
			case errors.Is(waitErr, errJobWaitTimeout):
				if !cliutil.IsDogfoodEnv() {
					outcome = apiErr(fmt.Errorf("job %s still %s after %s; run wait again later", job.ID, firstNonEmpty(job.Status, "pending"), timeout))
				}
			case waitErr != nil:
				return classifyAPIError(cmd.ErrOrStderr(), waitErr, flags)
			default:
				outcome = jobOutcomeErr(job)
			}
			if outcome == nil && flagSave != "" && job.Status == "CompletedJob" && canDialMediaHost() {
				saved, err := saveJobFile(ctx, job, flagSave)
				if err != nil {
					outcome = apiErr(err)
				} else {
					job.LocalPath, job.SHA256, job.Bytes = saved.Path, saved.SHA256, saved.Bytes
					if err := upsertHuntJob(ctx, db, job); err != nil {
						warnf(cmd.ErrOrStderr(), "%v", err)
					}
				}
			}
			if err := emitResult(cmd, flags, job, []map[string]any{toRow(job, "id", "status", "progress", "title", "duration", "response_url", "local_path")}, ""); err != nil {
				return err
			}
			return outcome
		},
	}
	cmd.Flags().StringVar(&flagInterval, "interval", "3s", "First polling interval; it grows 1.5x per poll up to 60s")
	cmd.Flags().StringVar(&flagWaitTimeout, "wait-timeout", "30m", "Stop waiting after this long (the job keeps running on HuntAPI)")
	cmd.Flags().StringVar(&flagSave, "save", "", "Directory to save the finished file into")
	return cmd
}
