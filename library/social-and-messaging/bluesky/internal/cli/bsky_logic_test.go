// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
	"time"
)

func TestNormalizePostURI(t *testing.T) {
	cases := []struct {
		in, want string
		wantErr  bool
	}{
		{"https://bsky.app/profile/bsky.app/post/3l6oveex3ii2l", "at://bsky.app/app.bsky.feed.post/3l6oveex3ii2l", false},
		{"https://bsky.app/profile/did:plc:abc/post/xyz?ref=1", "at://did:plc:abc/app.bsky.feed.post/xyz", false},
		{"at://did:plc:abc/app.bsky.feed.post/xyz", "at://did:plc:abc/app.bsky.feed.post/xyz", false},
		{"at://did:plc:abc/app.bsky.graph.list/xyz", "", true},
		{"https://example.com/profile/a/post/b", "", true},
		{"https://bsky.app/profile/bsky.app", "", true},
		{"", "", true},
	}
	for _, tc := range cases {
		got, err := normalizePostURI(tc.in)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("normalizePostURI(%q) = %q, %v; want %q, err=%v", tc.in, got, err, tc.want, tc.wantErr)
		}
	}
}

func TestNormalizeStarterPackURI(t *testing.T) {
	got, err := normalizeStarterPackURI("https://bsky.app/starter-pack/bsky.app/3mzdvli2fkq23")
	if err != nil || got != "at://bsky.app/app.bsky.graph.starterpack/3mzdvli2fkq23" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := normalizeStarterPackURI("https://bsky.app/profile/bsky.app/post/x"); err == nil {
		t.Fatal("post URL accepted as starter pack")
	}
}

func TestNormalizeActor(t *testing.T) {
	cases := map[string]string{
		"@bsky.app":                              "bsky.app",
		"did:plc:abc":                            "did:plc:abc",
		"https://bsky.app/profile/jay.bsky.team": "jay.bsky.team",
	}
	for in, want := range cases {
		got, err := normalizeActor(in)
		if err != nil || got != want {
			t.Errorf("normalizeActor(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := normalizeActor("notahandle"); err == nil {
		t.Error("bare word accepted as actor")
	}
}

func TestPostPermalink(t *testing.T) {
	if got := postPermalink("at://did:plc:abc/app.bsky.feed.post/xyz", "alice.test"); got != "https://bsky.app/profile/alice.test/post/xyz" {
		t.Errorf("got %q", got)
	}
	if got := postPermalink("at://did:plc:abc/app.bsky.feed.post/xyz", "handle.invalid"); got != "https://bsky.app/profile/did:plc:abc/post/xyz" {
		t.Errorf("invalid handle fallback: got %q", got)
	}
}

func mkProfiles(dids ...string) []bskyProfile {
	out := make([]bskyProfile, 0, len(dids))
	for _, d := range dids {
		out = append(out, bskyProfile{DID: d, Handle: d + ".test"})
	}
	return out
}

func TestDiffGraph(t *testing.T) {
	added, removed, at, rt := diffGraph(nil, mkProfiles("a"), true)
	if len(added) != 0 || len(removed) != 0 || at || rt {
		t.Fatalf("baseline should report nothing: %v %v %v %v", added, removed, at, rt)
	}
	prev := &graphSnapshot{complete: true, members: map[string]string{"a": "a.test", "b": "b.test"}}
	added, removed, at, rt = diffGraph(prev, mkProfiles("b", "c"), true)
	if !at || !rt || len(added) != 1 || added[0].DID != "c" || len(removed) != 1 || removed[0].DID != "a" {
		t.Fatalf("got added=%v removed=%v at=%v rt=%v", added, removed, at, rt)
	}
	_, removed, _, rt = diffGraph(prev, mkProfiles("b"), false)
	if rt || len(removed) != 0 {
		t.Fatalf("capped list must not report removals: %v %v", removed, rt)
	}
	capped := &graphSnapshot{complete: false, members: map[string]string{"a": "a.test"}}
	added, _, at, _ = diffGraph(capped, mkProfiles("a", "z"), true)
	if at || len(added) != 0 {
		t.Fatalf("capped baseline must not report additions: %v %v", added, at)
	}
}

func TestNormalizeActorRejectsOtherHosts(t *testing.T) {
	if _, err := normalizeActor("https://example.com/profile/foo.com"); err == nil {
		t.Fatal("non-bsky.app profile URL accepted")
	}
}

func TestComputeOverlap(t *testing.T) {
	shared, ua, ub, j := computeOverlap(mkProfiles("a", "b", "c"), mkProfiles("b", "c", "d", "d"))
	if len(shared) != 2 || ua != 1 || ub != 1 || j != 0.5 {
		t.Fatalf("shared=%v ua=%d ub=%d j=%v", shared, ua, ub, j)
	}
	_, _, _, j = computeOverlap(nil, nil)
	if j != 0 {
		t.Fatalf("empty jaccard = %v", j)
	}
}

func TestFreshQueryKeySeparatesFilters(t *testing.T) {
	a := freshQueryKey("atproto", "latest", "", "", "")
	b := freshQueryKey("atproto", "latest", "", "en", "")
	if a == b {
		t.Fatal("lang filter must change the key")
	}
	if a != freshQueryKey(" atproto ", "latest", "", "", "") {
		t.Fatal("surrounding whitespace must not change the key")
	}
}

func TestFlattenAndUnroll(t *testing.T) {
	raw := `{
	  "post": {"uri": "at://did:plc:a/app.bsky.feed.post/2", "author": {"did": "did:plc:a", "handle": "a.test"}, "record": {"text": "two", "createdAt": "2024-01-01T00:01:00Z"}},
	  "parent": {"post": {"uri": "at://did:plc:a/app.bsky.feed.post/1", "author": {"did": "did:plc:a", "handle": "a.test"}, "record": {"text": "one", "createdAt": "2024-01-01T00:00:00Z"}}},
	  "replies": [
	    {"post": {"uri": "at://did:plc:b/app.bsky.feed.post/9", "author": {"did": "did:plc:b", "handle": "b.test"}, "record": {"text": "reply", "createdAt": "2024-01-01T00:03:00Z"}}},
	    {"post": {"uri": "at://did:plc:a/app.bsky.feed.post/3", "author": {"did": "did:plc:a", "handle": "a.test"}, "record": {"text": "three", "createdAt": "2024-01-01T00:02:00Z"}}},
	    {"$type": "app.bsky.feed.defs#notFoundPost"}
	  ]
	}`
	var root threadNode
	if err := json.Unmarshal([]byte(raw), &root); err != nil {
		t.Fatal(err)
	}
	rows := flattenThread(root)
	if len(rows) != 4 || rows[0].Depth != -1 || rows[1].Depth != 0 || rows[2].Text != "three" || rows[3].Text != "reply" {
		t.Fatalf("flatten rows = %+v", rows)
	}
	if rows[1].ParentURI != rows[0].URI {
		t.Fatalf("anchor parent = %q", rows[1].ParentURI)
	}
	un := unrollAuthor(root)
	if len(un) != 3 || un[0].Text != "one" || un[2].Text != "three" || un[2].Depth != 2 {
		t.Fatalf("unroll rows = %+v", un)
	}
}

func TestSummarizeActivity(t *testing.T) {
	raw := `[
	  {"post": {"uri": "at://did:plc:a/app.bsky.feed.post/1", "author": {"did": "did:plc:a", "handle": "a.test"}, "likeCount": 5,
	    "record": {"text": "hi #Go", "createdAt": "2024-01-01T00:00:00Z", "langs": ["EN"],
	      "facets": [{"features": [{"$type": "app.bsky.richtext.facet#tag", "tag": "Go"}, {"$type": "app.bsky.richtext.facet#link", "uri": "https://www.example.com/x"}]}]}}},
	  {"post": {"uri": "at://did:plc:a/app.bsky.feed.post/2", "author": {"did": "did:plc:a", "handle": "a.test"}, "likeCount": 9,
	    "record": {"text": "re", "createdAt": "2024-01-01T00:00:00Z", "reply": {"root": {}}}}},
	  {"post": {"uri": "at://did:plc:a/app.bsky.feed.post/3", "author": {"did": "did:plc:a", "handle": "a.test"}, "embed": {"$type": "app.bsky.embed.record#view"},
	    "record": {"text": "q", "createdAt": "2024-01-01T00:00:00Z"}}},
	  {"post": {"uri": "at://did:plc:z/app.bsky.feed.post/4", "author": {"did": "did:plc:z", "handle": "z.test"}, "record": {"text": "other", "createdAt": "2024-01-01T00:00:00Z"}},
	   "reason": {"$type": "app.bsky.feed.defs#reasonRepost", "indexedAt": "2024-01-01T00:00:00Z"}}
	]`
	var items []feedItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		t.Fatal(err)
	}
	v := summarizeActivity(items, "did:plc:a", 48*time.Hour, 2)
	if v.Originals != 1 || v.Replies != 1 || v.Quotes != 1 || v.Reposts != 1 {
		t.Fatalf("counts = %+v", v)
	}
	if v.PostsPerDay != 1.5 {
		t.Fatalf("posts/day = %v", v.PostsPerDay)
	}
	if len(v.TopPosts) != 2 || v.TopPosts[0].Likes != 9 {
		t.Fatalf("top posts = %+v", v.TopPosts)
	}
	if len(v.Hashtags) != 1 || v.Hashtags[0].Key != "#go" || len(v.LinkDomains) != 1 || v.LinkDomains[0].Key != "example.com" || v.Languages[0].Key != "en" {
		t.Fatalf("facets = %+v %+v %+v", v.Hashtags, v.LinkDomains, v.Languages)
	}
}

func TestSummarizeActivityCountsLinkCards(t *testing.T) {
	raw := `[
	  {"post": {"uri": "at://did:plc:a/app.bsky.feed.post/1", "author": {"did": "did:plc:a", "handle": "a.test"},
	    "embed": {"$type": "app.bsky.embed.external#view", "external": {"uri": "https://news.example.org/story"}},
	    "record": {"text": "card only", "createdAt": "2024-01-01T00:00:00Z"}}},
	  {"post": {"uri": "at://did:plc:a/app.bsky.feed.post/2", "author": {"did": "did:plc:a", "handle": "a.test"},
	    "embed": {"$type": "app.bsky.embed.recordWithMedia#view", "media": {"$type": "app.bsky.embed.external#view", "external": {"uri": "https://www.news.example.org/b"}}},
	    "record": {"text": "facet and card", "createdAt": "2024-01-01T00:00:00Z",
	      "facets": [{"features": [{"$type": "app.bsky.richtext.facet#link", "uri": "https://news.example.org/b"}]}]}}}
	]`
	var items []feedItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		t.Fatal(err)
	}
	v := summarizeActivity(items, "did:plc:a", 24*time.Hour, 1)
	if len(v.LinkDomains) != 1 || v.LinkDomains[0].Key != "news.example.org" || v.LinkDomains[0].Count != 2 {
		t.Fatalf("link domains = %+v", v.LinkDomains)
	}
}
