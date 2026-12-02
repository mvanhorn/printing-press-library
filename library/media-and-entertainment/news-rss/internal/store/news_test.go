// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"path/filepath"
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
