// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/gitlab/internal/client"

	"github.com/spf13/cobra"
)

type releaseDiffView struct {
	Project         string            `json:"project"`
	From            string            `json:"from"`
	To              string            `json:"to"`
	FromDate        string            `json:"from_date,omitempty"`
	ToDate          string            `json:"to_date,omitempty"`
	Commits         int               `json:"commits"`
	Authors         []countEntry      `json:"authors"`
	FilesChanged    int               `json:"files_changed"`
	FilesByDir      []countEntry      `json:"files_by_dir"`
	BuildFiles      []string          `json:"build_files_changed"`
	NewFiles        int               `json:"new_files"`
	DeletedFiles    int               `json:"deleted_files"`
	RenamedFiles    int               `json:"renamed_files"`
	CompareTimeout  bool              `json:"compare_timeout,omitempty"`
	CommitsCapped   bool              `json:"commits_possibly_capped,omitempty"`
	Releases        []releaseInRange  `json:"releases_in_range"`
	ReleasesNote    string            `json:"releases_note,omitempty"`
	ReleasesFilter  string            `json:"releases_filter"`
	ReleasesPartial bool              `json:"releases_partial,omitempty"`
	RecentCommits   []releaseDiffLine `json:"recent_commits"`
}

type releaseInRange struct {
	TagName    string          `json:"tag_name"`
	Name       string          `json:"name"`
	ReleasedAt string          `json:"released_at"`
	Notes      string          `json:"notes"`
	Assets     []glReleaseLink `json:"assets"`
}

type releaseDiffLine struct {
	SHA    string `json:"sha"`
	Title  string `json:"title"`
	Author string `json:"author"`
}

type glCompare struct {
	Commit         *glCommitRef  `json:"commit"`
	Commits        []glCommitRef `json:"commits"`
	CompareTimeout bool          `json:"compare_timeout"`
	Diffs          []struct {
		OldPath     string `json:"old_path"`
		NewPath     string `json:"new_path"`
		NewFile     bool   `json:"new_file"`
		DeletedFile bool   `json:"deleted_file"`
		RenamedFile bool   `json:"renamed_file"`
	} `json:"diffs"`
}

func newNovelReleasesDiffCmd(flags *rootFlags) *cobra.Command {
	var maxReleases int
	var includeBackports bool
	cmd := &cobra.Command{
		Use:   "diff <project> <from> [to]",
		Short: "See what changed between two tags: commits, authors, files by directory, build-file touches, release notes",
		Long: "Use this command to see what changed between two versions of one project. Do NOT use this command to find which of several projects released; use 'upstream check' instead.\n\n" +
			"<from> and [to] are tags, branches or commit SHAs. [to] defaults to the project's default branch, which shows unreleased changes since <from>.",
		Example: "  gitlab-pp-cli releases diff gitlab-org/gitlab-runner v17.5.0 v17.6.0\n  gitlab-pp-cli releases diff gitlab-org/gitlab-runner v17.6.0 --agent",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "project=gitlab-org/gitlab-runner;from=v17.5.0;to=v17.6.0",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "releases diff")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<project> and <from> are required (for example gitlab-org/gitlab-runner v17.5.0)"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			project, from := args[0], args[1]
			to := ""
			if maxReleases < 1 {
				return usageErr(fmt.Errorf("--max-releases must be at least 1"))
			}
			if len(args) > 2 {
				to = args[2]
			}
			if to == "" {
				var p glProject
				if err := glGet(ctx, c, projectAPIPath(project, ""), nil, &p); err != nil {
					return classifyAPIErrorOnly(err)
				}
				to = p.DefaultBranch
			}
			var cmp glCompare
			if err := glGet(ctx, c, projectAPIPath(project, "/repository/compare"), map[string]string{"from": from, "to": to, "straight": "true"}, &cmp); err != nil {
				return classifyAPIErrorOnly(err)
			}
			view := releaseDiffView{
				Project: project, From: from, To: to, Commits: len(cmp.Commits), CompareTimeout: cmp.CompareTimeout,
				BuildFiles: make([]string, 0), Releases: make([]releaseInRange, 0), RecentCommits: make([]releaseDiffLine, 0),
			}
			view.CommitsCapped = compareLooksCapped(len(cmp.Commits))
			authors := map[string]int{}
			for _, cm := range cmp.Commits {
				authors[cm.AuthorName]++
			}
			view.Authors = sortedCounts(authors, 20)
			dirs := map[string]int{}
			for _, d := range cmp.Diffs {
				p := d.NewPath
				if d.DeletedFile {
					p = d.OldPath
				}
				p = cleanRelPath(p)
				dirs[topDir(p)]++
				if isBuildFile(p) {
					view.BuildFiles = append(view.BuildFiles, p)
				}
				switch {
				case d.NewFile:
					view.NewFiles++
				case d.DeletedFile:
					view.DeletedFiles++
				case d.RenamedFile:
					view.RenamedFiles++
				}
			}
			view.FilesChanged = len(cmp.Diffs)
			view.FilesByDir = sortedCounts(dirs, 25)
			for i := len(cmp.Commits) - 1; i >= 0 && len(view.RecentCommits) < 15; i-- {
				cm := cmp.Commits[i]
				view.RecentCommits = append(view.RecentCommits, releaseDiffLine{SHA: shortSHA(cm.ID), Title: cm.Title, Author: cm.AuthorName})
			}

			// Bound the release window by the from/to commit dates.
			var fromCommit glCommitRef
			var fromTime, toTime time.Time
			if err := glGet(ctx, c, projectAPIPath(project, "/repository/commits/")+escapeRefSegment(from), nil, &fromCommit); err == nil {
				view.FromDate = fromCommit.CommittedDate
				fromTime, _ = parseGLTime(fromCommit.CommittedDate)
			} else if len(cmp.Commits) > 0 {
				// Fall back to the oldest compared commit; it is no older than <from>.
				fromTime, _ = parseGLTime(cmp.Commits[0].CommittedDate)
				view.ReleasesNote = "could not read the <from> commit; release window starts at the oldest compared commit"
			}
			if cmp.Commit != nil {
				view.ToDate = cmp.Commit.CommittedDate
				if view.ToDate == "" {
					view.ToDate = cmp.Commit.CreatedAt
				}
				toTime, _ = parseGLTime(view.ToDate)
			}
			rels, truncated, err := listReleasesSince(ctx, c, project, fromTime)
			if truncated {
				view.ReleasesNote = "only the 500 most recent releases were scanned; older releases in range may be missing"
			}
			if errors.Is(err, errPartialReleases) {
				view.ReleasesPartial = true
				view.ReleasesNote = "release listing stopped early (" + err.Error() + "); releases_in_range may be incomplete"
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: "+view.ReleasesNote)
				err = nil
			}
			if err != nil {
				if isHTTPStatus(err, 403) {
					view.ReleasesNote = "releases are not visible to anonymous callers on this project"
				} else {
					view.ReleasesNote = "could not list releases: " + err.Error()
				}
			} else {
				versionRange := looksVersioned(from) && looksVersioned(to)
				if versionRange {
					view.ReleasesFilter = "version: tags sorting after <from> and up to <to>; patch releases on <from>'s major.minor line are excluded unless --include-backports"
					if includeBackports {
						view.ReleasesFilter = "version: tags sorting after <from> and up to <to>, including patch releases cut from stable branches"
					}
				} else {
					view.ReleasesFilter = "date: released after the <from> commit and up to a day after the <to> commit"
				}
				for _, r := range rels {
					if r.TagName == from {
						continue
					}
					if versionRange {
						// Version-named range: keep releases whose tag sorts in (from, to].
						if compareVersionish(r.TagName, from) <= 0 || compareVersionish(r.TagName, to) > 0 {
							continue
						}
					} else {
						rt, ok := parseGLTime(r.ReleasedAt)
						if !ok || fromTime.IsZero() || !rt.After(fromTime) {
							continue
						}
						if !toTime.IsZero() && rt.After(toTime.Add(24*time.Hour)) {
							continue
						}
					}
					if versionRange && !includeBackports && sameLine(r.TagName, from) && !sameLine(from, to) {
						continue
					}
					links := r.Assets.Links
					if links == nil {
						links = make([]glReleaseLink, 0)
					}
					view.Releases = append(view.Releases, releaseInRange{TagName: r.TagName, Name: r.Name, ReleasedAt: r.ReleasedAt, Notes: r.Description, Assets: links})
				}
			}

			sort.SliceStable(view.Releases, func(i, j int) bool {
				return compareVersionish(view.Releases[i].TagName, view.Releases[j].TagName) > 0
			})
			if len(view.Releases) > maxReleases {
				view.Releases = view.Releases[:maxReleases]
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s  %s..%s\n", project, from, to)
			fmt.Fprintf(w, "%d commits by %d authors, %d files changed (%d new, %d deleted, %d renamed)\n", view.Commits, len(authors), view.FilesChanged, view.NewFiles, view.DeletedFiles, view.RenamedFiles)
			if view.CommitsCapped {
				fmt.Fprintf(w, "warning: GitLab returned exactly %d commits; commit and author counts may be capped\n", view.Commits)
			}
			if view.CompareTimeout {
				fmt.Fprintln(w, "warning: GitLab timed out computing the full compare; counts may be partial")
			}
			fmt.Fprintln(w, "\nfiles by directory:")
			for _, d := range view.FilesByDir {
				fmt.Fprintf(w, "  %-30s %d\n", d.Name, d.Count)
			}
			if len(view.BuildFiles) > 0 {
				fmt.Fprintln(w, "\nbuild files changed:")
				for _, b := range view.BuildFiles {
					fmt.Fprintf(w, "  %s\n", b)
				}
			} else {
				fmt.Fprintln(w, "\nno build files changed")
			}
			fmt.Fprintln(w, "\ntop authors:")
			for i, a := range view.Authors {
				if i == 10 {
					break
				}
				fmt.Fprintf(w, "  %-30s %d\n", a.Name, a.Count)
			}
			if len(view.Releases) > 0 {
				fmt.Fprintln(w, "\nreleases in range:")
				for _, r := range view.Releases {
					fmt.Fprintf(w, "  %s  %s  (%d assets)\n", r.TagName, r.ReleasedAt, len(r.Assets))
				}
			} else if view.ReleasesNote != "" {
				fmt.Fprintf(w, "\n%s\n", view.ReleasesNote)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&maxReleases, "max-releases", 20, "Maximum releases in range to include with notes (highest versions first)")
	cmd.Flags().BoolVar(&includeBackports, "include-backports", false, "Also list patch releases on <from>'s major.minor line (stable-branch backports)")
	return cmd
}

// looksVersioned reports refs such as v17.6.0 or 1.4 that sort as versions.
func looksVersioned(ref string) bool {
	return versionRefRE.MatchString(ref)
}

// versionRefRE matches version-shaped refs (optional v, dotted digits, optional
// pre-release/build suffix). Commit SHAs such as a1b2c3d4 do not match.
var versionRefRE = regexp.MustCompile(`^[vV]?\d+(\.\d+)+([-+.][0-9A-Za-z.-]+)?$`)

// escapeRefSegment escapes a ref for use as a single path segment.
func escapeRefSegment(ref string) string {
	return replacePathParam("{ref}", "ref", ref)
}

// listReleasesSince pages releases (newest first) until they predate since,
// capped at 5 pages of 100. truncated reports that the cap was hit.
func listReleasesSince(ctx context.Context, c *client.Client, project string, since time.Time) ([]glRelease, bool, error) {
	out := make([]glRelease, 0)
	for page := 1; page <= 5; page++ {
		var batch []glRelease
		if err := glGet(ctx, c, projectAPIPath(project, "/releases"), map[string]string{"per_page": "100", "page": strconv.Itoa(page), "order_by": "released_at", "sort": "desc"}, &batch); err != nil {
			if page == 1 {
				return nil, false, err
			}
			return out, false, fmt.Errorf("%w: page %d: %v", errPartialReleases, page, err)
		}
		out = append(out, batch...)
		if len(batch) < 100 {
			return out, false, nil
		}
		if !since.IsZero() {
			if t, ok := parseGLTime(batch[len(batch)-1].ReleasedAt); ok && t.Before(since) {
				return out, false, nil
			}
		}
	}
	return out, true, nil
}

// sameLine reports whether two version-like refs share major.minor.
func sameLine(a, b string) bool {
	na, nb := versionNumberRE.FindAllString(a, 2), versionNumberRE.FindAllString(b, 2)
	return len(na) == 2 && len(nb) == 2 && na[0] == nb[0] && na[1] == nb[1]
}

// compareLooksCapped flags commit lists whose length sits on a page boundary:
// GitLab can truncate compare results, and a round count is the only signal
// the response gives.
func compareLooksCapped(n int) bool {
	return n > 0 && n%100 == 0
}

// errPartialReleases marks a release listing that failed after page 1.
var errPartialReleases = errors.New("partial release listing")
