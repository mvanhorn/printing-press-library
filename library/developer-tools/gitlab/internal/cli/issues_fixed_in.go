// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type fixedInView struct {
	Project       string             `json:"project"`
	Issue         int                `json:"issue_iid"`
	IssueTitle    string             `json:"issue_title"`
	IssueState    string             `json:"issue_state"`
	Status        string             `json:"status"`
	FirstTag      string             `json:"first_tag,omitempty"`
	FirstStable   string             `json:"first_stable_tag,omitempty"`
	MergedMRs     []fixedInMR        `json:"merged_merge_requests"`
	OpenMRs       []fixedInMR        `json:"open_merge_requests"`
	FetchFailures []briefFetchFailed `json:"fetch_failures,omitempty"`
}

type fixedInMR struct {
	IID             int      `json:"iid"`
	ProjectID       int      `json:"project_id"`
	Title           string   `json:"title"`
	State           string   `json:"state"`
	MergedAt        string   `json:"merged_at,omitempty"`
	CommitSHA       string   `json:"commit_sha,omitempty"`
	Tags            []string `json:"tags"`
	TagCount        int      `json:"tag_count"`
	TagsTruncated   bool     `json:"tags_truncated,omitempty"`
	TagLookupFailed bool     `json:"tag_lookup_failed,omitempty"`
	WebURL          string   `json:"web_url"`
}

func newNovelIssuesFixedInCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fixed-in <project> <issue-iid>",
		Short: "Find the earliest tag that contains the fix for an issue, or report that the fix is merged but unreleased",
		Long: "Walks the issue's related merge requests to their merge or squash commit and lists the tags that contain it.\n" +
			"status is one of: released, merged-unreleased, open-mr, no-mr.",
		Example: "  gitlab-pp-cli issues fixed-in gitlab-org/gitlab-runner 29497\n  gitlab-pp-cli issues fixed-in gitlab-org/gitlab-runner 29497 --agent --select status,first_tag",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "project=gitlab-org/gitlab-runner;issue=29497",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "issues fixed-in")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<project> and <issue-iid> are required (for example gitlab-org/gitlab-runner 29497)"))
			}
			iid, err := strconv.Atoi(strings.TrimPrefix(args[1], "#"))
			if err != nil || iid < 1 {
				return usageErr(fmt.Errorf("<issue-iid> must be a positive number, got %q", args[1]))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			project := args[0]
			var issue struct {
				Title     string `json:"title"`
				State     string `json:"state"`
				ProjectID int    `json:"project_id"`
			}
			if err := glGet(ctx, c, projectAPIPath(project, "/issues/"+strconv.Itoa(iid)), nil, &issue); err != nil {
				return classifyAPIErrorOnly(err)
			}
			var mrs []glMergeRequest
			if err := glGet(ctx, c, projectAPIPath(project, "/issues/"+strconv.Itoa(iid)+"/related_merge_requests"), map[string]string{"per_page": "100"}, &mrs); err != nil {
				return classifyAPIErrorOnly(err)
			}
			view := fixedInView{Project: project, Issue: iid, IssueTitle: issue.Title, IssueState: issue.State,
				MergedMRs: make([]fixedInMR, 0), OpenMRs: make([]fixedInMR, 0), FetchFailures: make([]briefFetchFailed, 0)}
			allTags := make([]string, 0)
			for _, mr := range mrs {
				row := fixedInMR{IID: mr.IID, ProjectID: mr.ProjectID, Title: mr.Title, State: mr.State, WebURL: mr.WebURL, Tags: make([]string, 0)}
				if mr.State == "opened" {
					view.OpenMRs = append(view.OpenMRs, row)
					continue
				}
				if mr.State != "merged" {
					continue
				}
				if mr.MergedAt != nil {
					row.MergedAt = *mr.MergedAt
				}
				candidates := make([]string, 0, 2)
				if mr.MergeCommitSHA != nil && *mr.MergeCommitSHA != "" {
					candidates = append(candidates, *mr.MergeCommitSHA)
				}
				if mr.SquashCommitSHA != nil && *mr.SquashCommitSHA != "" {
					candidates = append(candidates, *mr.SquashCommitSHA)
				}
				if len(candidates) == 0 && mr.SHA != "" {
					candidates = append(candidates, mr.SHA)
				}
				owner := project
				if mr.ProjectID != 0 {
					owner = strconv.Itoa(mr.ProjectID)
				}
				seen := map[string]bool{}
				lookedUp := false
				for _, sha := range candidates {
					var refs []struct {
						Type string `json:"type"`
						Name string `json:"name"`
					}
					var refErr error
					for page := 1; ; page++ {
						if page > 5 {
							row.TagsTruncated = true
							break
						}
						var batch []struct {
							Type string `json:"type"`
							Name string `json:"name"`
						}
						if err := glGet(ctx, c, projectAPIPath(owner, "/repository/commits/"+sha+"/refs"), map[string]string{"type": "tag", "per_page": "100", "page": strconv.Itoa(page)}, &batch); err != nil {
							refErr = err
							break
						}
						refs = append(refs, batch...)
						if len(batch) < 100 {
							break
						}
					}
					if refErr != nil && len(refs) == 0 {
						if !isHTTPStatus(refErr, 404) {
							view.FetchFailures = append(view.FetchFailures, briefFetchFailed{Part: "refs for !" + strconv.Itoa(mr.IID), Error: refErr.Error()})
						}
						continue
					}
					lookedUp = true
					if row.CommitSHA == "" {
						row.CommitSHA = shortSHA(sha)
					}
					for _, r := range refs {
						if !seen[r.Name] {
							seen[r.Name] = true
							row.Tags = append(row.Tags, r.Name)
						}
					}
				}
				sort.Slice(row.Tags, func(i, j int) bool {
					ni, nj := strings.Contains(row.Tags[i], "/"), strings.Contains(row.Tags[j], "/")
					if ni != nj {
						return !ni
					}
					return compareVersionish(row.Tags[i], row.Tags[j]) < 0
				})
				row.TagCount = len(row.Tags)
				row.TagLookupFailed = len(candidates) > 0 && !lookedUp
				if mr.ProjectID == 0 || mr.ProjectID == issue.ProjectID {
					allTags = append(allTags, row.Tags...)
				}
				if len(row.Tags) > 10 {
					row.Tags = row.Tags[:10]
				}
				view.MergedMRs = append(view.MergedMRs, row)
			}
			if len(allTags) == 0 {
				// Only cross-project fixes carry tags; report those.
				for _, m := range view.MergedMRs {
					allTags = append(allTags, m.Tags...)
				}
			}
			// Prefer the project's main release tags (no "/" namespace such as
			// helpers/foo/v0.1.0) when any exist.
			mainTags := make([]string, 0, len(allTags))
			for _, t := range allTags {
				if !strings.Contains(t, "/") {
					mainTags = append(mainTags, t)
				}
			}
			if len(mainTags) > 0 {
				allTags = mainTags
			}
			sort.Slice(allTags, func(i, j int) bool { return compareVersionish(allTags[i], allTags[j]) < 0 })
			if len(allTags) > 0 {
				view.FirstTag = allTags[0]
				for _, t := range allTags {
					if !isPrereleaseTag(t) {
						view.FirstStable = t
						break
					}
				}
			}
			switch {
			case view.FirstTag != "":
				view.Status = "released"
			case len(view.MergedMRs) > 0 && allTagLookupsFailed(view.MergedMRs):
				view.Status = "unknown"
			case len(view.MergedMRs) > 0:
				view.Status = "merged-unreleased"
			case len(view.OpenMRs) > 0:
				view.Status = "open-mr"
			default:
				view.Status = "no-mr"
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d tag lookups failed; status computed from the remaining merge requests\n", len(view.FetchFailures))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "#%d %s [%s]\n", iid, issue.Title, issue.State)
			switch view.Status {
			case "released":
				fmt.Fprintf(w, "fixed in %s", view.FirstTag)
				if view.FirstStable != "" && view.FirstStable != view.FirstTag {
					fmt.Fprintf(w, " (first stable: %s)", view.FirstStable)
				}
				fmt.Fprintln(w)
			case "merged-unreleased":
				fmt.Fprintln(w, "fix merged, not in any tag yet")
			case "open-mr":
				fmt.Fprintln(w, "fix in progress: only open merge requests")
			default:
				fmt.Fprintln(w, "no related merge requests")
			}
			for _, m := range view.MergedMRs {
				fmt.Fprintf(w, "  !%d merged %s  %s  tags: %d\n", m.IID, m.MergedAt, m.CommitSHA, m.TagCount)
			}
			for _, m := range view.OpenMRs {
				fmt.Fprintf(w, "  !%d open  %s\n", m.IID, m.Title)
			}
			return nil
		},
	}
	return cmd
}

// allTagLookupsFailed reports whether no merged MR had a successful tag lookup,
// in which case "merged-unreleased" would be a guess.
func allTagLookupsFailed(mrs []fixedInMR) bool {
	for _, m := range mrs {
		if !m.TagLookupFailed {
			return false
		}
	}
	return true
}
