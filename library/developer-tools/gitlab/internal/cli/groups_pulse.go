// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/gitlab/internal/cliutil"

	"github.com/spf13/cobra"
)

type groupPulseRow struct {
	Path              string `json:"path_with_namespace"`
	Stars             int    `json:"stars"`
	LastActivityAt    string `json:"last_activity_at"`
	DaysSinceActivity *int   `json:"days_since_activity"`
	OpenIssues        *int   `json:"open_issues"`
	OpenMergeRequests *int   `json:"open_merge_requests"`
	OpenMRsCapped     bool   `json:"open_merge_requests_capped,omitempty"`
	LatestTag         string `json:"latest_tag,omitempty"`
	DaysSinceTag      *int   `json:"days_since_tag"`
	tagLookupFailed   bool
	Archived          bool   `json:"archived,omitempty"`
	Error             string `json:"error,omitempty"`
}

type groupPulseView struct {
	Group         string             `json:"group"`
	Projects      []groupPulseRow    `json:"projects"`
	Scanned       int                `json:"scanned_projects"`
	MoreProjects  bool               `json:"more_projects_not_scanned,omitempty"`
	FetchFailures []briefFetchFailed `json:"fetch_failures,omitempty"`
}

func daysSince(ts string, now time.Time) *int {
	t, ok := parseGLTime(ts)
	if !ok {
		return nil
	}
	d := int(math.Floor(now.Sub(t).Hours() / 24))
	return &d
}

func newNovelGroupsPulseCmd(flags *rootFlags) *cobra.Command {
	var limit int
	var includeSubgroups bool
	cmd := &cobra.Command{
		Use:   "pulse <group>",
		Short: "Per-project open issues, open MRs, last activity and days since last tag for a group, sorted by staleness",
		Long: "Fans out across the group's public projects (most recently active first, up to --limit) and reports backlog and release staleness per project.\n" +
			"Each project costs three API calls; anonymous gitlab.com traffic is limited to 500 requests per minute.",
		Example: "  gitlab-pp-cli groups pulse inkscape --limit 10\n  gitlab-pp-cli groups pulse gitlab-org --limit 30 --agent",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "group=inkscape;--limit=5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "groups pulse")
			}
			if len(args) < 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<group> is required (for example gitlab-org)"))
			}
			if limit < 1 || limit > 100 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 100"))
			}
			if cliutil.IsDogfoodEnv() && limit > 5 {
				limit = 5
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			group := args[0]
			params := map[string]string{"per_page": strconv.Itoa(limit + 1), "order_by": "last_activity_at", "sort": "desc"}
			if includeSubgroups {
				params["include_subgroups"] = "true"
			}
			var projects []glProject
			if err := glGet(ctx, c, replacePathParam("/groups/{id}/projects", "id", group), params, &projects); err != nil {
				return classifyAPIErrorOnly(err)
			}
			truncated := len(projects) > limit
			if truncated {
				projects = projects[:limit]
			}
			now := time.Now().UTC()
			rows := make([]groupPulseRow, len(projects))
			var wg sync.WaitGroup
			sem := make(chan struct{}, 10)
			for i, p := range projects {
				wg.Add(1)
				go func(i int, p glProject) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					row := groupPulseRow{Path: p.PathWithNamespace, Stars: p.StarCount, LastActivityAt: p.LastActivityAt,
						DaysSinceActivity: daysSince(p.LastActivityAt, now), Archived: p.Archived}
					id := strconv.Itoa(p.ID)
					var errs []string
					var stats glIssueStats
					if err := glGet(ctx, c, projectAPIPath(id, "/issues_statistics"), nil, &stats); err != nil {
						errs = append(errs, "issues: "+err.Error())
					} else {
						o := stats.Statistics.Counts.Opened
						row.OpenIssues = &o
					}
					if n, capped, err := countOpenMergeRequests(ctx, c, id); err != nil {
						errs = append(errs, "merge_requests: "+err.Error())
					} else {
						row.OpenMergeRequests, row.OpenMRsCapped = &n, capped
					}
					if tag, err := latestTag(ctx, c, id); err != nil {
						errs = append(errs, "tags: "+err.Error())
						row.tagLookupFailed = true
					} else if tag != nil {
						row.LatestTag = tag.Name
						row.DaysSinceTag = daysSince(tag.date(), now)
					}
					if len(errs) > 0 {
						row.Error = fmt.Sprint(errs)
					}
					rows[i] = row
				}(i, p)
			}
			wg.Wait()
			view := groupPulseView{Group: group, Projects: make([]groupPulseRow, 0, len(rows)), Scanned: len(rows), FetchFailures: make([]briefFetchFailed, 0)}
			for _, r := range rows {
				if r.Error != "" {
					view.FetchFailures = append(view.FetchFailures, briefFetchFailed{Part: r.Path, Error: r.Error})
				}
				view.Projects = append(view.Projects, r)
			}
			// Stalest first: no tag, then oldest tag; ties by oldest activity.
			stale := func(r groupPulseRow) int {
				if r.tagLookupFailed {
					return -1 // unknown: sort after projects with known tag ages
				}
				if r.DaysSinceTag == nil {
					return math.MaxInt32
				}
				return *r.DaysSinceTag
			}
			sort.SliceStable(view.Projects, func(i, j int) bool {
				a, b := stale(view.Projects[i]), stale(view.Projects[j])
				if a != b {
					return a > b
				}
				da, db := 0, 0
				if view.Projects[i].DaysSinceActivity != nil {
					da = *view.Projects[i].DaysSinceActivity
				}
				if view.Projects[j].DaysSinceActivity != nil {
					db = *view.Projects[j].DaysSinceActivity
				}
				return da > db
			})
			view.MoreProjects = truncated
			if truncated {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: group has more than %d projects; only the %d most recently active were scanned, so dormant projects may be missing (raise --limit)\n", limit, limit)
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d projects had partial lookups; their missing counts are null, not zero\n", len(view.FetchFailures), len(rows))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			if len(view.Projects) == 0 {
				fmt.Fprintf(w, "No public projects found in group %s.\n", group)
				return nil
			}
			intOr := func(p *int) string {
				if p == nil {
					return "-"
				}
				return strconv.Itoa(*p)
			}
			fmt.Fprintf(w, "%-45s %6s %6s %-18s %8s %8s\n", "PROJECT", "ISSUES", "MRS", "LATEST TAG", "TAG AGE", "IDLE")
			for _, r := range view.Projects {
				mrs := intOr(r.OpenMergeRequests)
				if r.OpenMRsCapped {
					mrs += "+"
				}
				fmt.Fprintf(w, "%-45s %6s %6s %-18s %8s %8s\n", r.Path, intOr(r.OpenIssues), mrs, r.LatestTag, intOr(r.DaysSinceTag), intOr(r.DaysSinceActivity))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum projects to include (1-100), most recently active first")
	cmd.Flags().BoolVar(&includeSubgroups, "include-subgroups", false, "Include projects from subgroups")
	return cmd
}
