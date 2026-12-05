// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

type projectBriefView struct {
	ID                int                `json:"id"`
	Path              string             `json:"path_with_namespace"`
	Description       string             `json:"description,omitempty"`
	WebURL            string             `json:"web_url"`
	DefaultBranch     string             `json:"default_branch"`
	Stars             int                `json:"stars"`
	Forks             int                `json:"forks"`
	Topics            []string           `json:"topics"`
	Archived          bool               `json:"archived"`
	LastActivityAt    string             `json:"last_activity_at"`
	Languages         []countEntryFloat  `json:"languages"`
	LatestRelease     *briefRelease      `json:"latest_release,omitempty"`
	LatestTag         *briefTag          `json:"latest_tag,omitempty"`
	ReleasesNote      string             `json:"releases_note,omitempty"`
	DefaultPipeline   *briefPipeline     `json:"default_branch_pipeline,omitempty"`
	OpenIssues        *int               `json:"open_issues,omitempty"`
	ClosedIssues      *int               `json:"closed_issues,omitempty"`
	OpenMergeRequests *int               `json:"open_merge_requests,omitempty"`
	OpenMRsCapped     bool               `json:"open_merge_requests_capped,omitempty"`
	FetchFailures     []briefFetchFailed `json:"fetch_failures,omitempty"`
}

type countEntryFloat struct {
	Name    string  `json:"name"`
	Percent float64 `json:"percent"`
}

type briefRelease struct {
	TagName    string `json:"tag_name"`
	Name       string `json:"name"`
	ReleasedAt string `json:"released_at"`
}

type briefTag struct {
	Name string `json:"name"`
	Date string `json:"date"`
}

type briefPipeline struct {
	ID        int    `json:"id"`
	Status    string `json:"status"`
	SHA       string `json:"sha"`
	CreatedAt string `json:"created_at"`
	WebURL    string `json:"web_url"`
}

type briefFetchFailed struct {
	Part  string `json:"part"`
	Error string `json:"error"`
}

func newNovelProjectsBriefCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "brief <project>",
		Short: "One-screen summary of a project: stars, forks, languages, latest release or tag, default-branch CI status",
		Long: "Use this command for a quick snapshot of one project. Do NOT use this command for CI pass-rate or flakiness; use 'pipelines health' instead.\n\n" +
			"<project> is a full path such as gitlab-org/gitlab-runner or a numeric project id. Releases fall back to tags when the project hides releases from anonymous callers.",
		Example: "  gitlab-pp-cli projects brief gitlab-org/gitlab-runner\n  gitlab-pp-cli projects brief inkscape/inkscape --agent",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "project=gitlab-org/gitlab-runner",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "projects brief")
			}
			if len(args) < 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<project> is required (for example gitlab-org/gitlab-runner)"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			project := args[0]
			var p glProject
			if err := glGet(ctx, c, projectAPIPath(project, ""), nil, &p); err != nil {
				return classifyAPIErrorOnly(err)
			}
			view := projectBriefView{
				ID: p.ID, Path: p.PathWithNamespace, Description: p.Description, WebURL: p.WebURL,
				DefaultBranch: p.DefaultBranch, Stars: p.StarCount, Forks: p.ForksCount,
				Topics: p.Topics, Archived: p.Archived, LastActivityAt: p.LastActivityAt,
				Languages: make([]countEntryFloat, 0), FetchFailures: make([]briefFetchFailed, 0),
			}
			if view.Topics == nil {
				view.Topics = make([]string, 0)
			}
			fail := func(part string, err error) {
				view.FetchFailures = append(view.FetchFailures, briefFetchFailed{Part: part, Error: err.Error()})
			}

			var langs map[string]float64
			if err := glGet(ctx, c, projectAPIPath(project, "/languages"), nil, &langs); err != nil {
				fail("languages", err)
			}
			for k, v := range langs {
				view.Languages = append(view.Languages, countEntryFloat{Name: k, Percent: v})
			}
			sort.Slice(view.Languages, func(i, j int) bool { return view.Languages[i].Percent > view.Languages[j].Percent })

			var rels []glRelease
			if err := glGet(ctx, c, projectAPIPath(project, "/releases"), map[string]string{"per_page": "20"}, &rels); err != nil {
				if isHTTPStatus(err, 403) {
					view.ReleasesNote = "releases are not visible to anonymous callers on this project; showing latest tag"
				} else {
					fail("releases", err)
				}
			} else if len(rels) > 0 {
				names := make([]string, len(rels))
				for i, r := range rels {
					names[i] = r.TagName
				}
				r := rels[pickHighestVersion(names)]
				view.LatestRelease = &briefRelease{TagName: r.TagName, Name: r.Name, ReleasedAt: r.ReleasedAt}
			}
			if tag, err := latestTag(ctx, c, project); err != nil {
				fail("tags", err)
			} else if tag != nil {
				view.LatestTag = &briefTag{Name: tag.Name, Date: tag.date()}
			}

			if p.DefaultBranch != "" {
				var pls []glPipeline
				if err := glGet(ctx, c, projectAPIPath(project, "/pipelines"), map[string]string{"ref": p.DefaultBranch, "per_page": "1"}, &pls); err != nil {
					fail("pipelines", err)
				} else if len(pls) > 0 {
					view.DefaultPipeline = &briefPipeline{ID: pls[0].ID, Status: pls[0].Status, SHA: shortSHA(pls[0].SHA), CreatedAt: pls[0].CreatedAt, WebURL: pls[0].WebURL}
				}
			}

			var stats glIssueStats
			if err := glGet(ctx, c, projectAPIPath(project, "/issues_statistics"), nil, &stats); err != nil {
				fail("issues_statistics", err)
			} else {
				o, cl := stats.Statistics.Counts.Opened, stats.Statistics.Counts.Closed
				view.OpenIssues, view.ClosedIssues = &o, &cl
			}
			if n, capped, err := countOpenMergeRequests(ctx, c, project); err != nil {
				fail("merge_requests", err)
			} else {
				view.OpenMergeRequests, view.OpenMRsCapped = &n, capped
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d part(s) of the brief could not be fetched; see fetch_failures\n", len(view.FetchFailures))
			}

			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s  (id %d)\n%s\n", view.Path, view.ID, view.WebURL)
			if view.Description != "" {
				fmt.Fprintf(w, "%s\n", view.Description)
			}
			fmt.Fprintf(w, "\nstars %d   forks %d   default branch %s   last activity %s\n", view.Stars, view.Forks, view.DefaultBranch, view.LastActivityAt)
			if len(view.Languages) > 0 {
				fmt.Fprint(w, "languages:")
				for i, l := range view.Languages {
					if i == 4 {
						break
					}
					fmt.Fprintf(w, " %s %.1f%%", l.Name, l.Percent)
				}
				fmt.Fprintln(w)
			}
			if view.LatestRelease != nil {
				fmt.Fprintf(w, "latest release: %s (%s)\n", view.LatestRelease.TagName, view.LatestRelease.ReleasedAt)
			}
			if view.LatestTag != nil {
				fmt.Fprintf(w, "latest tag: %s (%s)\n", view.LatestTag.Name, view.LatestTag.Date)
			}
			if view.DefaultPipeline != nil {
				fmt.Fprintf(w, "%s pipeline: %s (#%d, %s)\n", view.DefaultBranch, view.DefaultPipeline.Status, view.DefaultPipeline.ID, view.DefaultPipeline.SHA)
			}
			if view.OpenIssues != nil {
				fmt.Fprintf(w, "issues: %d open, %d closed\n", *view.OpenIssues, *view.ClosedIssues)
			}
			if view.OpenMergeRequests != nil {
				suffix := ""
				if view.OpenMRsCapped {
					suffix = "+"
				}
				fmt.Fprintf(w, "open merge requests: %d%s\n", *view.OpenMergeRequests, suffix)
			}
			return nil
		},
	}
	return cmd
}
