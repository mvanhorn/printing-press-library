// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type mrDigestView struct {
	Project          string             `json:"project"`
	MergeRequest     glMergeRequest     `json:"merge_request"`
	Commits          []releaseDiffLine  `json:"commits"`
	CommitCount      int                `json:"commit_count"`
	CommitsTruncated bool               `json:"commits_truncated,omitempty"`
	FilesTruncated   bool               `json:"files_truncated,omitempty"`
	TooLargeFiles    int                `json:"too_large_files,omitempty"`
	Files            []mrFileStat       `json:"files"`
	Additions        int                `json:"additions"`
	Deletions        int                `json:"deletions"`
	Approved         *bool              `json:"approved,omitempty"`
	ApprovedBy       []string           `json:"approved_by"`
	Participants     []string           `json:"participants"`
	LatestPipeline   *briefPipeline     `json:"latest_pipeline,omitempty"`
	RelatedIssues    []mrRelatedIssue   `json:"related_issues"`
	FetchFailures    []briefFetchFailed `json:"fetch_failures,omitempty"`
}

type mrFileStat struct {
	Path      string `json:"path"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	New       bool   `json:"new,omitempty"`
	Deleted   bool   `json:"deleted,omitempty"`
	Renamed   bool   `json:"renamed,omitempty"`
}

type mrRelatedIssue struct {
	IID   int    `json:"iid"`
	Title string `json:"title"`
	State string `json:"state"`
	URL   string `json:"web_url"`
}

func newNovelMergeRequestsDigestCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "digest <project> <mr-iid>",
		Short: "One combined record for a merge request: commits, per-file diff stats, approvals, pipeline, related issues",
		Long: "Use this command for a full one-shot picture of one MR. Do NOT use this command for raw diffs only; use 'projects merge-requests list-diffs' instead.\n\n" +
			"<mr-iid> is the project-scoped number shown as !N in GitLab.",
		Example: "  gitlab-pp-cli merge-requests digest gitlab-org/gitlab-runner 8022\n  gitlab-pp-cli merge-requests digest gitlab-org/gitlab-runner 8022 --agent --select merge_request.title,additions,deletions",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "project=gitlab-org/gitlab-runner;mr=8022",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "merge-requests digest")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<project> and <mr-iid> are required (for example gitlab-org/gitlab-runner 8022)"))
			}
			iid, err := strconv.Atoi(strings.TrimPrefix(args[1], "!"))
			if err != nil || iid < 1 {
				return usageErr(fmt.Errorf("<mr-iid> must be a positive number, got %q", args[1]))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			project := args[0]
			base := projectAPIPath(project, "/merge_requests/"+strconv.Itoa(iid))
			view := mrDigestView{Project: project, Commits: make([]releaseDiffLine, 0), Files: make([]mrFileStat, 0),
				ApprovedBy: make([]string, 0), Participants: make([]string, 0), RelatedIssues: make([]mrRelatedIssue, 0),
				FetchFailures: make([]briefFetchFailed, 0)}
			if err := glGet(ctx, c, base, nil, &view.MergeRequest); err != nil {
				return classifyAPIErrorOnly(err)
			}
			fail := func(part string, err error) {
				view.FetchFailures = append(view.FetchFailures, briefFetchFailed{Part: part, Error: err.Error()})
			}
			var commits []glCommitRef
			if err := glGet(ctx, c, base+"/commits", map[string]string{"per_page": "100"}, &commits); err != nil {
				fail("commits", err)
			}
			view.CommitCount = len(commits)
			view.CommitsTruncated = len(commits) >= 100
			for _, cm := range commits {
				view.Commits = append(view.Commits, releaseDiffLine{SHA: shortSHA(cm.ID), Title: cm.Title, Author: cm.AuthorName})
			}
			var diffs []struct {
				OldPath     string `json:"old_path"`
				NewPath     string `json:"new_path"`
				Diff        string `json:"diff"`
				NewFile     bool   `json:"new_file"`
				DeletedFile bool   `json:"deleted_file"`
				RenamedFile bool   `json:"renamed_file"`
				TooLarge    bool   `json:"too_large"`
				Collapsed   bool   `json:"collapsed"`
			}
			if err := glGet(ctx, c, base+"/diffs", map[string]string{"per_page": "100"}, &diffs); err != nil {
				fail("diffs", err)
			}
			view.FilesTruncated = len(diffs) >= 100
			for _, d := range diffs {
				if d.TooLarge || (d.Collapsed && d.Diff == "") {
					view.TooLargeFiles++
				}
				a, del := diffLineStats(d.Diff)
				p := d.NewPath
				if d.DeletedFile {
					p = d.OldPath
				}
				view.Files = append(view.Files, mrFileStat{Path: p, Additions: a, Deletions: del, New: d.NewFile, Deleted: d.DeletedFile, Renamed: d.RenamedFile})
				view.Additions += a
				view.Deletions += del
			}
			var appr struct {
				Approved   *bool `json:"approved"`
				ApprovedBy []struct {
					User glUser `json:"user"`
				} `json:"approved_by"`
			}
			if err := glGet(ctx, c, base+"/approvals", nil, &appr); err != nil {
				fail("approvals", err)
			} else {
				view.Approved = appr.Approved
				for _, a := range appr.ApprovedBy {
					view.ApprovedBy = append(view.ApprovedBy, a.User.Username)
				}
			}
			var parts []glUser
			if err := glGet(ctx, c, base+"/participants", nil, &parts); err != nil {
				fail("participants", err)
			}
			for _, u := range parts {
				view.Participants = append(view.Participants, u.Username)
			}
			var pls []glPipeline
			if err := glGet(ctx, c, base+"/pipelines", map[string]string{"per_page": "1"}, &pls); err != nil {
				fail("pipelines", err)
			} else if len(pls) > 0 {
				p := pls[0]
				view.LatestPipeline = &briefPipeline{ID: p.ID, Status: p.Status, SHA: shortSHA(p.SHA), CreatedAt: p.CreatedAt, WebURL: p.WebURL}
			}
			var rel []struct {
				IID    int    `json:"iid"`
				Title  string `json:"title"`
				State  string `json:"state"`
				WebURL string `json:"web_url"`
			}
			if err := glGet(ctx, c, base+"/related_issues", nil, &rel); err != nil {
				fail("related_issues", err)
			}
			for _, r := range rel {
				view.RelatedIssues = append(view.RelatedIssues, mrRelatedIssue{IID: r.IID, Title: r.Title, State: r.State, URL: r.WebURL})
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d part(s) of the digest could not be fetched; see fetch_failures\n", len(view.FetchFailures))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			mr := view.MergeRequest
			fmt.Fprintf(w, "!%d %s\n%s\n", mr.IID, mr.Title, mr.WebURL)
			fmt.Fprintf(w, "state %s  author %s  %s -> %s\n", mr.State, mr.Author.Username, mr.SourceBranch, mr.TargetBranch)
			fmt.Fprintf(w, "%d commits, %d files, +%d -%d\n", view.CommitCount, len(view.Files), view.Additions, view.Deletions)
			if view.LatestPipeline != nil {
				fmt.Fprintf(w, "latest pipeline: %s (#%d)\n", view.LatestPipeline.Status, view.LatestPipeline.ID)
			}
			if len(view.ApprovedBy) > 0 {
				fmt.Fprintf(w, "approved by: %s\n", strings.Join(view.ApprovedBy, ", "))
			}
			if len(view.Participants) > 0 {
				fmt.Fprintf(w, "participants: %s\n", strings.Join(view.Participants, ", "))
			}
			for _, f := range view.Files {
				fmt.Fprintf(w, "  +%-5d -%-5d %s\n", f.Additions, f.Deletions, f.Path)
			}
			for _, r := range view.RelatedIssues {
				fmt.Fprintf(w, "related issue #%d [%s] %s\n", r.IID, r.State, r.Title)
			}
			return nil
		},
	}
	return cmd
}
