// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/gitlab/internal/cliutil/testenv"
)

func TestDiffLineStatsCountsHunkContentStartingWithMarkers(t *testing.T) {
	diff := "--- a/f.txt\n+++ b/f.txt\n@@ -1,2 +1,2 @@\n-old\n--- removed dashes\n+new\n+++ added plus\n context\n"
	add, del := diffLineStats(diff)
	if add != 2 || del != 2 {
		t.Fatalf("diffLineStats = +%d -%d, want +2 -2", add, del)
	}
	// GitLab's diffs API omits file headers and starts at the hunk.
	add, del = diffLineStats("@@ -1 +1 @@\n-a\n+b\n")
	if add != 1 || del != 1 {
		t.Fatalf("headerless diff = +%d -%d, want +1 -1", add, del)
	}
}

func TestPickLatestPublishedPrefersPublicationOrder(t *testing.T) {
	tags := []glTag{
		{Name: "v3.0.0", CreatedAt: "2026-01-01T00:00:00Z"},
		{Name: "v2.5.9", CreatedAt: "2026-02-01T00:00:00Z"},
	}
	if got := tags[pickLatestPublished(tags)].Name; got != "v2.5.9" {
		t.Fatalf("latest published = %s, want later-published backport v2.5.9", got)
	}
	tie := []glTag{
		{Name: "v1.2.3", CreatedAt: "2026-03-01T10:00:00Z"},
		{Name: "v1.2.4", CreatedAt: "2026-03-01T10:00:00Z"},
	}
	if got := tie[pickLatestPublished(tie)].Name; got != "v1.2.4" {
		t.Fatalf("same-timestamp tie = %s, want highest version v1.2.4", got)
	}
}

func TestLooksVersionedRejectsCommitSHAs(t *testing.T) {
	for ref, want := range map[string]bool{
		"v17.6.0": true, "1.4": true, "v17.6.0-rc1": true, "2.0.0+build.1": true,
		"a1b2c3d4": false, "1a2f3006": false, "12345678": false, "main": false, "release-17-6": false,
	} {
		if got := looksVersioned(ref); got != want {
			t.Errorf("looksVersioned(%q) = %v, want %v", ref, got, want)
		}
	}
}

func TestCompareLooksCapped(t *testing.T) {
	for n, want := range map[int]bool{0: false, 99: false, 100: true, 186: false, 200: true} {
		if got := compareLooksCapped(n); got != want {
			t.Errorf("compareLooksCapped(%d) = %v, want %v", n, got, want)
		}
	}
}

func TestFixedInOutcomeOnlyClosingMRsCountAsTheFix(t *testing.T) {
	mention := fixedInMR{IID: 1, ProjectID: 7, Tags: []string{"v1.0.0"}}
	closer := fixedInMR{IID: 2, ProjectID: 7, ClosesIssue: true, Tags: []string{"v1.2.0-rc1", "v1.2.0"}}
	cases := []struct {
		name          string
		merged        []fixedInMR
		open          int
		known         bool
		status, first string
	}{
		{"mention-only merged MR is not a fix", []fixedInMR{mention}, 0, true, "related-only", ""},
		{"closing MR with tags", []fixedInMR{mention, closer}, 0, true, "released", "v1.2.0-rc1"},
		{"closing MR without tags", []fixedInMR{{IID: 3, ProjectID: 7, ClosesIssue: true}}, 0, true, "merged-unreleased", ""},
		{"closing MR tag lookup failed", []fixedInMR{{IID: 4, ProjectID: 7, ClosesIssue: true, TagLookupFailed: true}}, 0, true, "unknown", ""},
		{"closed_by unavailable", []fixedInMR{closer}, 0, false, "unknown", ""},
		{"only open MRs", nil, 2, true, "open-mr", ""},
		{"nothing", nil, 0, true, "no-mr", ""},
	}
	for _, tc := range cases {
		status, first, _ := fixedInOutcome(tc.merged, tc.open, 7, tc.known)
		if status != tc.status || first != tc.first {
			t.Errorf("%s: got (%s, %q), want (%s, %q)", tc.name, status, first, tc.status, tc.first)
		}
	}
}

// fakeGitLab serves a fixed path -> (status, body) table.
func fakeGitLab(t *testing.T, routes map[string]func(w http.ResponseWriter, r *http.Request)) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h, ok := routes[r.URL.Path]; ok {
			h(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"404 Not Found"}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("GITLAB_BASE_URL", srv.URL)
}

func jsonBody(v any) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
}

func runCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(append(args, "--no-cache"))
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	err := cmd.Execute()
	return out.String(), errb.String(), err
}

func TestIssuesFixedInHumanOutputUnknownAndRelatedOnly(t *testing.T) {
	testenv.Isolate(t)
	issue := map[string]any{"title": "crash", "state": "closed", "project_id": 7}
	merged := map[string]any{"iid": 5, "project_id": 7, "state": "merged", "title": "mentions it", "merge_commit_sha": "abc123"}
	fakeGitLab(t, map[string]func(http.ResponseWriter, *http.Request){
		"/projects/7/issues/9":                        jsonBody(issue),
		"/projects/7/issues/9/related_merge_requests": jsonBody([]any{merged}),
		"/projects/7/issues/9/closed_by":              jsonBody([]any{}),
		"/projects/7/repository/commits/abc123/refs":  jsonBody([]any{map[string]any{"type": "tag", "name": "v1.0.0"}}),
	})
	out, _, err := runCLI(t, "issues", "fixed-in", "7", "9", "--human-friendly")
	if err != nil {
		t.Fatalf("fixed-in: %v", err)
	}
	if !strings.Contains(out, "no merged merge request closes this issue") || strings.Contains(out, "fixed in v1.0.0") {
		t.Fatalf("mention-only MR must not read as released:\n%s", out)
	}

	fakeGitLab(t, map[string]func(http.ResponseWriter, *http.Request){
		"/projects/7/issues/9":                        jsonBody(issue),
		"/projects/7/issues/9/related_merge_requests": jsonBody([]any{merged}),
		"/projects/7/issues/9/closed_by": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"403 Forbidden"}`))
		},
	})
	out, _, err = runCLI(t, "issues", "fixed-in", "7", "9", "--human-friendly")
	if err != nil {
		t.Fatalf("fixed-in: %v", err)
	}
	if !strings.Contains(out, "fix status unknown") || strings.Contains(out, "no related merge requests") {
		t.Fatalf("unknown status must have its own line:\n%s", out)
	}
}

func TestReleasesDiffFlagsPartialReleaseListing(t *testing.T) {
	testenv.Isolate(t)
	page1 := make([]any, 0, 100)
	for i := 0; i < 100; i++ {
		page1 = append(page1, map[string]any{"tag_name": fmt.Sprintf("v1.%d.0", 200-i), "released_at": "2026-06-01T00:00:00Z"})
	}
	fakeGitLab(t, map[string]func(http.ResponseWriter, *http.Request){
		"/projects/7/repository/compare": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("straight") != "true" {
				t.Errorf("compare must send straight=true, got %q", r.URL.RawQuery)
			}
			jsonBody(map[string]any{"commits": []any{map[string]any{"id": "abc", "title": "x", "author_name": "a"}}, "diffs": []any{}})(w, r)
		},
		"/projects/7/repository/commits/v1.0.0": jsonBody(map[string]any{"id": "abc", "committed_date": "2026-01-01T00:00:00Z"}),
		"/projects/7/releases": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "1" {
				jsonBody(page1)(w, r)
				return
			}
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"404 Not Found"}`))
		},
	})
	out, stderr, err := runCLI(t, "releases", "diff", "7", "v1.0.0", "v1.300.0", "--json")
	if err != nil {
		t.Fatalf("releases diff: %v", err)
	}
	if !strings.Contains(out, `"releases_partial": true`) || !strings.Contains(stderr, "release listing stopped early") {
		t.Fatalf("partial release listing must be flagged\nstdout:\n%s\nstderr:\n%s", out, stderr)
	}
}

func TestIssuesFixedInFlagsFullPageOfRelatedMRs(t *testing.T) {
	testenv.Isolate(t)
	related := make([]any, 0, 100)
	for i := 1; i <= 100; i++ {
		related = append(related, map[string]any{"iid": i, "project_id": 7, "state": "opened", "title": "wip"})
	}
	fakeGitLab(t, map[string]func(http.ResponseWriter, *http.Request){
		"/projects/7/issues/9":                        jsonBody(map[string]any{"title": "x", "state": "opened", "project_id": 7}),
		"/projects/7/issues/9/related_merge_requests": jsonBody(related),
		"/projects/7/issues/9/closed_by":              jsonBody([]any{}),
	})
	out, stderr, err := runCLI(t, "issues", "fixed-in", "7", "9", "--json")
	if err != nil {
		t.Fatalf("fixed-in: %v", err)
	}
	if !strings.Contains(out, `"related_merge_requests_truncated": true`) || !strings.Contains(stderr, "only the first page") {
		t.Fatalf("a full page of related MRs must be reported as truncated\nstdout:\n%s\nstderr:\n%s", out, stderr)
	}
}

func TestIssuesFixedInComputesFirstStableBeforeTruncatingTags(t *testing.T) {
	testenv.Isolate(t)
	issue := map[string]any{"title": "race", "state": "closed", "project_id": 7}
	closer := map[string]any{"iid": 12, "project_id": 7, "state": "merged", "title": "fix race", "merge_commit_sha": "deadbeef1234"}
	refs := make([]any, 0, 12)
	for i := 1; i <= 10; i++ {
		refs = append(refs, map[string]any{"type": "tag", "name": fmt.Sprintf("v1.0.0-rc.%d", i)})
	}
	refs = append(refs,
		map[string]any{"type": "tag", "name": "v1.0.0"},
		map[string]any{"type": "tag", "name": "v1.1.0"},
	)
	fakeGitLab(t, map[string]func(http.ResponseWriter, *http.Request){
		"/projects/7/issues/9":                             jsonBody(issue),
		"/projects/7/issues/9/related_merge_requests":      jsonBody([]any{closer}),
		"/projects/7/issues/9/closed_by":                   jsonBody([]any{closer}),
		"/projects/7/repository/commits/deadbeef1234/refs": jsonBody(refs),
	})

	out, _, err := runCLI(t, "issues", "fixed-in", "7", "9", "--json")
	if err != nil {
		t.Fatalf("fixed-in --json: %v", err)
	}
	var got fixedInView
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, out)
	}
	if got.Status != "released" || got.FirstTag != "v1.0.0-rc.1" || got.FirstStable != "v1.0.0" {
		t.Fatalf("got (status=%q, first_tag=%q, first_stable=%q), want (released, v1.0.0-rc.1, v1.0.0)", got.Status, got.FirstTag, got.FirstStable)
	}
	if len(got.MergedMRs) != 1 || got.MergedMRs[0].TagCount != 12 || len(got.MergedMRs[0].Tags) != 10 {
		t.Fatalf("merged MR display tags must be capped at 10 while keeping tag_count=12: %+v", got.MergedMRs)
	}

	human, _, err := runCLI(t, "issues", "fixed-in", "7", "9", "--human-friendly")
	if err != nil {
		t.Fatalf("fixed-in --human-friendly: %v", err)
	}
	if !strings.Contains(human, "fixed in v1.0.0-rc.1 (first stable: v1.0.0)") {
		t.Fatalf("human output missing first stable tag:\n%s", human)
	}
}

func TestIssuesFixedInFlagsPartialTagPaginationFailure(t *testing.T) {
	testenv.Isolate(t)
	issue := map[string]any{"title": "race", "state": "closed", "project_id": 7}
	closer := map[string]any{"iid": 12, "project_id": 7, "state": "merged", "title": "fix race", "merge_commit_sha": "deadbeef1234"}
	page1 := make([]any, 0, 100)
	for i := 1; i <= 100; i++ {
		page1 = append(page1, map[string]any{"type": "tag", "name": fmt.Sprintf("v1.0.0-rc.%d", i)})
	}
	fakeGitLab(t, map[string]func(http.ResponseWriter, *http.Request){
		"/projects/7/issues/9":                        jsonBody(issue),
		"/projects/7/issues/9/related_merge_requests": jsonBody([]any{closer}),
		"/projects/7/issues/9/closed_by":              jsonBody([]any{closer}),
		"/projects/7/repository/commits/deadbeef1234/refs": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "1" {
				jsonBody(page1)(w, r)
				return
			}
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"403 Forbidden"}`))
		},
	})

	out, stderr, err := runCLI(t, "issues", "fixed-in", "7", "9", "--json")
	if err != nil {
		t.Fatalf("fixed-in: %v", err)
	}
	var got fixedInView
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, out)
	}
	if len(got.MergedMRs) != 1 || !got.MergedMRs[0].TagsTruncated {
		t.Fatalf("partial ref pagination failure must set tags_truncated=true: %+v", got.MergedMRs)
	}
	if len(got.FetchFailures) == 0 || !strings.Contains(stderr, "warning:") {
		t.Fatalf("partial ref pagination failure must record fetch_failures and warn\nstdout:\n%s\nstderr:\n%s", out, stderr)
	}
}
