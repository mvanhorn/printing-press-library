// Copyright 2026 Greg Ceccarelli and contributors. Licensed under Apache-2.0. See LICENSE.

// PATCH(library): legacy threshold-based composition retained for backward
// compatibility. Tella now has official remove-silences modes; prefer that
// command for natural (>800ms), fast (>500ms), or faster (>300ms). This older
// workflow keeps its exact --min-ms behavior by composing the documented
// get-silences and cut endpoints.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// defaultBufferMinMs preserves the historical remove-buffers threshold. It is
// more aggressive than Tella's current official faster mode (300ms).
const defaultBufferMinMs = 200

func newVideosClipsRemoveBuffersCmd(flags *rootFlags) *cobra.Command {
	var minMs int
	cmd := &cobra.Command{
		Use:     "remove-buffers <id> <clipId>",
		Short:   "Legacy threshold-based silence cuts via the public /silences + /cut endpoints",
		Example: "  tella-pp-cli videos clips remove-buffers vid_abc cl_xyz --min-ms 200",
		// No pp:endpoint annotation: this is a multi-call composition, not a
		// single endpoint. cobratree.RegisterAll() will still surface it as
		// a shell-out MCP tool (classify.go only skips endpoint-annotated
		// commands).
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 {
				_ = cmd.Help()
				return usageErr(fmt.Errorf("usage: %s <id> <clipId>", cmd.CommandPath()))
			}
			if minMs < 0 {
				return usageErr(fmt.Errorf("--min-ms must be >= 0, got %d", minMs))
			}
			videoID, clipID := args[0], args[1]
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// The read path needs real data even under --dry-run so we can
			// compute the plan. The --dry-run gate below short-circuits the
			// actual /cut POSTs.
			c.DryRun = false
			c.NoCache = true

			silData, err := c.Get(cmd.Context(), fmt.Sprintf("/v1/videos/%s/clips/%s/silences", videoID, clipID), nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			ranges := extractSilenceRanges(silData)

			type plannedCut struct {
				FromMs int `json:"fromMs"`
				ToMs   int `json:"toMs"`
			}
			planned := make([]plannedCut, 0, len(ranges))
			for _, r := range ranges {
				if r.End-r.Start >= minMs {
					planned = append(planned, plannedCut{FromMs: r.Start, ToMs: r.End})
				}
			}

			result := map[string]any{
				"video_id":          videoID,
				"clip_id":           clipID,
				"silences_returned": len(ranges),
				"min_ms":            minMs,
				"planned":           planned,
			}

			if flags.dryRun {
				result["dry_run"] = true
				result["applied"] = false
				return printJSONFiltered(cmd.OutOrStdout(), result, flags)
			}

			type appliedCut struct {
				FromMs int    `json:"fromMs"`
				ToMs   int    `json:"toMs"`
				Status int    `json:"status,omitempty"`
				Error  string `json:"error,omitempty"`
			}
			applied := make([]appliedCut, 0, len(planned))
			succeeded := 0
			var report seamReport
			if len(planned) > 0 {
				var cuts []cleanRange
				for _, p := range planned {
					cuts = append(cuts, cleanRange{FromMs: p.FromMs, ToMs: p.ToMs})
				}
				var edit cutEdit
				raw, status, postErr := edit.post(cmd.Context(), c, videoID, clipID, "cut", map[string]any{"cuts": mergeCleanRanges(cuts)})
				if postErr != nil {
					return classifyAPIError(cmd.OutOrStdout(), postErr, flags)
				}
				result["snapshot"] = edit.path
				report.add(clipID, raw)
				for _, p := range planned {
					applied = append(applied, appliedCut{FromMs: p.FromMs, ToMs: p.ToMs, Status: status})
				}
				succeeded = len(planned)
			}
			result["applied"] = true
			result["applied_ops"] = succeeded
			result["failed_ops"] = 0
			result["cuts"] = applied
			if len(report) > 0 {
				result["seams"] = report[0].Seams
				report.warn(cmd, flags)
			}
			return printJSONFiltered(cmd.OutOrStdout(), result, flags)
		},
	}
	cmd.Flags().IntVar(&minMs, "min-ms", defaultBufferMinMs, "Minimum silence duration to cut (legacy default 200ms; official faster mode uses 300ms)")
	return cmd
}
