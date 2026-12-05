// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
	"time"
)

func TestInstanceAPIBase(t *testing.T) {
	cases := map[string]string{
		"lemmy.ml":                    "https://lemmy.ml/api/v3",
		"https://lemmy.world":         "https://lemmy.world/api/v3",
		"https://lemmy.world/api/v3/": "https://lemmy.world/api/v3",
		"http://localhost:8536":       "http://localhost:8536/api/v3",
	}
	for in, want := range cases {
		got, err := instanceAPIBase(in)
		if err != nil || got != want {
			t.Errorf("instanceAPIBase(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := instanceAPIBase("  "); err == nil {
		t.Error("instanceAPIBase(blank) should fail")
	}
}

func TestParseWindow(t *testing.T) {
	cases := map[string]time.Duration{"24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "2w": 14 * 24 * time.Hour, "30m": 30 * time.Minute}
	for in, want := range cases {
		got, err := parseWindow(in)
		if err != nil || got != want {
			t.Errorf("parseWindow(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"0d", "x", "-3h", "d"} {
		if _, err := parseWindow(bad); err == nil {
			t.Errorf("parseWindow(%q) should fail", bad)
		}
	}
}

func TestQualifiedName(t *testing.T) {
	got := qualifiedName(map[string]any{"name": "linux", "actor_id": "https://lemmy.ml/c/linux"})
	if got != "linux@lemmy.ml" {
		t.Fatalf("qualifiedName = %q", got)
	}
	if qualifiedName(nil) != "" {
		t.Fatal("qualifiedName(nil) should be empty")
	}
}

func TestBuildCommentTree(t *testing.T) {
	mk := func(id int64, path string) *threadComment {
		return &threadComment{ID: id, path: path, Replies: []*threadComment{}}
	}
	order := []*threadComment{mk(1, "0.1"), mk(2, "0.1.2"), mk(3, "0.1.2.3"), mk(4, "0.4"), mk(5, "0.9.5")}
	byID := map[int64]*threadComment{}
	for _, c := range order {
		byID[c.ID] = c
	}
	roots := buildCommentTree(order, byID, 0, 0)
	if len(roots) != 3 { // 1, 4, and orphan 5 whose parent 9 was not fetched
		t.Fatalf("roots = %d, want 3", len(roots))
	}
	if len(roots[0].Replies) != 1 || roots[0].Replies[0].ID != 2 || len(roots[0].Replies[0].Replies) != 1 {
		t.Fatalf("nesting wrong: %+v", roots[0])
	}
	if roots[0].Replies[0].Replies[0].Depth != 2 {
		t.Fatalf("depth = %d, want 2", roots[0].Replies[0].Replies[0].Depth)
	}

	// max-depth 1 drops the grandchild.
	order = []*threadComment{mk(1, "0.1"), mk(2, "0.1.2"), mk(3, "0.1.2.3")}
	byID = map[int64]*threadComment{1: order[0], 2: order[1], 3: order[2]}
	roots = buildCommentTree(order, byID, 0, 1)
	if len(roots) != 1 || len(roots[0].Replies) != 1 || len(roots[0].Replies[0].Replies) != 0 {
		t.Fatalf("max-depth not applied: %+v", roots)
	}

	// --focus drops the focus comment; its replies become depth-0 roots.
	order = []*threadComment{mk(5, "0.5"), mk(6, "0.5.6"), mk(8, "0.5.6.8")}
	byID = map[int64]*threadComment{5: order[0], 6: order[1], 8: order[2]}
	roots = buildCommentTree(order, byID, 5, 1)
	if len(roots) != 1 || roots[0].ID != 6 || roots[0].Depth != 0 || len(roots[0].Replies) != 1 || roots[0].Replies[0].Depth != 1 {
		t.Fatalf("focus tree wrong: %+v", roots)
	}
}

func TestInstanceAPIBaseRejectsOtherSchemes(t *testing.T) {
	for _, in := range []string{"ftp://lemmy.ml", "gopher://x", "file:///etc"} {
		if _, err := instanceAPIBase(in); err == nil {
			t.Fatalf("%q should be rejected", in)
		}
	}
	if got, err := instanceAPIBase("http://localhost:8536"); err != nil || got != "http://localhost:8536/api/v3" {
		t.Fatalf("http host: %q %v", got, err)
	}
}

func TestNormalizeLinkURL(t *testing.T) {
	a := normalizeLinkURL("https://www.GitHub.com/LemmyNet/lemmy/")
	b := normalizeLinkURL("http://github.com/LemmyNet/lemmy")
	if a != b {
		t.Fatalf("%q != %q", a, b)
	}
	if normalizeLinkURL("https://example.com/a?x=1") == normalizeLinkURL("https://example.com/a?x=2") {
		t.Fatal("query strings must stay significant")
	}
}

func TestModlogAction(t *testing.T) {
	entry := map[string]any{
		"moderator":       map[string]any{"name": "m"},
		"mod_remove_post": map[string]any{"id": float64(7), "when_": "2026-12-05T01:00:00Z"},
	}
	action, when := modlogAction(entry)
	if when != "2026-12-05T01:00:00Z" || jnum(action, "id") != 7 {
		t.Fatalf("modlogAction = %v, %q", action, when)
	}
}

func TestFlattenModlogPage(t *testing.T) {
	page := []byte(`{"removed_posts":[{"mod_remove_post":{"id":7,"when_":"2026-12-01T00:00:00Z"},"post":{"id":1}}],
"banned":[{"mod_ban":{"id":9,"when_":"2026-12-02T00:00:00Z"}},{"mod_ban":{"id":10,"when_":"2026-12-03T00:00:00Z"}}],
"hidden_communities":[]}`)
	rows, err := flattenModlogPage(page)
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	var first map[string]any
	if err := json.Unmarshal(rows[0], &first); err != nil {
		t.Fatal(err)
	}
	if first["id"] != "banned:9" || first["action"] != "banned" || first["action_type"] != "mod_ban" || first["when_"] != "2026-12-02T00:00:00Z" {
		t.Fatalf("unexpected row %v", first)
	}
	empty, err := flattenModlogPage([]byte(`{"banned":[]}`))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty page: %d %v", len(empty), err)
	}
}
