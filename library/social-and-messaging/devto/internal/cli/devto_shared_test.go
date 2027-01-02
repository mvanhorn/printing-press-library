// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseArticleRef(t *testing.T) {
	cases := []struct {
		in       string
		id, u, s string
		wantErr  bool
	}{
		{in: "5152084", id: "5152084"},
		{in: "Dev.to/ben/meme-monday-4f37", u: "ben", s: "meme-monday-4f37"},
		{in: "https://medium.com/@x/y", wantErr: true},
		{in: "https://dev.to/ben/meme-monday-4f37", u: "ben", s: "meme-monday-4f37"},
		{in: "https://dev.to/ben/meme-monday-4f37/comments?x=1#c", u: "ben", s: "meme-monday-4f37"},
		{in: "dev.to/ben/meme-monday-4f37/", u: "ben", s: "meme-monday-4f37"},
		{in: "ben/meme-monday-4f37", u: "ben", s: "meme-monday-4f37"},
		{in: "/ben/meme-monday-4f37?utm=x", u: "ben", s: "meme-monday-4f37"},
		{in: "https://dev.to/ben", wantErr: true},
		{in: "nope", wantErr: true},
		{in: "  ", wantErr: true},
	}
	for _, c := range cases {
		got, err := parseArticleRef(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("parseArticleRef(%q) = %+v, want error", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("parseArticleRef(%q) error: %v", c.in, err)
		}
		if got.ID != c.id || got.Username != c.u || got.Slug != c.s {
			t.Errorf("parseArticleRef(%q) = %+v, want id=%q user=%q slug=%q", c.in, got, c.id, c.u, c.s)
		}
	}
	if p := (articleRef{Username: "ben", Slug: "x-1"}).apiPath(); p != "/api/articles/ben/x-1" {
		t.Errorf("apiPath = %q", p)
	}
}

func TestDevTagListBothShapes(t *testing.T) {
	var list devArticle
	if err := json.Unmarshal([]byte(`{"id":1,"tag_list":["Go","#webdev","go"]}`), &list); err != nil {
		t.Fatal(err)
	}
	if want := []string{"go", "webdev"}; !reflect.DeepEqual(list.tagSet(), want) {
		t.Errorf("array tag_list = %v, want %v", list.tagSet(), want)
	}
	var detail devArticle
	if err := json.Unmarshal([]byte(`{"id":2,"tag_list":"discuss, jokes","tags":["discuss","jokes"]}`), &detail); err != nil {
		t.Fatal(err)
	}
	if want := []string{"discuss", "jokes"}; !reflect.DeepEqual(detail.tagSet(), want) {
		t.Errorf("string tag_list = %v, want %v", detail.tagSet(), want)
	}
}

func TestFlattenComments(t *testing.T) {
	raw := `[{"id_code":"a","body_html":"<p>Hi &amp; welcome</p>","user":{"username":"x"},"children":[
	           {"id_code":"b","body_html":"<p>reply</p>","user":{"username":"y"},"children":[
	              {"id_code":"c","body_html":"deep","user":{"username":"x"},"children":[]}]}]},
	         {"id_code":"d","body_html":"<p>second</p>","user":{"username":"z"},"children":[]}]`
	var tree []devComment
	if err := json.Unmarshal([]byte(raw), &tree); err != nil {
		t.Fatal(err)
	}
	rows := make([]threadRow, 0)
	if n := flattenComments(tree, 0, "", &rows); n != 4 {
		t.Fatalf("total = %d, want 4", n)
	}
	gotOrder := []string{rows[0].IDCode, rows[1].IDCode, rows[2].IDCode, rows[3].IDCode}
	if !reflect.DeepEqual(gotOrder, []string{"a", "b", "c", "d"}) {
		t.Errorf("order = %v", gotOrder)
	}
	if rows[0].Text != "Hi & welcome" || rows[0].Replies != 1 || rows[0].Descendants != 2 {
		t.Errorf("root row = %+v", rows[0])
	}
	if rows[2].Depth != 2 || rows[2].ParentID != "b" {
		t.Errorf("deep row = %+v", rows[2])
	}
	if got := filterThreadRows(rows, 0, ""); len(got) != 2 {
		t.Errorf("max-depth 0 kept %d rows, want 2", len(got))
	}
	if got := filterThreadRows(rows, -1, "@X"); len(got) != 2 || got[1].IDCode != "c" {
		t.Errorf("author filter = %+v", got)
	}
}

func testArticles(now time.Time) []devArticle {
	at := func(h int) string { return now.Add(-time.Duration(h) * time.Hour).Format(time.RFC3339) }
	return []devArticle{
		{ID: 1, Title: "old go", TagList: devTagList{"go"}, PublishedAt: at(24 * 30), Reactions: 500, User: devPerson{Username: "a"}},
		{ID: 2, Title: "fast go", TagList: devTagList{"go", "devops"}, PublishedAt: at(2), Reactions: 20, Comments: 3, ReadingTime: 4, User: devPerson{Username: "b"}},
		{ID: 3, Title: "big devops", TagList: devTagList{"devops"}, PublishedAt: at(48), Reactions: 60, ReadingTime: 15, User: devPerson{Username: "a"}},
		{ID: 4, Title: "rust", TagList: devTagList{"rust"}, PublishedAt: at(5), Reactions: 99, User: devPerson{Username: "c"}},
		{ID: 5, Title: "quiet go", TagList: devTagList{"go", "help"}, PublishedAt: at(72), Reactions: 1, User: devPerson{Username: "d"}},
	}
}

func TestBuildDigest(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	arts := testArticles(now)
	byReactions := buildDigest(arts, []string{"go", "devops"}, 7, 0, 0, "reactions", 0, now)
	ids := []int64{}
	for _, r := range byReactions {
		ids = append(ids, r.ID)
	}
	if !reflect.DeepEqual(ids, []int64{3, 2, 5}) {
		t.Errorf("reactions order = %v, want [3 2 5] (old post and rust excluded)", ids)
	}
	if byReactions[0].Rank != 1 {
		t.Errorf("rank not assigned: %+v", byReactions[0])
	}
	byVelocity := buildDigest(arts, []string{"go", "devops"}, 7, 0, 0, "velocity", 1, now)
	if len(byVelocity) != 1 || byVelocity[0].ID != 2 {
		t.Errorf("velocity top = %+v, want id 2", byVelocity)
	}
	short := buildDigest(arts, []string{"devops"}, 7, 10, 0, "reactions", 0, now)
	if len(short) != 1 || short[0].ID != 2 {
		t.Errorf("max-reading-time filter = %+v", short)
	}
	if none := buildDigest(arts, []string{"zzz"}, 7, 0, 0, "reactions", 0, now); len(none) != 0 {
		t.Errorf("unknown tag matched %d rows", len(none))
	}
}

func TestBuildUnanswered(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	rows := buildUnanswered(testArticles(now), []string{"go", "devops"}, 14, 0, now)
	ids := []int64{}
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.Comments != 0 {
			t.Errorf("row %d has comments", r.ID)
		}
	}
	if !reflect.DeepEqual(ids, []int64{5, 3}) {
		t.Errorf("unanswered = %v, want oldest first [5 3]", ids)
	}
}

func TestBuildTagStatsAndFocus(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	arts := testArticles(now)
	stats := buildTagStats(arts, 1, "articles")
	if stats[0].Tag != "go" || stats[0].Articles != 3 || stats[0].TotalReactions != 521 {
		t.Errorf("top tag = %+v", stats[0])
	}
	if got := buildTagStats(arts, 3, "reactions"); len(got) != 1 {
		t.Errorf("min-articles 3 kept %d tags, want 1", len(got))
	}
	f := buildTagFocus(arts, "go", now)
	if f.Articles != 3 || len(f.CoTags) != 2 || f.TopAuthors[0].Username != "a" || f.TopPosts[0].ID != 1 {
		t.Errorf("focus = %+v", f)
	}
	if empty := buildTagFocus(arts, "zzz", now); empty.Articles != 0 || empty.Note == "" || empty.CoTags == nil {
		t.Errorf("empty focus = %+v", empty)
	}
}

func TestSummaries(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	arts := testArticles(now)
	var v orgPulseView
	summarizeOrgArticles(&v, arts, now)
	if v.Posts != 5 || v.MedianReactions != 60 || v.Authors[0].Username != "a" || len(v.TopPosts) != 5 {
		t.Errorf("org summary = %+v", v)
	}
	var a authorView
	summarizeAuthor(&a, arts[:2], now)
	if a.Articles != 2 || a.MedianReactions != 260 || a.PostsPerMonth <= 0 || a.BestPosts[0].ID != 1 {
		t.Errorf("author summary = %+v", a)
	}
	if median(nil) != 0 || median([]int{3, 1, 2}) != 2 {
		t.Error("median wrong")
	}
}

func TestHTMLToText(t *testing.T) {
	got := htmlToText("<p>Hello <strong>world</strong> &#39;x&#39;</p><p>Second</p>")
	if got != "Hello world 'x'\n\nSecond" {
		t.Errorf("htmlToText = %q", got)
	}
}

func TestHTMLToTextImagesAndToolbar(t *testing.T) {
	got := htmlToText(`<p><img src="https://i.example/a.png" alt="x"></p><div>Enter fullscreen mode</div><div>Exit fullscreen mode</div><p>ok</p>`)
	if got != "[image: https://i.example/a.png]\n\nok" {
		t.Errorf("htmlToText = %q", got)
	}
}

func TestVelocityUsesSyncTime(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	a := devArticle{Reactions: 50, PublishedAt: "2026-12-01T00:00:00Z", SyncedAt: "2026-12-01T01:00:00Z"}
	r := newArticleRow(a, now, nil)
	if r.Velocity != 50 || r.HoursOld != 96 {
		t.Errorf("velocity=%v hours_old=%v", r.Velocity, r.HoursOld)
	}
}

func TestDedupeArticlesPrefersNewestSync(t *testing.T) {
	raws := []rawArticleRow{
		{data: `{"id":1,"title":"old","public_reactions_count":90}`, synced: "2026-12-01T00:00:00Z"},
		{data: `{"id":1,"title":"new","public_reactions_count":10}`, synced: "2026-12-04T00:00:00Z"},
		{data: `{"id":2,"title":"dated"}`, synced: "2026-12-02 10:00:00"},
		{data: `{"id":2,"title":"undated"}`, synced: ""},
		{data: `{"id":3,"title":"first"}`, synced: "2026-12-02T00:00:00Z"},
		{data: `{"id":3,"title":"tie"}`, synced: "2026-12-02T00:00:00Z"},
	}
	got := dedupeArticles(raws)
	want := map[int64]string{1: "new", 2: "dated", 3: "first"}
	if len(got) != 3 {
		t.Fatalf("got %d articles", len(got))
	}
	for _, a := range got {
		if a.Title != want[a.ID] {
			t.Errorf("id %d: got %q want %q", a.ID, a.Title, want[a.ID])
		}
	}
}

func TestSyncCheckpointScopeKeysFilters(t *testing.T) {
	mk := func(tag string) *syncUserParams {
		return &syncUserParams{perResource: map[string]map[string]string{"articles": {"tag": tag, "per_page": "100"}}}
	}
	goKey := syncCheckpointScope("articles", false, mk("go"), nil, nil)
	rustKey := syncCheckpointScope("articles", false, mk("rust"), nil, nil)
	if goKey == rustKey {
		t.Fatalf("tag filters share a checkpoint: %q", goKey)
	}
	if !strings.Contains(goKey, "param:tag=go") || strings.Contains(goKey, "per_page") {
		t.Errorf("unexpected key %q", goKey)
	}
	if !syncScopeIsFiltered(goKey) {
		t.Error("filtered key not reported as filtered")
	}
	if syncScopeIsFiltered(syncCheckpointScope("articles", false, nil, nil, nil)) {
		t.Error("unfiltered key reported as filtered")
	}
}
