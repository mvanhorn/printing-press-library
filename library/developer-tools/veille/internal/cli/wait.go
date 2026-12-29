// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/cliutil"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newWaitCmd(flags))
	})
}

var jobIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// parseWaitTimeout parses --wait-timeout and caps it under the live matrix.
func parseWaitTimeout(v string) (time.Duration, error) {
	d, err := cliutil.ParseDurationLoose(firstNonEmpty(v, "10m"))
	if err != nil || d <= 0 {
		return 0, usageErr(fmt.Errorf("invalid --wait-timeout %q: use a duration such as 10m", v))
	}
	if cliutil.IsDogfoodEnv() && d > 25*time.Second {
		d = 25 * time.Second
	}
	return d, nil
}

func newWaitCmd(flags *rootFlags) *cobra.Command {
	var flagInterval, flagWaitTimeout string
	var flagResultOnly bool

	cmd := &cobra.Command{
		Use:   "wait [job-id]",
		Short: "Block until an async Veille job finishes, then print its result",
		Long: `Poll GET /v1/jobs/{id} (free) for a job started with --is-async on any
check command, until it reaches CompletedJob, Error, NotFound or BadRequest,
backing off from --interval up to 30s, and print the finished job.
--result-only prints just the job's result. Finished checks are filed in the
local history like synchronous answers, so recheck, asn and reuse see them.

Exit codes: 0 completed, 3 job not found, 2 request rejected, 5 job failed
or still running at --wait-timeout.`,
		Example: strings.Trim(`
  veille-pp-cli wait 3f1c2d9e-8a7b-4c21-9d10-5e6f7a8b9c0d
  veille-pp-cli wait 3f1c2d9e-8a7b-4c21-9d10-5e6f7a8b9c0d --wait-timeout 2m --result-only --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "wait")
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("wait takes exactly one job id"))
			}
			interval, err := cliutil.ParseDurationLoose(firstNonEmpty(flagInterval, "2s"))
			if err != nil || interval < time.Second {
				return usageErr(fmt.Errorf("invalid --interval %q: use a duration of at least 1s, such as 2s", flagInterval))
			}
			timeout, err := parseWaitTimeout(flagWaitTimeout)
			if err != nil {
				return err
			}
			id := strings.TrimSpace(args[0])
			if !jobIDPattern.MatchString(id) {
				return usageErr(fmt.Errorf("job id %q: expected letters, digits and dashes, as returned by --is-async", id))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			job, werr := waitForJob(ctx, c, id, interval, timeout, flags.quiet, cmd.ErrOrStderr())
			if job.ID == "" {
				if werr == nil {
					werr = fmt.Errorf("job %s: empty response", id)
				}
				return classifyAPIError(cmd.OutOrStdout(), werr, flags)
			}
			var outcome error
			switch {
			case errors.Is(werr, errJobWaitTimeout):
				outcome = apiErr(fmt.Errorf("job %s still %s after %s; run wait again later", job.ID, firstNonEmpty(job.Status, "Queued"), timeout))
			case werr != nil:
				return classifyAPIError(cmd.OutOrStdout(), werr, flags)
			default:
				outcome = jobOutcomeErr(job)
			}
			var out any = job
			var rows []map[string]any
			if flagResultOnly && len(job.Result) > 0 {
				out = job.Result
			} else {
				rows = []map[string]any{{"id": job.ID, "status": job.Status, "progress": job.Progress, "endpoint": job.Endpoint, "duration_ms": job.DurationMS, "error": job.Error}}
			}
			if err := emitResult(cmd, flags, out, rows, []string{"id", "status", "progress", "endpoint", "duration_ms", "error"}, ""); err != nil {
				return err
			}
			return outcome
		},
	}
	cmd.Flags().StringVar(&flagInterval, "interval", "2s", "First polling interval; it grows 1.5x per poll up to 30s")
	cmd.Flags().StringVar(&flagWaitTimeout, "wait-timeout", "10m", "Stop waiting after this long (the job keeps running on Veille)")
	cmd.Flags().BoolVar(&flagResultOnly, "result-only", false, "Print only the job's result")
	return cmd
}
