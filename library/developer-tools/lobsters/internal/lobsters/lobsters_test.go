// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lobsters

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func strp(s string) *string { return &s }

func sampleComments() []Comment {
	return []Comment{
		{ShortID: "a", CommentingUser: "alice", Score: 10, Depth: 0, CommentPlain: "root a"},
		{ShortID: "b", CommentingUser: "bob", Score: 3, Depth: 1, ParentComment: strp("a"), CommentPlain: "reply b"},
		{ShortID: "c", CommentingUser: "carol", Score: 1, Depth: 2, ParentComment: strp("b"), CommentPlain: "reply c"},
		{ShortID: "d", CommentingUser: "dave", Score: 20, Depth: 0, CommentPlain: "root d"},
		{ShortID: "e", CommentingUser: "bob", Score: 2, Depth: 1, ParentComment: strp("d"), CommentPlain: "reply e"},
		{ShortID: "f", CommentingUser: "erin", Score: 5, Depth: 1, ParentComment: strp("missing"), CommentPlain: "orphan"},
	}
}

func TestBuildThread(t *testing.T) {
	roots := BuildThread(sampleComments())
	if len(roots) != 3 {
		t.Fatalf("roots = %d, want 3 (a, d, orphan f)", len(roots))
	}
	if roots[0].ShortID != "a" || len(roots[0].Replies) != 1 || roots[0].Replies[0].Replies[0].ShortID != "c" {
		t.Fatalf("tree shape wrong: %+v", roots[0])
	}
	if roots[0].SubtreeSize != 3 || roots[0].SubtreeScore != 14 {
		t.Fatalf("subtree a = size %d score %d, want 3/14", roots[0].SubtreeSize, roots[0].SubtreeScore)
	}
	if CountNodes(roots) != 6 {
		t.Fatalf("CountNodes = %d, want 6", CountNodes(roots))
	}
	if got := BuildThread(nil); len(got) != 0 {
		t.Fatalf("empty input should give no roots")
	}
}

func TestTopRoots(t *testing.T) {
	roots := BuildThread(sampleComments())
	top := TopRoots(roots, 1)
	if len(top) != 1 || top[0].ShortID != "d" {
		t.Fatalf("top root = %v, want d", top)
	}
	if len(TopRoots(roots, 0)) != 3 {
		t.Fatalf("n=0 should keep all roots")
	}
}

func TestFilterAuthor(t *testing.T) {
	roots := FilterAuthor(BuildThread(sampleComments()), "BOB")
	if len(roots) != 2 {
		t.Fatalf("roots with bob = %d, want 2", len(roots))
	}
	// a -> b kept (bob), c dropped (carol reply to bob)
	if len(roots[0].Replies) != 1 || len(roots[0].Replies[0].Replies) != 0 {
		t.Fatalf("expected ancestor context only, got %+v", roots[0])
	}
	if got := FilterAuthor(BuildThread(sampleComments()), "nobody"); len(got) != 0 {
		t.Fatalf("unknown author should return empty, got %d", len(got))
	}
}

func TestPruneDepth(t *testing.T) {
	roots := PruneDepth(BuildThread(sampleComments()), 0)
	if CountNodes(roots) != 3 {
		t.Fatalf("depth 0 should keep only roots, got %d", CountNodes(roots))
	}
	if CountNodes(PruneDepth(BuildThread(sampleComments()), -1)) != 6 {
		t.Fatalf("negative depth should keep all")
	}
}

func TestRender(t *testing.T) {
	roots := BuildThread(sampleComments())
	var buf bytes.Buffer
	RenderText(&buf, roots)
	if !strings.Contains(buf.String(), "    [+1] carol:") {
		t.Fatalf("text render missing indented carol: %q", buf.String())
	}
	buf.Reset()
	RenderMarkdown(&buf, "Title", "https://lobste.rs/s/x", roots)
	if !strings.Contains(buf.String(), ">>> **carol** (+1)") || !strings.HasPrefix(buf.String(), "# Title") {
		t.Fatalf("markdown render wrong: %q", buf.String())
	}
}

func TestDomain(t *testing.T) {
	cases := map[string]string{
		"https://www.GitHub.com/x":      "github.com",
		"https://blog.example.org/post": "blog.example.org",
		"":                              "",
		"not a url":                     "",
	}
	for in, want := range cases {
		if got := Domain(in); got != want {
			t.Errorf("Domain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMergeFeeds(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	feeds := []FeedResult{
		{Label: "tag:go", Stories: []Story{{ShortID: "x", Score: 5, CreatedAt: "2026-12-04T00:00:00Z"}, {ShortID: "old", Score: 50, CreatedAt: "2026-10-01T00:00:00Z"}}},
		{Label: "user:jcs", Stories: []Story{{ShortID: "x", Score: 5, CreatedAt: "2026-12-04T00:00:00Z"}, {ShortID: "y", Score: 9, CreatedAt: "2026-12-03T00:00:00Z", URL: "https://github.com/a"}}},
	}
	got := MergeFeeds(feeds, now.Add(-7*24*time.Hour), "score")
	if len(got) != 2 {
		t.Fatalf("merged = %d, want 2 (dedupe + since filter)", len(got))
	}
	if got[0].ShortID != "y" || got[0].Domain != "github.com" {
		t.Fatalf("score sort wrong: %+v", got[0])
	}
	if strings.Join(got[1].MatchedBy, ",") != "tag:go,user:jcs" {
		t.Fatalf("matched_by = %v", got[1].MatchedBy)
	}
	byNew := MergeFeeds(feeds, time.Time{}, "new")
	if len(byNew) != 3 || byNew[0].ShortID != "x" {
		t.Fatalf("new sort wrong: %+v", byNew)
	}
}

func TestBuildDossier(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	u := User{Username: "jcs", Karma: 100, CreatedAt: "2026-12-01T00:00:00Z", InvitedByUser: strp("root")}
	stories := []Story{
		{ShortID: "a", Score: 10, CommentCount: 4, UserIsAuthor: true, Tags: []string{"go", "unix"}, URL: "https://jcs.org/a", CreatedAt: "2026-11-01T00:00:00Z"},
		{ShortID: "b", Score: 20, CommentCount: 0, Tags: []string{"go"}, URL: "https://github.com/b", CreatedAt: "2026-11-20T00:00:00Z"},
	}
	d := BuildDossier(u, stories, now, 5)
	if d.AccountAgeDays != 4 || d.InvitedBy != "root" {
		t.Fatalf("profile fields wrong: %+v", d)
	}
	if d.MeanScore != 15 || d.CommentsPerStory != 2 || d.AuthoredRatio != 0.5 {
		t.Fatalf("stats wrong: %+v", d)
	}
	if d.TopTags[0].Key != "go" || d.TopTags[0].Count != 2 || d.BestStory.ShortID != "b" {
		t.Fatalf("tags/best wrong: %+v", d)
	}
	empty := BuildDossier(u, nil, now, 5)
	if empty.StoriesScanned != 0 || empty.TopTags == nil || empty.MeanScore != 0 {
		t.Fatalf("empty dossier wrong: %+v", empty)
	}
}

func TestTrends(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	stories := []Story{
		{ShortID: "1", Tags: []string{"go"}, Score: 10, CommentCount: 2, CreatedAt: "2026-12-14T00:00:00Z", URL: "https://github.com/x"},
		{ShortID: "2", Tags: []string{"go", "rust"}, Score: 5, CreatedAt: "2026-12-12T00:00:00Z"},
		{ShortID: "3", Tags: []string{"rust"}, Score: 7, CreatedAt: "2026-12-05T00:00:00Z", UserIsAuthor: true},
		{ShortID: "4", Tags: []string{"go"}, Score: 1, CreatedAt: "2026-11-01T00:00:00Z"},
	}
	rows := Trends(stories, "tag", now, 7*24*time.Hour, true, false)
	if len(rows) != 2 || rows[0].Key != "go" || rows[0].Stories != 2 || rows[0].PrevStories != 0 {
		t.Fatalf("tag trends wrong: %+v", rows)
	}
	if rows[1].Key != "rust" || rows[1].StoriesDelta != 0 || rows[1].PrevScore != 7 {
		t.Fatalf("rust row wrong: %+v", rows[1])
	}
	dom := Trends(stories, "domain", now, 7*24*time.Hour, false, false)
	if len(dom) != 2 || dom[0].Key != "(text post)" && dom[0].Key != "github.com" {
		t.Fatalf("domain trends wrong: %+v", dom)
	}
	if got := Trends(stories, "tag", now, 7*24*time.Hour, true, true); len(got) != 1 || got[0].Key != "rust" {
		t.Fatalf("authored-only wrong: %+v", got)
	}
	if got := Trends(nil, "tag", now, time.Hour, true, false); len(got) != 0 {
		t.Fatalf("empty input should give no rows")
	}
}

func TestRising(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	prev := map[string]Snapshot{
		"a": {ShortID: "a", Score: 10, CommentCount: 1, ObservedAt: now.Add(-2 * time.Hour)},
		"b": {ShortID: "b", Score: 10, CommentCount: 0, ObservedAt: now.Add(-1 * time.Hour)},
	}
	cur := []Story{{ShortID: "a", Score: 20, CommentCount: 5}, {ShortID: "b", Score: 16}, {ShortID: "new", Score: 99}}
	rows := Rising(cur, prev, now, 1)
	if len(rows) != 2 || rows[0].ShortID != "b" || rows[0].ScorePerHour != 6 || rows[1].ScorePerHour != 5 {
		t.Fatalf("rising wrong: %+v", rows)
	}
	if got := Rising(cur, prev, now, 100); len(got) != 0 {
		t.Fatalf("min delta filter failed: %+v", got)
	}
	if got := Rising(cur, map[string]Snapshot{}, now, 0); len(got) != 0 {
		t.Fatalf("no baseline should give no rows")
	}
}

func TestBuildThreadCycleAndSubtreeRecompute(t *testing.T) {
	cyc := []Comment{
		{ShortID: "x", CommentingUser: "a", Score: 1, ParentComment: strp("y")},
		{ShortID: "y", CommentingUser: "b", Score: 1, ParentComment: strp("x")},
	}
	if n := CountNodes(BuildThread(cyc)); n != 2 {
		t.Fatalf("cycle nodes = %d, want 2", n)
	}
	filtered := FilterAuthor(BuildThread(sampleComments()), "bob")
	if filtered[0].SubtreeSize != 2 {
		t.Fatalf("filtered subtree size = %d, want 2 (a + b)", filtered[0].SubtreeSize)
	}
	pruned := PruneDepth(BuildThread(sampleComments()), 0)
	if pruned[0].SubtreeSize != 1 {
		t.Fatalf("pruned subtree size = %d, want 1", pruned[0].SubtreeSize)
	}
	if round2(-1.236) != -1.24 {
		t.Fatalf("round2(-1.236) = %v", round2(-1.236))
	}
}
