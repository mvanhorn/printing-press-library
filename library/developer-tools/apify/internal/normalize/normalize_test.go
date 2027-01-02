// Copyright 2026 Kevin Magnan and contributors. Licensed under Apache-2.0. See LICENSE.

package normalize

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func decodeRows(t *testing.T, raw string) []map[string]any {
	t.Helper()
	var rows []map[string]any
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("decode rows: %v", err)
	}
	return rows
}

func itemTitles(items []*Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		if it == nil {
			continue
		}
		out[i] = it.Title
	}
	return out
}

// TestNormalizeBatch_ItemsExpansion covers the items-path expansion contract:
// no path leaves rows unchanged; a nested array path expands map elements; an
// empty array yields zero items; a missing or non-array path keeps the row;
// mixed array elements keep only maps.
func TestNormalizeBatch_ItemsExpansion(t *testing.T) {
	t.Parallel()

	articleProfile := &Profile{
		Actor: "test/expander",
		Items: "news_results",
		Title: []string{"title"},
		URL:   []string{"link"},
		Body:  []string{"snippet"},
	}
	nestedProfile := &Profile{
		Actor: "test/nested",
		Items: "page.articles",
		Title: []string{"title"},
		URL:   []string{"link"},
	}
	noItemsProfile := &Profile{
		Actor: "test/plain",
		Title: []string{"title"},
		URL:   []string{"link"},
	}

	cases := []struct {
		name       string
		profile    *Profile
		raw        string
		wantTitles []string
	}{
		{
			name:    "profile without items keeps each row",
			profile: noItemsProfile,
			raw: `[
				{"title":"One","link":"https://example.com/1","news_results":[{"title":"nested"}]},
				{"title":"Two","link":"https://example.com/2"}
			]`,
			wantTitles: []string{"One", "Two"},
		},
		{
			name:    "nested array path expands inner maps",
			profile: nestedProfile,
			raw: `[{
				"page": {
					"articles": [
						{"title":"Inner A","link":"https://example.com/a"},
						{"title":"Inner B","link":"https://example.com/b"}
					]
				}
			}]`,
			wantTitles: []string{"Inner A", "Inner B"},
		},
		{
			name:       "empty array yields no items",
			profile:    articleProfile,
			raw:        `[{"news_results":[]}]`,
			wantTitles: []string{},
		},
		{
			name:       "missing path keeps the row",
			profile:    articleProfile,
			raw:        `[{"title":"Page title","link":"https://example.com/page"}]`,
			wantTitles: []string{"Page title"},
		},
		{
			name:       "non-array string path keeps the row",
			profile:    articleProfile,
			raw:        `[{"news_results":"not-an-array","title":"Page title"}]`,
			wantTitles: []string{"Page title"},
		},
		{
			name:       "non-array object path keeps the row",
			profile:    articleProfile,
			raw:        `[{"news_results":{"title":"Object"},"title":"Page title"}]`,
			wantTitles: []string{"Page title"},
		},
		{
			name:    "mixed array elements keep only maps",
			profile: articleProfile,
			raw: `[{
				"news_results": [
					{"title":"Keep me","link":"https://example.com/keep"},
					"skip string",
					12,
					null,
					true,
					["nested","array"],
					{"title":"Keep two","link":"https://example.com/keep2"}
				]
			}]`,
			wantTitles: []string{"Keep me", "Keep two"},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := &Registry{
				profiles: map[string]*Profile{
					normalizeActorKey(tc.profile.Actor): tc.profile,
				},
				fallback: defaultFallback(),
			}
			got := itemTitles(r.NormalizeBatch(tc.profile.Actor, decodeRows(t, tc.raw)))
			if !reflect.DeepEqual(got, tc.wantTitles) {
				t.Fatalf("titles = %#v, want %#v", got, tc.wantTitles)
			}
		})
	}
}

// TestNormalizeBatch_EmbeddedGoogleNewsAPIProfile JSON-decodes a page-shaped
// dataset row and runs it through the embedded johnvc/GoogleNewsAPI profile so
// the YAML items path and expansion are checked together.
func TestNormalizeBatch_EmbeddedGoogleNewsAPIProfile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	p := r.Lookup("johnvc/GoogleNewsAPI")
	if p.Actor != "johnvc/GoogleNewsAPI" || p.Items != "news_results" {
		t.Fatalf("embedded profile actor=%q items=%q, want johnvc/GoogleNewsAPI / news_results", p.Actor, p.Items)
	}

	pageJSON := `{
		"search_query": "AI",
		"news_results": [
			{
				"title": "First article",
				"link": "https://example.com/first",
				"snippet": "alpha",
				"source": {"name": "Wire"},
				"published_at": "2026-10-22 15:04:05 UTC"
			},
			{
				"title": "Second article",
				"link": "https://example.com/second",
				"snippet": "beta",
				"source": "Reuters",
				"date": "2026-10-21"
			}
		]
	}`
	var row map[string]any
	if err := json.Unmarshal([]byte(pageJSON), &row); err != nil {
		t.Fatalf("decode page: %v", err)
	}

	got := r.NormalizeBatch("johnvc/GoogleNewsAPI", []map[string]any{row})
	if len(got) != 2 {
		t.Fatalf("got %d items, want 2 (one per news_results element)", len(got))
	}
	if got[0].Title != "First article" || got[0].URL != "https://example.com/first" || got[0].Body != "alpha" || got[0].Author != "Wire" {
		t.Errorf("item 0 = title=%q url=%q body=%q author=%q", got[0].Title, got[0].URL, got[0].Body, got[0].Author)
	}
	if got[1].Title != "Second article" || got[1].URL != "https://example.com/second" || got[1].Body != "beta" || got[1].Author != "Reuters" {
		t.Errorf("item 1 = title=%q url=%q body=%q author=%q", got[1].Title, got[1].URL, got[1].Body, got[1].Author)
	}
	wantPub := time.Date(2026, 10, 22, 15, 4, 5, 0, time.UTC)
	if !got[0].PublishedAt.Equal(wantPub) {
		t.Errorf("item 0 published_at = %v, want %v", got[0].PublishedAt, wantPub)
	}
	wantDate := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	if !got[1].PublishedAt.Equal(wantDate) {
		t.Errorf("item 1 published_at = %v, want %v", got[1].PublishedAt, wantDate)
	}

	empty := decodeRows(t, `[{"news_results":[]}]`)
	if gotEmpty := r.NormalizeBatch("johnvc/GoogleNewsAPI", empty); len(gotEmpty) != 0 {
		t.Errorf("empty news_results yielded %d items, want 0", len(gotEmpty))
	}
}

// TestNormalize_EmbeddedYouTubeProfiles checks that the YouTube profiles are
// keyed to Actors that exist and that a row of the shape both Actors return
// maps onto the unified Item.
func TestNormalize_EmbeddedYouTubeProfiles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}

	row := decodeRows(t, `[{
		"title": "A Short",
		"url": "https://www.youtube.com/shorts/abc123",
		"text": "Description text",
		"channelName": "Example Channel",
		"date": "2026-10-05T23:21:46.000Z",
		"viewCount": 50828,
		"likes": 971,
		"commentsCount": null
	}]`)[0]
	wantPub := time.Date(2026, 10, 5, 23, 21, 46, 0, time.UTC)

	for _, actor := range []string{"streamers/youtube-scraper", "johnvc/youtube-shorts-api"} {
		if p := r.Lookup(actor); p.Actor != actor {
			t.Errorf("Lookup(%q) = profile %q, want the embedded %q profile", actor, p.Actor, actor)
			continue
		}
		got, err := r.Normalize(actor, row)
		if err != nil {
			t.Fatalf("Normalize(%q): %v", actor, err)
		}
		if got.Title != "A Short" || got.URL != "https://www.youtube.com/shorts/abc123" || got.Body != "Description text" || got.Author != "Example Channel" {
			t.Errorf("%s: title=%q url=%q body=%q author=%q", actor, got.Title, got.URL, got.Body, got.Author)
		}
		if !got.PublishedAt.Equal(wantPub) {
			t.Errorf("%s: published_at = %v, want %v", actor, got.PublishedAt, wantPub)
		}
		if got.EngagementScore != 50828 {
			t.Errorf("%s: engagement_score = %d, want 50828 (viewCount)", actor, got.EngagementScore)
		}
	}
}

// TestNormalize_EmbeddedLiveActorProfiles checks that the Hacker News, smart
// article and Reddit profiles are keyed to Actors that exist and that a row of
// the shape each Actor returns maps onto the unified Item.
func TestNormalize_EmbeddedLiveActorProfiles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}

	redditRow := `[{
		"title": "Go puzzler",
		"url": "https://www.reddit.com/r/golang/comments/1xihr8n/go_puzzler/",
		"body": "Post text",
		"username": "wjholden",
		"createdAt": "2026-10-29T11:48:19.000Z",
		"dataType": "post",
		"upVotes": 42,
		"numberOfComments": 7
	}]`

	cases := []struct {
		actor      string
		row        string
		title      string
		url        string
		body       string
		author     string
		published  time.Time
		engagement int64
	}{
		{
			actor: "constructive_calm/hacker-news-scraper",
			row: `[{
				"title": "A story",
				"url": "https://example.com/post",
				"hnUrl": "https://news.ycombinator.com/item?id=50282838",
				"text": null,
				"by": "csmantle",
				"createdAt": "2026-10-29T00:25:45.000Z",
				"time": 1793233545,
				"score": 531,
				"descendants": 108,
				"type": "story"
			}]`,
			title:      "A story",
			url:        "https://example.com/post",
			author:     "csmantle",
			published:  time.Date(2026, 10, 29, 0, 25, 45, 0, time.UTC),
			engagement: 531,
		},
		{
			actor: "lukaskrivka/article-extractor-smart",
			row: `[{
				"url": "https://www.example.com/2026/apr/27/an-article",
				"loadedUrl": "https://www.example.com/2026/apr/27/an-article",
				"title": "An article",
				"text": "Article text",
				"date": "2026-04-27T04:00:32.000Z",
				"publisher": "Example News"
			}]`,
			title:     "An article",
			url:       "https://www.example.com/2026/apr/27/an-article",
			body:      "Article text",
			published: time.Date(2026, 4, 27, 4, 0, 32, 0, time.UTC),
		},
		{
			actor:      "trudax/reddit-scraper-lite",
			row:        redditRow,
			title:      "Go puzzler",
			url:        "https://www.reddit.com/r/golang/comments/1xihr8n/go_puzzler/",
			body:       "Post text",
			author:     "wjholden",
			published:  time.Date(2026, 10, 29, 11, 48, 19, 0, time.UTC),
			engagement: 42,
		},
		{
			actor:      "trudax/reddit-scraper",
			row:        redditRow,
			title:      "Go puzzler",
			url:        "https://www.reddit.com/r/golang/comments/1xihr8n/go_puzzler/",
			body:       "Post text",
			author:     "wjholden",
			published:  time.Date(2026, 10, 29, 11, 48, 19, 0, time.UTC),
			engagement: 42,
		},
	}

	for _, tc := range cases {
		if p := r.Lookup(tc.actor); p.Actor != tc.actor {
			t.Errorf("Lookup(%q) = profile %q, want the embedded %q profile", tc.actor, p.Actor, tc.actor)
			continue
		}
		got, err := r.Normalize(tc.actor, decodeRows(t, tc.row)[0])
		if err != nil {
			t.Fatalf("Normalize(%q): %v", tc.actor, err)
		}
		if got.Title != tc.title || got.URL != tc.url || got.Body != tc.body || got.Author != tc.author {
			t.Errorf("%s: title=%q url=%q body=%q author=%q", tc.actor, got.Title, got.URL, got.Body, got.Author)
		}
		if !got.PublishedAt.Equal(tc.published) {
			t.Errorf("%s: published_at = %v, want %v", tc.actor, got.PublishedAt, tc.published)
		}
		if got.EngagementScore != tc.engagement {
			t.Errorf("%s: engagement_score = %d, want %d (upVotes or score)", tc.actor, got.EngagementScore, tc.engagement)
		}
	}
}

// TestNormalize_ReplacementActorProfiles checks that the Reddit and X Actors
// named in the CLI examples have embedded profiles and that a row of the shape
// each Actor returns maps onto the unified Item.
func TestNormalize_ReplacementActorProfiles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}

	cases := []struct {
		actor      string
		row        string
		title      string
		url        string
		body       string
		author     string
		published  time.Time
		engagement int64
	}{
		{
			actor: "khadinakbar/reddit-posts-comments-scraper",
			row: `{
				"type": "post",
				"id": "t3_1xihr8n",
				"title": "Go puzzler",
				"body": "Post text",
				"author": "u/wjholden",
				"subreddit": "r/golang",
				"score": 42,
				"num_comments": 7,
				"url": "https://www.reddit.com/r/golang/comments/1xihr8n/go_puzzler/",
				"created_at": "2026-10-29T11:48:19.000Z"
			}`,
			title:      "Go puzzler",
			url:        "https://www.reddit.com/r/golang/comments/1xihr8n/go_puzzler/",
			body:       "Post text",
			author:     "u/wjholden",
			published:  time.Date(2026, 10, 29, 11, 48, 19, 0, time.UTC),
			engagement: 42,
		},
		{
			actor: "khadinakbar/x-twitter-search-scraper",
			row: `{
				"recordType": "tweet",
				"tweetId": "1983500000000000000",
				"tweetUrl": "https://x.com/golang/status/1983500000000000000",
				"text": "Go 1.26 is released",
				"createdAt": "2026-10-29T11:48:19.000Z",
				"authorUsername": "golang",
				"authorName": "Go",
				"likeCount": 310,
				"retweetCount": 40
			}`,
			title:      "Go 1.26 is released",
			url:        "https://x.com/golang/status/1983500000000000000",
			body:       "Go 1.26 is released",
			author:     "golang",
			published:  time.Date(2026, 10, 29, 11, 48, 19, 0, time.UTC),
			engagement: 310,
		},
	}

	for _, tc := range cases {
		if p := r.Lookup(tc.actor); p.Actor != tc.actor {
			t.Errorf("Lookup(%q) = profile %q, want the embedded %q profile", tc.actor, p.Actor, tc.actor)
			continue
		}
		got, err := r.Normalize(tc.actor, decodeRows(t, "["+tc.row+"]")[0])
		if err != nil {
			t.Fatalf("Normalize(%q): %v", tc.actor, err)
		}
		if got.Title != tc.title || got.URL != tc.url || got.Body != tc.body || got.Author != tc.author {
			t.Errorf("%s: title=%q url=%q body=%q author=%q", tc.actor, got.Title, got.URL, got.Body, got.Author)
		}
		if !got.PublishedAt.Equal(tc.published) {
			t.Errorf("%s: published_at = %v, want %v", tc.actor, got.PublishedAt, tc.published)
		}
		if got.EngagementScore != tc.engagement {
			t.Errorf("%s: engagement_score = %d, want %d", tc.actor, got.EngagementScore, tc.engagement)
		}
	}
}
