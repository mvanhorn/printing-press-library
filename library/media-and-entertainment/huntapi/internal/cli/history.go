// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// splitList turns "a,b, c" into [a b c].
func splitList(v string) []string {
	out := make([]string, 0)
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// normalizeStatuses accepts friendly names (completed, failed, pending) next to
// API statuses, case-insensitively. An unknown value is a usage error, so a
// typo does not silently match nothing.
func normalizeStatuses(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	for _, s := range in {
		switch strings.ToLower(s) {
		case "completed", "completedjob", "done":
			out = append(out, "CompletedJob")
		case "failed", "error":
			out = append(out, "Error", "NotFound", "BadRequest")
		case "pending", "unfinished":
			out = append(out, "Queued", "Running", "")
		case "queued":
			out = append(out, "Queued")
		case "running":
			out = append(out, "Running")
		case "notfound":
			out = append(out, "NotFound")
		case "badrequest":
			out = append(out, "BadRequest")
		default:
			return nil, usageErr(fmt.Errorf("invalid --status %q: use Queued, Running, CompletedJob, Error, NotFound, BadRequest, or completed, failed, pending", s))
		}
	}
	return out, nil
}

func newNovelHistoryCmd(flags *rootFlags) *cobra.Command {
	var flagStatus, flagSince, flagURL, flagEndpoint string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "history",
		Short: "List every download job you submitted, with status, title and file URL, even after a webhook was lost.",
		Long: `List the download jobs recorded in local history, newest first. Every job this
CLI submits or polls (download, batch, video, audio, huntapi-jobs, wait) is
recorded, so jobs stay findable after a lost webhook. HuntAPI itself has no
endpoint that lists jobs.

--status takes API statuses (Queued, Running, CompletedJob, Error, NotFound,
BadRequest) or completed, failed, pending; separate several with commas.

Use this command to list or filter jobs this CLI submitted. Do NOT use it to
fetch one job's live status; use 'huntapi-jobs' instead. To find a job by its
media URL, use --url.`,
		Example: `  huntapi-pp-cli history --status Running --since 7d --agent
  huntapi-pp-cli history --url youtube.com --status completed --limit 10`,
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "history")
			}
			since, err := parseSinceFlag(flagSince)
			if err != nil {
				return err
			}
			if flagEndpoint != "" && flagEndpoint != "video" && flagEndpoint != "audio" {
				return usageErr(fmt.Errorf("invalid --endpoint %q: use video or audio", flagEndpoint))
			}
			if flagLimit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 (no limit) or more"))
			}
			statuses, err := normalizeStatuses(splitList(flagStatus))
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			db, err := openHuntStoreIfPresent(ctx)
			if err != nil {
				return err
			}
			if db == nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local history yet at %s\nrun: huntapi-pp-cli download <url> (or batch) to record jobs\n", huntDBPath())
				return emitResult(cmd, flags, make([]huntJob, 0), make([]map[string]any, 0), "")
			}
			defer db.Close()
			jobs, err := listHuntJobs(ctx, db, huntJobFilter{
				Statuses:    statuses,
				Since:       since,
				URLContains: flagURL,
				Endpoint:    flagEndpoint,
				Limit:       flagLimit,
			})
			if err != nil {
				return err
			}
			rows := make([]map[string]any, 0, len(jobs))
			for _, j := range jobs {
				rows = append(rows, toRow(j, "id", "status", "endpoint", "title", "duration", "submitted_at", "local_path"))
			}
			return emitResult(cmd, flags, jobs, rows, "no matching jobs in local history")
		},
	}
	cmd.Flags().StringVar(&flagStatus, "status", "", "Only these statuses, comma-separated (Running, CompletedJob, failed, pending, ...)")
	cmd.Flags().StringVar(&flagSince, "since", "", "Only jobs submitted in this window: 7d, 12h, 2w or a date (2026-12-01)")
	cmd.Flags().StringVar(&flagURL, "url", "", "Only jobs whose media URL contains this text")
	cmd.Flags().StringVar(&flagEndpoint, "endpoint", "", "Only video or audio jobs")
	cmd.Flags().IntVar(&flagLimit, "limit", 50, "Return at most this many jobs (0 for all)")
	return cmd
}
