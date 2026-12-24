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
	// RelatedTruncated is set when GitLab returned a full page of related or
	// closing merge requests, so more may exist than were inspected.
	RelatedTruncated bool `json:"related_merge_requests_truncated,omitempty"`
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
	ClosesIssue     bool     `json:"closes_issue"`
	WebURL          string   `json:"web_url"`
}

func newNovelIssuesFixedInCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fixed-in <project> <issue-iid>",
		Short: "Find the earliest tag that contains the fix for an issue, or report that the fix is merged but unreleased",
		Long: "Uses the merge requests GitLab records as closing the issue (closed_by), follows each to its merge or squash commit, and lists the tags that contain it.\n" +
			"Merged MRs that only mention the issue are listed but never count as the fix.\n" +
			"status is one of: released, merged-unreleased, related-only, open-mr, no-mr, unknown.",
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
			// Only merge requests GitLab records as closing the issue count as
			// the fix; related MRs may merely mention it.
			closedByKnown := true
			var closers []glMergeRequest
			if err := glGet(ctx, c, projectAPIPath(project, "/issues/"+strconv.Itoa(iid)+"/closed_by"), map[string]string{"per_page": "100"}, &closers); err != nil {
				closedByKnown = false
			}
			relatedCount := len(mrs)
			closing := map[string]bool{}
			for _, m := range closers {
				closing[mrKey(m.ProjectID, m.IID)] = true
				if !containsMR(mrs, m) {
					mrs = append(mrs, m)
				}
			}
			relatedFull := relatedCount >= 100 || len(closers) >= 100
			view := fixedInView{Project: project, Issue: iid, IssueTitle: issue.Title, IssueState: issue.State,
				MergedMRs: make([]fixedInMR, 0), OpenMRs: make([]fixedInMR, 0), FetchFailures: make([]briefFetchFailed, 0)}
			for _, mr := range mrs {
				row := fixedInMR{IID: mr.IID, ProjectID: mr.ProjectID, Title: mr.Title, State: mr.State, WebURL: mr.WebURL, Tags: make([]string, 0),
					ClosesIssue: closing[mrKey(mr.ProjectID, mr.IID)]}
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
					if refErr != nil {
						row.TagsTruncated = true
						view.FetchFailures = append(view.FetchFailures, briefFetchFailed{Part: "refs for !" + strconv.Itoa(mr.IID), Error: refErr.Error()})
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
				view.MergedMRs = append(view.MergedMRs, row)
			}
			if !closedByKnown {
				view.FetchFailures = append(view.FetchFailures, briefFetchFailed{Part: "closed_by", Error: "could not read which merge requests close this issue"})
			}
			view.RelatedTruncated = relatedFull
			if relatedFull {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: GitLab returned 100 related or closing merge requests; only the first page was inspected")
			}
			view.Status, view.FirstTag, view.FirstStable = fixedInOutcome(view.MergedMRs, len(view.OpenMRs), issue.ProjectID, closedByKnown)
			for i := range view.MergedMRs {
				if len(view.MergedMRs[i].Tags) > 10 {
					view.MergedMRs[i].Tags = view.MergedMRs[i].Tags[:10]
				}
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
			case "related-only":
				fmt.Fprintln(w, "no merged merge request closes this issue; merged MRs below only mention it, so no fix is confirmed")
			case "unknown":
				fmt.Fprintln(w, "fix status unknown: the closing or tag lookups failed (see fetch_failures)")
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

func mrKey(projectID, iid int) string {
	return strconv.Itoa(projectID) + "!" + strconv.Itoa(iid)
}

func containsMR(mrs []glMergeRequest, m glMergeRequest) bool {
	for _, x := range mrs {
		if x.ProjectID == m.ProjectID && x.IID == m.IID {
			return true
		}
	}
	return false
}

// fixedInOutcome derives status and first tags from merged MRs. Only MRs that
// close the issue (GitLab closed_by) can make it "released" or
// "merged-unreleased"; merged MRs that only mention the issue give
// "related-only".
func fixedInOutcome(merged []fixedInMR, openCount, issueProjectID int, closedByKnown bool) (status, firstTag, firstStable string) {
	if !closedByKnown && len(merged) > 0 {
		return "unknown", "", ""
	}
	closers := make([]fixedInMR, 0)
	for _, m := range merged {
		if m.ClosesIssue {
			closers = append(closers, m)
		}
	}
	if len(closers) == 0 {
		switch {
		case len(merged) > 0:
			return "related-only", "", ""
		case openCount > 0:
			return "open-mr", "", ""
		default:
			return "no-mr", "", ""
		}
	}
	tags := make([]string, 0)
	for _, m := range closers {
		if m.ProjectID == 0 || m.ProjectID == issueProjectID {
			tags = append(tags, m.Tags...)
		}
	}
	if len(tags) == 0 {
		// Only cross-project fixes carry tags; report those.
		for _, m := range closers {
			tags = append(tags, m.Tags...)
		}
	}
	// Prefer the project's main release tags (no "/" namespace such as
	// helpers/foo/v0.1.0) when any exist.
	mainTags := make([]string, 0, len(tags))
	for _, t := range tags {
		if !strings.Contains(t, "/") {
			mainTags = append(mainTags, t)
		}
	}
	if len(mainTags) > 0 {
		tags = mainTags
	}
	sort.Slice(tags, func(i, j int) bool { return compareVersionish(tags[i], tags[j]) < 0 })
	if len(tags) > 0 {
		firstTag = tags[0]
		for _, t := range tags {
			if !isPrereleaseTag(t) {
				firstStable = t
				break
			}
		}
		return "released", firstTag, firstStable
	}
	if allTagLookupsFailed(closers) {
		return "unknown", "", ""
	}
	return "merged-unreleased", "", ""
}
