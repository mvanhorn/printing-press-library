// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestNewsStoreLifecycleAndFTS(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "news.db")
	st, err := OpenWithContext(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenWithContext: %v", err)
	}
	defer st.Close()

	feed := NewsFeed{
		ID:      "feed-simon",
		Name:    "Simon Willison",
		URL:     "https://simonwillison.net/atom/everything/",
		Pack:    "newsletters-substacks",
		Enabled: true,
	}
	if err := st.UpsertFeed(ctx, feed); err != nil {
		t.Fatalf("UpsertFeed: %v", err)
	}
	if err := st.UpdateFeedSyncState(ctx, feed.ID, 200, `"etag-1"`, "Mon, 01 Dec 2026 00:00:00 GMT", "", 10); err != nil {
		t.Fatalf("UpdateFeedSyncState: %v", err)
	}
	feeds, err := st.ListFeeds(ctx, "newsletters-substacks", true)
	if err != nil || len(feeds) != 1 {
		t.Fatalf("ListFeeds got %d err=%v", len(feeds), err)
	}
	if feeds[0].ETag != `"etag-1"` || feeds[0].ItemCount != 10 {
		t.Fatalf("unexpected feed sync state: %+v", feeds[0])
	}

	now := time.Now().UTC()
	articles := []NewsArticle{
		{
			ID:              "art-1",
			Title:           "SQLite FTS5 Tips",
			CleanTitle:      "SQLite FTS5 Tips",
			URL:             "https://simonwillison.net/2026/sqlite-fts5",
			CanonicalURL:    "https://simonwillison.net/2026/sqlite-fts5",
			Publisher:       "Simon Willison",
			PublisherDomain: "simonwillison.net",
			Source:          "rss-pack",
			FeedID:          feed.ID,
			Pack:            "newsletters-substacks",
			PublishedAt:     now.Format(time.RFC3339),
			PublishedDate:   now.Format("2006-01-02"),
			Summary:         "Fast local full-text search tricks in SQLite.",
			Content:         "<p>Using BM25 with SQLite FTS5 makes offline newsletter search instant.</p>",
		},
	}
	n, err := st.UpsertNewsArticles(ctx, articles)
	if err != nil || n != 1 {
		t.Fatalf("UpsertNewsArticles got %d err=%v", n, err)
	}

	hits, err := st.SearchNewsArticles(ctx, "BM25 SQLite", "newsletters-substacks", "", 30, 10)
	if err != nil || len(hits) != 1 || hits[0].ID != "art-1" {
		t.Fatalf("SearchNewsArticles got %+v err=%v", hits, err)
	}

	total, unread, err := st.CountNewsArticles(ctx, "newsletters-substacks")
	if err != nil || total != 1 || unread != 1 {
		t.Fatalf("CountNewsArticles got %d/%d err=%v", total, unread, err)
	}
	if _, err := st.SetArticleRead(ctx, "art-1", "", true); err != nil {
		t.Fatalf("SetArticleRead: %v", err)
	}
	_, unreadAfter, err := st.CountNewsArticles(ctx, "newsletters-substacks")
	if err != nil || unreadAfter != 0 {
		t.Fatalf("expected 0 unread after mark-read, got %d err=%v", unreadAfter, err)
	}

	stats, err := st.FeedAuditStats(ctx, "")
	if err != nil || len(stats) != 1 || stats[0].ArticleCount != 1 {
		t.Fatalf("FeedAuditStats got %+v err=%v", stats, err)
	}

	if _, err := st.UpsertWatch(ctx, NewsWatch{Name: "ai-beat", Query: "Anthropic", Days: 7}); err != nil {
		t.Fatalf("UpsertWatch: %v", err)
	}
	newFirst, err := st.FilterAndMarkWatchSeen(ctx, "ai-beat", []string{"k1", "k2"}, true)
	if err != nil || len(newFirst) != 2 {
		t.Fatalf("first watch diff expected 2 new, got %v err=%v", newFirst, err)
	}
	newSecond, err := st.FilterAndMarkWatchSeen(ctx, "ai-beat", []string{"k1", "k2", "k3"}, true)
	if err != nil || len(newSecond) != 1 || !newSecond["k3"] {
		t.Fatalf("second watch diff expected only k3, got %v err=%v", newSecond, err)
	}
}

func TestSharedArticleFeedMemberships(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "shared.db")
	st, err := OpenWithContext(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenWithContext: %v", err)
	}
	defer st.Close()

	feedA := NewsFeed{ID: "feed-home", Name: "Pub Home", URL: "https://pub.example/home.xml", Pack: "tech-ai", Enabled: true}
	feedB := NewsFeed{ID: "feed-biz", Name: "Pub Biz", URL: "https://pub.example/biz.xml", Pack: "business-markets", Enabled: true}
	if err := st.UpsertFeed(ctx, feedA); err != nil {
		t.Fatalf("UpsertFeed A: %v", err)
	}
	if err := st.UpsertFeed(ctx, feedB); err != nil {
		t.Fatalf("UpsertFeed B: %v", err)
	}

	now := time.Now().UTC()
	base := NewsArticle{
		ID:              "shared-art-1",
		Title:           "Shared Cloud AI Announcement",
		CleanTitle:      "Shared Cloud AI Announcement",
		URL:             "https://pub.example/2026/shared-cloud-ai",
		CanonicalURL:    "https://pub.example/2026/shared-cloud-ai",
		Publisher:       "Pub",
		PublisherDomain: "pub.example",
		Source:          "rss-pack",
		PublishedAt:     now.Format(time.RFC3339),
		PublishedDate:   now.Format("2006-01-02"),
		Summary:         "Shared article appearing in two subscribed feeds.",
	}
	a1 := base
	a1.FeedID = feedA.ID
	a1.Pack = feedA.Pack
	a2 := base
	a2.FeedID = feedB.ID
	a2.Pack = feedB.Pack

	if _, err := st.UpsertNewsArticles(ctx, []NewsArticle{a1}); err != nil {
		t.Fatalf("UpsertNewsArticles A: %v", err)
	}
	if _, err := st.UpsertNewsArticles(ctx, []NewsArticle{a2}); err != nil {
		t.Fatalf("UpsertNewsArticles B: %v", err)
	}

	// Both packs must find the shared article in Search, List, and Count.
	for _, pack := range []string{"tech-ai", "business-markets"} {
		hits, err := st.SearchNewsArticles(ctx, "Shared Cloud", pack, "", 7, 10)
		if err != nil || len(hits) != 1 {
			t.Fatalf("SearchNewsArticles pack=%q got %d err=%v", pack, len(hits), err)
		}
		listed, err := st.ListNewsArticles(ctx, pack, false, 24, 10)
		if err != nil || len(listed) != 1 {
			t.Fatalf("ListNewsArticles pack=%q got %d err=%v", pack, len(listed), err)
		}
		total, _, err := st.CountNewsArticles(ctx, pack)
		if err != nil || total != 1 {
			t.Fatalf("CountNewsArticles pack=%q got %d err=%v", pack, total, err)
		}
	}

	// Audit stats must credit BOTH feeds.
	stats, err := st.FeedAuditStats(ctx, "")
	if err != nil || len(stats) != 2 {
		t.Fatalf("FeedAuditStats got %d err=%v", len(stats), err)
	}
	for _, s := range stats {
		if s.ArticleCount != 1 {
			t.Fatalf("feed %q expected ArticleCount=1, got %d", s.Feed.ID, s.ArticleCount)
		}
	}

	// Memberships must report both feed IDs for overlap detection.
	memberships, err := st.ListArticleMemberships(ctx, []string{"shared-art-1"})
	if err != nil || len(memberships["shared-art-1"]) != 2 {
		t.Fatalf("expected 2 feed memberships, got %+v err=%v", memberships["shared-art-1"], err)
	}
}

func TestListUnseenNewsArticlesForWatchPagination(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "watch_page.db")
	st, err := OpenWithContext(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenWithContext: %v", err)
	}
	defer st.Close()

	if _, err := st.UpsertWatch(ctx, NewsWatch{Name: "pack-beat", Pack: "tech-ai", Days: 7}); err != nil {
		t.Fatalf("UpsertWatch: %v", err)
	}

	baseTime := time.Now().UTC().Add(-2 * time.Hour)
	items := make([]NewsArticle, 0, 60)
	for i := 0; i < 60; i++ {
		ts := baseTime.Add(time.Duration(i) * time.Minute)
		items = append(items, NewsArticle{
			ID:              fmt.Sprintf("art-%02d", i),
			Title:           fmt.Sprintf("Story %02d", i),
			CleanTitle:      fmt.Sprintf("Story %02d", i),
			URL:             fmt.Sprintf("https://pub.example/%02d", i),
			CanonicalURL:    fmt.Sprintf("https://pub.example/%02d", i),
			Publisher:       "Pub",
			PublisherDomain: "pub.example",
			FeedID:          "feed-1",
			Pack:            "tech-ai",
			PublishedAt:     ts.Format(time.RFC3339),
			PublishedDate:   ts.Format("2006-01-02"),
		})
	}
	if _, err := st.UpsertNewsArticles(ctx, items); err != nil {
		t.Fatalf("UpsertNewsArticles: %v", err)
	}

	// Run 1: returns 50 newest unseen articles.
	batch1, err := st.ListUnseenNewsArticlesForWatch(ctx, "pack-beat", "tech-ai", 7*24, 50)
	if err != nil || len(batch1) != 50 {
		t.Fatalf("batch1 expected 50, got %d err=%v", len(batch1), err)
	}
	keys1 := make([]string, 0, len(batch1))
	for _, a := range batch1 {
		keys1 = append(keys1, a.ID)
	}
	if _, err := st.FilterAndMarkWatchSeen(ctx, "pack-beat", keys1, true); err != nil {
		t.Fatalf("mark batch1: %v", err)
	}

	// Run 2: excludes watch_seen BEFORE LIMIT and returns the remaining 10 older unseen articles.
	batch2, err := st.ListUnseenNewsArticlesForWatch(ctx, "pack-beat", "tech-ai", 7*24, 50)
	if err != nil || len(batch2) != 10 {
		t.Fatalf("batch2 expected 10 remaining unseen, got %d err=%v", len(batch2), err)
	}
	keys2 := make([]string, 0, len(batch2))
	for _, a := range batch2 {
		keys2 = append(keys2, a.ID)
	}
	if _, err := st.FilterAndMarkWatchSeen(ctx, "pack-beat", keys2, true); err != nil {
		t.Fatalf("mark batch2: %v", err)
	}

	// Run 3: 0 remaining.
	batch3, err := st.ListUnseenNewsArticlesForWatch(ctx, "pack-beat", "tech-ai", 7*24, 50)
	if err != nil || len(batch3) != 0 {
		t.Fatalf("batch3 expected 0, got %d err=%v", len(batch3), err)
	}
}

func TestConcurrentWatchClaimNoDuplicates(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "concurrent_watch.db")
	st1, err := OpenWithContext(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenWithContext st1: %v", err)
	}
	defer st1.Close()
	st2, err := OpenWithContext(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenWithContext st2: %v", err)
	}
	defer st2.Close()

	if _, err := st1.UpsertWatch(ctx, NewsWatch{Name: "race-beat", Pack: "tech-ai", Days: 7}); err != nil {
		t.Fatalf("UpsertWatch: %v", err)
	}
	keys := make([]string, 0, 40)
	for i := 0; i < 40; i++ {
		keys = append(keys, fmt.Sprintf("k-%02d", i))
	}

	var wg sync.WaitGroup
	var c1, c2 map[string]bool
	var e1, e2 error
	wg.Add(2)
	go func() {
		defer wg.Done()
		c1, e1 = st1.FilterAndMarkWatchSeen(ctx, "race-beat", keys, true)
	}()
	go func() {
		defer wg.Done()
		c2, e2 = st2.FilterAndMarkWatchSeen(ctx, "race-beat", keys, true)
	}()
	wg.Wait()
	if e1 != nil || e2 != nil {
		t.Fatalf("concurrent claims failed: e1=%v e2=%v", e1, e2)
	}
	for k := range c1 {
		if c2[k] {
			t.Fatalf("duplicate claim across overlapping watch handles for key %q", k)
		}
	}
	if len(c1)+len(c2) != len(keys) {
		t.Fatalf("expected union of %d keys, got %d + %d", len(keys), len(c1), len(c2))
	}
}
