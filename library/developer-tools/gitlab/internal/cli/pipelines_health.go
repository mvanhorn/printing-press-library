// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/gitlab/internal/cliutil"

	"github.com/spf13/cobra"
)

type pipelineHealthView struct {
	Project           string             `json:"project"`
	Ref               string             `json:"ref,omitempty"`
	SHA               string             `json:"sha,omitempty"`
	Scanned           int                `json:"scanned_pipelines"`
	Success           int                `json:"success"`
	Failed            int                `json:"failed"`
	Canceled          int                `json:"canceled"`
	InProgress        int                `json:"in_progress"`
	Other             int                `json:"other"`
	PassRate          *float64           `json:"pass_rate"`
	MedianWallMinutes *float64           `json:"median_wall_minutes"`
	Latest            *briefPipeline     `json:"latest,omitempty"`
	FlakySHAs         []string           `json:"flaky_shas"`
	TopFailingJobs    []countEntry       `json:"top_failing_jobs"`
	JobsInspected     int                `json:"failed_pipelines_inspected"`
	TestSummary       map[string]any     `json:"latest_test_summary,omitempty"`
	ShaGreen          *bool              `json:"sha_green,omitempty"`
	Verdict           string             `json:"verdict"`
	FetchFailures     []briefFetchFailed `json:"fetch_failures,omitempty"`
}

func newNovelPipelinesHealthCmd(flags *rootFlags) *cobra.Command {
	var ref, sha string
	var last, inspect int
	cmd := &cobra.Command{
		Use:   "health <project>",
		Short: "Pass rate, median duration, flaky same-SHA pairs and top failing jobs over the last N pipelines on a ref",
		Long: "Use this command for CI reliability on a ref or commit. Do NOT use this command for a general project overview; use 'projects brief' instead.\n\n" +
			"--ref defaults to the project's default branch. --sha (short or full) restricts to pipelines for one commit and reports whether it was green.\n" +
			"median_wall_minutes is approximate: it uses updated_at - created_at, which grows when manual jobs or retries run later.",
		Example: "  gitlab-pp-cli pipelines health gitlab-org/gitlab-runner --ref main --last 20\n  gitlab-pp-cli pipelines health gitlab-org/gitlab-runner --sha 1a2f3006 --agent",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "project=gitlab-org/gitlab-runner;--last=10",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pipelines health")
			}
			if len(args) < 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<project> is required (for example gitlab-org/gitlab-runner)"))
			}
			if ref != "" && sha != "" {
				return usageErr(fmt.Errorf("--ref and --sha are mutually exclusive"))
			}
			if inspect < 0 {
				return usageErr(fmt.Errorf("--inspect-failed must be 0 or more"))
			}
			if last < 1 || last > 100 {
				return usageErr(fmt.Errorf("--last must be between 1 and 100"))
			}
			if cliutil.IsDogfoodEnv() && inspect > 2 {
				inspect = 2
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			project := args[0]
			params := map[string]string{"per_page": strconv.Itoa(last), "order_by": "id", "sort": "desc"}
			if sha != "" {
				if len(sha) < 40 {
					// GitLab's sha filter only matches full SHAs; resolve short ones first.
					var cm glCommitRef
					if err := glGet(ctx, c, projectAPIPath(project, "/repository/commits/")+escapeRefSegment(sha), nil, &cm); err != nil {
						return classifyAPIErrorOnly(fmt.Errorf("resolving --sha %s: %w", sha, err))
					}
					sha = cm.ID
				}
				params["sha"] = sha
			} else {
				if ref == "" {
					var p glProject
					if err := glGet(ctx, c, projectAPIPath(project, ""), nil, &p); err != nil {
						return classifyAPIErrorOnly(err)
					}
					ref = p.DefaultBranch
				}
				params["ref"] = ref
			}
			var pls []glPipeline
			if err := glGet(ctx, c, projectAPIPath(project, "/pipelines"), params, &pls); err != nil {
				return classifyAPIErrorOnly(err)
			}
			view := pipelineHealthView{Project: project, Ref: ref, SHA: shortSHA(sha), Scanned: len(pls),
				FlakySHAs: make([]string, 0), TopFailingJobs: make([]countEntry, 0), FetchFailures: make([]briefFetchFailed, 0)}
			bySHA := map[string]map[string]bool{}
			wall := make([]float64, 0)
			failedIDs := make([]int, 0)
			for _, p := range pls {
				switch p.Status {
				case "success":
					view.Success++
				case "failed":
					view.Failed++
					failedIDs = append(failedIDs, p.ID)
				case "canceled", "canceling":
					view.Canceled++
				case "running", "pending", "created", "preparing", "waiting_for_resource", "scheduled":
					view.InProgress++
				default:
					view.Other++
				}
				if bySHA[p.SHA] == nil {
					bySHA[p.SHA] = map[string]bool{}
				}
				bySHA[p.SHA][p.Status] = true
				if p.Status == "success" || p.Status == "failed" {
					a, ok1 := parseGLTime(p.CreatedAt)
					b, ok2 := parseGLTime(p.UpdatedAt)
					if ok1 && ok2 && b.After(a) {
						wall = append(wall, b.Sub(a).Minutes())
					}
				}
			}
			if done := view.Success + view.Failed; done > 0 {
				r := float64(view.Success) / float64(done)
				view.PassRate = &r
			}
			if len(wall) > 0 {
				sort.Float64s(wall)
				m := wall[len(wall)/2]
				if len(wall)%2 == 0 {
					m = (wall[len(wall)/2-1] + wall[len(wall)/2]) / 2
				}
				m = math.Round(m*10) / 10
				view.MedianWallMinutes = &m
			}
			for s, st := range bySHA {
				if st["success"] && st["failed"] {
					view.FlakySHAs = append(view.FlakySHAs, shortSHA(s))
				}
			}
			sort.Strings(view.FlakySHAs)
			if len(pls) > 0 {
				p := pls[0]
				view.Latest = &briefPipeline{ID: p.ID, Status: p.Status, SHA: shortSHA(p.SHA), CreatedAt: p.CreatedAt, WebURL: p.WebURL}
			}
			jobCounts := map[string]int{}
			for i, id := range failedIDs {
				if i >= inspect {
					break
				}
				var jobs []struct {
					Name   string `json:"name"`
					Stage  string `json:"stage"`
					Status string `json:"status"`
				}
				if err := glGet(ctx, c, projectAPIPath(project, "/pipelines/"+strconv.Itoa(id)+"/jobs"), map[string]string{"scope[]": "failed", "per_page": "100"}, &jobs); err != nil {
					view.FetchFailures = append(view.FetchFailures, briefFetchFailed{Part: "jobs for pipeline " + strconv.Itoa(id), Error: err.Error()})
					continue
				}
				view.JobsInspected++
				for _, j := range jobs {
					if j.Status == "failed" {
						jobCounts[j.Name]++
					}
				}
			}
			view.TopFailingJobs = sortedCounts(jobCounts, 10)
			for _, p := range pls {
				if p.Status != "success" && p.Status != "failed" {
					continue
				}
				var ts map[string]any
				if err := glGet(ctx, c, projectAPIPath(project, "/pipelines/"+strconv.Itoa(p.ID)+"/test_report_summary"), nil, &ts); err == nil {
					if total, ok := ts["total"].(map[string]any); ok {
						view.TestSummary = total
					}
				}
				break
			}
			if sha != "" && len(pls) > 0 {
				green := view.Success > 0
				view.ShaGreen = &green
			}
			switch {
			case len(pls) == 0:
				view.Verdict = "no pipelines found for this ref or sha"
			case view.PassRate == nil:
				view.Verdict = "no finished pipelines yet"
			case *view.PassRate >= 0.9 && len(view.FlakySHAs) == 0:
				view.Verdict = "healthy"
			case len(view.FlakySHAs) > 0 && *view.PassRate >= 0.6:
				view.Verdict = "flaky: some commits both failed and passed"
			case *view.PassRate < 0.5:
				view.Verdict = "broken: most recent pipelines fail"
			default:
				view.Verdict = "degraded"
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d failed-pipeline job lookups failed; top_failing_jobs computed over %d pipelines\n", len(view.FetchFailures), len(view.FetchFailures)+view.JobsInspected, view.JobsInspected)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			target := "ref " + ref
			if sha != "" {
				target = "sha " + shortSHA(sha)
			}
			fmt.Fprintf(w, "%s  %s  (%d pipelines)\n", project, target, view.Scanned)
			fmt.Fprintf(w, "verdict: %s\n", view.Verdict)
			fmt.Fprintf(w, "success %d  failed %d  canceled %d  in progress %d\n", view.Success, view.Failed, view.Canceled, view.InProgress)
			if view.PassRate != nil {
				fmt.Fprintf(w, "pass rate: %.0f%%\n", *view.PassRate*100)
			}
			if view.MedianWallMinutes != nil {
				fmt.Fprintf(w, "median wall time: %.1f min\n", *view.MedianWallMinutes)
			}
			if len(view.FlakySHAs) > 0 {
				fmt.Fprintf(w, "flaky commits (failed and passed): %v\n", view.FlakySHAs)
			}
			for _, j := range view.TopFailingJobs {
				fmt.Fprintf(w, "  failing job %-40s %d\n", j.Name, j.Count)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&ref, "ref", "", "Branch or tag to check (default: the project's default branch)")
	cmd.Flags().StringVar(&sha, "sha", "", "Only pipelines for this commit SHA; reports whether it was green")
	cmd.Flags().IntVar(&last, "last", 30, "Number of most recent pipelines to analyse (1-100)")
	cmd.Flags().IntVar(&inspect, "inspect-failed", 5, "How many failed pipelines to open for failing job names")
	return cmd
}
