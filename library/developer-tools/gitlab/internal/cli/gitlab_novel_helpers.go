// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/gitlab/internal/client"
)

// glGet fetches a GitLab API path and decodes the JSON body into out.
func glGet(ctx context.Context, c *client.Client, apiPath string, params map[string]string, out any) error {
	data, err := c.Get(ctx, apiPath, params)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decoding %s: %w", apiPath, err)
	}
	return nil
}

// projectAPIPath returns /projects/<escaped id-or-path><suffix>.
func projectAPIPath(project, suffix string) string {
	return replacePathParam("/projects/{id}", "id", strings.TrimSpace(project)) + suffix
}

// isHTTPStatus reports whether err carries the given HTTP status code.
func isHTTPStatus(err error, code int) bool {
	if err == nil {
		return false
	}
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == code
	}
	return strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", code))
}

type glProject struct {
	ID                int      `json:"id"`
	Name              string   `json:"name"`
	PathWithNamespace string   `json:"path_with_namespace"`
	Description       string   `json:"description"`
	DefaultBranch     string   `json:"default_branch"`
	StarCount         int      `json:"star_count"`
	ForksCount        int      `json:"forks_count"`
	LastActivityAt    string   `json:"last_activity_at"`
	CreatedAt         string   `json:"created_at"`
	WebURL            string   `json:"web_url"`
	Topics            []string `json:"topics"`
	Archived          bool     `json:"archived"`
}

type glCommitRef struct {
	ID            string `json:"id"`
	ShortID       string `json:"short_id"`
	Title         string `json:"title"`
	AuthorName    string `json:"author_name"`
	CreatedAt     string `json:"created_at"`
	CommittedDate string `json:"committed_date"`
}

type glTag struct {
	Name      string      `json:"name"`
	CreatedAt string      `json:"created_at"`
	Commit    glCommitRef `json:"commit"`
}

// date returns the best available timestamp for a tag.
func (t glTag) date() string {
	if t.CreatedAt != "" {
		return t.CreatedAt
	}
	if t.Commit.CreatedAt != "" {
		return t.Commit.CreatedAt
	}
	return t.Commit.CommittedDate
}

type glReleaseLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type glRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ReleasedAt  string `json:"released_at"`
	CreatedAt   string `json:"created_at"`
	Assets      struct {
		Links []glReleaseLink `json:"links"`
	} `json:"assets"`
}

type glPipeline struct {
	ID        int    `json:"id"`
	IID       int    `json:"iid"`
	SHA       string `json:"sha"`
	Ref       string `json:"ref"`
	Status    string `json:"status"`
	Source    string `json:"source"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	WebURL    string `json:"web_url"`
}

type glIssueStats struct {
	Statistics struct {
		Counts struct {
			All    int `json:"all"`
			Closed int `json:"closed"`
			Opened int `json:"opened"`
		} `json:"counts"`
	} `json:"statistics"`
}

type glUser struct {
	Username string `json:"username"`
	Name     string `json:"name"`
}

type glMergeRequest struct {
	IID             int     `json:"iid"`
	ProjectID       int     `json:"project_id"`
	Title           string  `json:"title"`
	State           string  `json:"state"`
	Draft           bool    `json:"draft"`
	Author          glUser  `json:"author"`
	SourceBranch    string  `json:"source_branch"`
	TargetBranch    string  `json:"target_branch"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
	MergedAt        *string `json:"merged_at"`
	SHA             string  `json:"sha"`
	MergeCommitSHA  *string `json:"merge_commit_sha"`
	SquashCommitSHA *string `json:"squash_commit_sha"`
	WebURL          string  `json:"web_url"`
}

// parseGLTime parses GitLab timestamps (RFC3339 with or without fractional seconds).
func parseGLTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.000-07:00", "2006-01-02T15:04:05Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// latestTag returns the most recently updated tag of a project, or nil.
func latestTag(ctx context.Context, c *client.Client, project string) (*glTag, error) {
	var tags []glTag
	if err := glGet(ctx, c, projectAPIPath(project, "/repository/tags"), map[string]string{"per_page": "20", "order_by": "updated", "sort": "desc"}, &tags); err != nil {
		return nil, err
	}
	if len(tags) == 0 {
		return nil, nil
	}
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}
	return &tags[pickHighestVersion(names)], nil
}

// pickHighestVersion returns the index of the highest version-like name,
// preferring stable, non-namespaced tags. Patch tags are often pushed within
// the same minute, so API update order alone is not reliable.
func pickHighestVersion(names []string) int {
	rank := func(n string) int {
		r := 0
		if !strings.Contains(n, "/") {
			r += 2
		}
		if !isPrereleaseTag(n) {
			r++
		}
		return r
	}
	best := 0
	for i := 1; i < len(names); i++ {
		ri, rb := rank(names[i]), rank(names[best])
		if ri > rb || (ri == rb && compareVersionish(names[i], names[best]) > 0) {
			best = i
		}
	}
	return best
}

// countOpenMergeRequests counts open MRs up to a 100-row cap.
func countOpenMergeRequests(ctx context.Context, c *client.Client, project string) (int, bool, error) {
	var mrs []json.RawMessage
	if err := glGet(ctx, c, projectAPIPath(project, "/merge_requests"), map[string]string{"state": "opened", "per_page": "100", "view": "simple"}, &mrs); err != nil {
		return 0, false, err
	}
	return len(mrs), len(mrs) >= 100, nil
}

var buildFilePattern = regexp.MustCompile(`(?i)(^|/)(makefile|gnumakefile|cmakelists\.txt|meson\.build|meson_options\.txt|configure\.ac|configure\.in|go\.mod|go\.sum|package\.json|package-lock\.json|yarn\.lock|pnpm-lock\.yaml|cargo\.toml|cargo\.lock|pyproject\.toml|setup\.py|setup\.cfg|requirements[^/]*\.txt|gemfile(\.lock)?|[^/]*\.gemspec|build\.gradle(\.kts)?|settings\.gradle(\.kts)?|pom\.xml|dockerfile|containerfile|\.gitlab-ci\.yml|[^/]*\.nix|flake\.lock)$`)

// isBuildFile flags paths that usually matter to packagers.
func isBuildFile(p string) bool {
	return buildFilePattern.MatchString(p)
}

// topDir returns the first path segment, or "(root)" for top-level files.
func topDir(p string) string {
	p = strings.TrimPrefix(p, "/")
	if i := strings.Index(p, "/"); i > 0 {
		return p[:i]
	}
	return "(root)"
}

var versionNumberRE = regexp.MustCompile(`\d+`)

// compareVersionish orders tag names by their numeric components, then lexically.
func compareVersionish(a, b string) int {
	na := versionNumberRE.FindAllString(a, -1)
	nb := versionNumberRE.FindAllString(b, -1)
	for i := 0; i < len(na) && i < len(nb); i++ {
		x, _ := strconv.Atoi(na[i])
		y, _ := strconv.Atoi(nb[i])
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	if pa, pb := isPrereleaseTag(a), isPrereleaseTag(b); pa != pb {
		// Same leading numbers: v17.6.0-rc1 ships before v17.6.0.
		if pa {
			return -1
		}
		return 1
	}
	if len(na) != len(nb) {
		if len(na) < len(nb) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// isPrereleaseTag reports tags such as v1.2.0-rc1 or 17.6.0-beta.
func isPrereleaseTag(name string) bool {
	l := strings.ToLower(name)
	for _, m := range []string{"rc", "alpha", "beta", "pre", "dev"} {
		if strings.Contains(l, "-"+m) || strings.Contains(l, "."+m) || strings.Contains(l, "_"+m) {
			return true
		}
	}
	return false
}

// diffLineStats counts added and removed lines in a unified diff. Lines before
// the first @@ hunk header are file headers (---/+++ and similar) and are
// skipped; inside a hunk every +/- line is content, including content that
// itself starts with "++" or "--".
func diffLineStats(diff string) (int, int) {
	add, del := 0, 0
	inHunk := false
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "@@") {
			inHunk = true
			continue
		}
		if !inHunk {
			continue
		}
		switch {
		case strings.HasPrefix(line, "+"):
			add++
		case strings.HasPrefix(line, "-"):
			del++
		}
	}
	return add, del
}

type countEntry struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// sortedCounts turns a count map into a slice sorted by count desc, then name.
func sortedCounts(m map[string]int, limit int) []countEntry {
	out := make([]countEntry, 0, len(m))
	for k, v := range m {
		out = append(out, countEntry{Name: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// shortSHA trims a commit SHA for display.
func shortSHA(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// cleanRelPath normalises a repository path for display.
func cleanRelPath(p string) string {
	return strings.TrimPrefix(path.Clean("/"+p), "/")
}

// latestPublishedTag returns the most recently published tag: the newest tag
// date wins, and tags sharing that timestamp are broken by highest version.
// Use it where "new since last check" matters; latestTag (highest version)
// is for summaries.
func latestPublishedTag(ctx context.Context, c *client.Client, project string) (*glTag, error) {
	var tags []glTag
	if err := glGet(ctx, c, projectAPIPath(project, "/repository/tags"), map[string]string{"per_page": "20", "order_by": "updated", "sort": "desc"}, &tags); err != nil {
		return nil, err
	}
	if len(tags) == 0 {
		return nil, nil
	}
	return &tags[pickLatestPublished(tags)], nil
}

// pickLatestPublished returns the index of the tag with the newest date,
// tie-broken by highest version. Tags without a parseable date lose.
func pickLatestPublished(tags []glTag) int {
	best := -1
	var bestT time.Time
	for i, t := range tags {
		ts, ok := parseGLTime(t.date())
		if !ok {
			continue
		}
		if best < 0 || ts.After(bestT) || (ts.Equal(bestT) && compareVersionish(t.Name, tags[best].Name) > 0) {
			best, bestT = i, ts
		}
	}
	if best < 0 {
		return 0
	}
	return best
}
