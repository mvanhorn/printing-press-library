// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// NewsFeed represents a subscribed RSS/Atom feed stored in SQLite.
type NewsFeed struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	URL          string `json:"url"`
	Pack         string `json:"pack"`
	Category     string `json:"category,omitempty"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	LastSyncedAt string `json:"last_synced_at,omitempty"`
	LastStatus   int    `json:"last_status"`
	LastError    string `json:"last_error,omitempty"`
	ErrorStreak  int    `json:"error_streak"`
	ItemCount    int    `json:"item_count"`
	Enabled      bool   `json:"enabled"`
	UserAgent    string `json:"user_agent,omitempty"`
	CreatedAt    string `json:"created_at,omitempty"`
}

// NewsArticle represents a stored article in SQLite.
type NewsArticle struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	CleanTitle      string `json:"clean_title"`
	URL             string `json:"url"`
	CanonicalURL    string `json:"canonical_url,omitempty"`
	Publisher       string `json:"publisher"`
	PublisherDomain string `json:"publisher_domain"`
	Source          string `json:"source"`
	FeedID          string `json:"feed_id,omitempty"`
	Pack            string `json:"pack,omitempty"`
	Topic           string `json:"topic,omitempty"`
	PublishedAt     string `json:"published_at"`
	PublishedDate   string `json:"published_date"`
	Summary         string `json:"summary,omitempty"`
	Content         string `json:"content,omitempty"`
	ClusterCount    int    `json:"cluster_count"`
	ClusterOutlets  string `json:"cluster_outlets,omitempty"`
	IsRead          bool   `json:"is_read"`
	FetchedAt       string `json:"fetched_at"`
}

// NewsCluster represents a stored Google News multi-outlet story cluster.
type NewsCluster struct {
	ID            string `json:"id"`
	Headline      string `json:"headline"`
	CleanHeadline string `json:"clean_headline"`
	Topic         string `json:"topic"`
	OutletCount   int    `json:"outlet_count"`
	OutletsJSON   string `json:"outlets_json"`
	LeadURL       string `json:"lead_url"`
	PublishedAt   string `json:"published_at"`
	FetchedAt     string `json:"fetched_at"`
}

// NewsWatch represents a saved beat watchlist in SQLite.
type NewsWatch struct {
	Name      string `json:"name"`
	Query     string `json:"query,omitempty"`
	Site      string `json:"site,omitempty"`
	Pack      string `json:"pack,omitempty"`
	Days      int    `json:"days"`
	CreatedAt string `json:"created_at"`
	LastRunAt string `json:"last_run_at,omitempty"`
}

// FeedAuditStat holds joined feed + article metrics for the audit command.
type FeedAuditStat struct {
	Feed            NewsFeed `json:"feed"`
	ArticleCount    int      `json:"article_count"`
	UnreadCount     int      `json:"unread_count"`
	Recent7dCount   int      `json:"recent_7d_count"`
	LatestPublished string   `json:"latest_published,omitempty"`
}

// ArticleFeedMembership records one feed/pack membership for a stored article.
type ArticleFeedMembership struct {
	ArticleID string
	FeedID    string
	Pack      string
}

// UpsertFeed inserts or updates a feed subscription while preserving conditional-GET headers
// and returns the persisted NewsFeed record.
func (s *Store) UpsertFeed(ctx context.Context, f NewsFeed) error {
	_, err := s.UpsertFeedReturning(ctx, f)
	return err
}

// UpsertFeedReturning inserts or updates a feed subscription and returns the stored row.
func (s *Store) UpsertFeedReturning(ctx context.Context, f NewsFeed) (NewsFeed, error) {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	now := time.Now().UTC().Format(time.RFC3339)
	if f.CreatedAt == "" {
		f.CreatedAt = now
	}
	if f.Pack == "" {
		f.Pack = "custom"
	}
	enabled := 0
	if f.Enabled {
		enabled = 1
	}
	// If an existing feed matches the same ID with a different URL casing, update by ID first to avoid PK collision.
	var existingURL string
	if err := s.db.QueryRowContext(ctx, `SELECT url FROM feeds WHERE id = ?`, f.ID).Scan(&existingURL); err == nil && existingURL != f.URL {
		if _, uerr := s.db.ExecContext(ctx, `
			UPDATE feeds SET
				name = ?,
				url = ?,
				pack = ?,
				category = COALESCE(NULLIF(?, ''), category),
				enabled = ?,
				user_agent = COALESCE(NULLIF(?, ''), user_agent)
			WHERE id = ?
		`, f.Name, f.URL, f.Pack, f.Category, enabled, f.UserAgent, f.ID); uerr != nil {
			return NewsFeed{}, uerr
		}
	} else {
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO feeds (id, name, url, pack, category, etag, last_modified, last_synced_at, last_status, last_error, error_streak, item_count, enabled, user_agent, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(url) DO UPDATE SET
				name = excluded.name,
				pack = excluded.pack,
				category = COALESCE(NULLIF(excluded.category, ''), feeds.category),
				enabled = excluded.enabled,
				user_agent = COALESCE(NULLIF(excluded.user_agent, ''), feeds.user_agent)
		`, f.ID, f.Name, f.URL, f.Pack, f.Category, f.ETag, f.LastModified, f.LastSyncedAt, f.LastStatus, f.LastError, f.ErrorStreak, f.ItemCount, enabled, f.UserAgent, f.CreatedAt)
		if err != nil {
			return NewsFeed{}, err
		}
	}
	var out NewsFeed
	var en int
	err := s.db.QueryRowContext(ctx, `SELECT id, name, url, pack, category, etag, last_modified, last_synced_at, last_status, last_error, error_streak, item_count, enabled, user_agent, created_at FROM feeds WHERE url = ?`, f.URL).
		Scan(&out.ID, &out.Name, &out.URL, &out.Pack, &out.Category, &out.ETag, &out.LastModified, &out.LastSyncedAt, &out.LastStatus, &out.LastError, &out.ErrorStreak, &out.ItemCount, &en, &out.UserAgent, &out.CreatedAt)
	if err != nil {
		return f, nil
	}
	out.Enabled = en != 0
	return out, nil
}

// UpdateFeedSyncState updates sync metadata after fetching a feed.
func (s *Store) UpdateFeedSyncState(ctx context.Context, feedID string, status int, etag, lastMod, errMsg string, itemCount int) error {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	now := time.Now().UTC().Format(time.RFC3339)
	if errMsg != "" || status >= 400 || status == 0 {
		_, err := s.db.ExecContext(ctx, `
			UPDATE feeds SET
				last_synced_at = ?,
				last_status = ?,
				last_error = ?,
				error_streak = error_streak + 1
			WHERE id = ?
		`, now, status, errMsg, feedID)
		return err
	}
	if status == 304 {
		_, err := s.db.ExecContext(ctx, `
			UPDATE feeds SET
				last_synced_at = ?,
				last_status = 304,
				last_error = '',
				error_streak = 0
			WHERE id = ?
		`, now, feedID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE feeds SET
			last_synced_at = ?,
			last_status = ?,
			etag = CASE WHEN ? != '' THEN ? ELSE etag END,
			last_modified = CASE WHEN ? != '' THEN ? ELSE last_modified END,
			last_error = '',
			error_streak = 0,
			item_count = ?
		WHERE id = ?
	`, now, status, etag, etag, lastMod, lastMod, itemCount, feedID)
	return err
}

// ListFeeds returns stored feeds, optionally filtered by pack and enabled flag.
func (s *Store) ListFeeds(ctx context.Context, pack string, onlyEnabled bool) ([]NewsFeed, error) {
	var conds []string
	var args []any
	if pack != "" {
		conds = append(conds, "pack = ?")
		args = append(args, pack)
	}
	if onlyEnabled {
		conds = append(conds, "enabled = 1")
	}
	q := `SELECT id, name, url, pack, category, etag, last_modified, last_synced_at, last_status, last_error, error_streak, item_count, enabled, user_agent, created_at FROM feeds`
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	q += " ORDER BY pack ASC, name ASC"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]NewsFeed, 0)
	for rows.Next() {
		var f NewsFeed
		var enabled int
		if err := rows.Scan(&f.ID, &f.Name, &f.URL, &f.Pack, &f.Category, &f.ETag, &f.LastModified, &f.LastSyncedAt, &f.LastStatus, &f.LastError, &f.ErrorStreak, &f.ItemCount, &enabled, &f.UserAgent, &f.CreatedAt); err != nil {
			return nil, err
		}
		f.Enabled = enabled != 0
		out = append(out, f)
	}
	return out, rows.Err()
}

// RemoveFeed deletes a feed by ID or exact URL along with its article_feeds memberships.
func (s *Store) RemoveFeed(ctx context.Context, idOrURL string) (int64, error) {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM article_feeds WHERE feed_id IN (SELECT id FROM feeds WHERE id = ? OR url = ?)`, idOrURL, idOrURL); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM feeds WHERE id = ? OR url = ?`, idOrURL, idOrURL)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// SetPackEnabled enables or disables all feeds in a pack.
func (s *Store) SetPackEnabled(ctx context.Context, pack string, enabled bool) (int64, error) {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	v := 0
	if enabled {
		v = 1
	}
	res, err := s.db.ExecContext(ctx, `UPDATE feeds SET enabled = ? WHERE pack = ?`, v, pack)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// UpsertNewsArticles inserts or updates articles and keeps articles_fts synchronized in one transaction.
func (s *Store) UpsertNewsArticles(ctx context.Context, items []NewsArticle) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	s.lockForWrite()
	defer s.unlockAfterWrite()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	stmtUpsert, err := tx.PrepareContext(ctx, `
		INSERT INTO articles (
			id, title, clean_title, url, canonical_url, publisher, publisher_domain,
			source, feed_id, pack, topic, published_at, published_date, summary,
			content, cluster_count, cluster_outlets, is_read, fetched_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			clean_title = excluded.clean_title,
			canonical_url = COALESCE(NULLIF(excluded.canonical_url, ''), articles.canonical_url),
			summary = CASE WHEN length(excluded.summary) > length(articles.summary) THEN excluded.summary ELSE articles.summary END,
			content = CASE WHEN length(excluded.content) > length(articles.content) THEN excluded.content ELSE articles.content END,
			cluster_count = CASE WHEN excluded.cluster_count > articles.cluster_count THEN excluded.cluster_count ELSE articles.cluster_count END,
			cluster_outlets = CASE WHEN length(excluded.cluster_outlets) > length(articles.cluster_outlets) THEN excluded.cluster_outlets ELSE articles.cluster_outlets END,
			fetched_at = excluded.fetched_at
	`)
	if err != nil {
		return 0, err
	}
	defer stmtUpsert.Close()

	stmtMembership, err := tx.PrepareContext(ctx, `
		INSERT INTO article_feeds (article_id, feed_id, pack, fetched_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(article_id, feed_id) DO UPDATE SET
			pack = COALESCE(NULLIF(excluded.pack, ''), article_feeds.pack),
			fetched_at = excluded.fetched_at
	`)
	if err != nil {
		return 0, err
	}
	defer stmtMembership.Close()

	stmtDelFTS, err := tx.PrepareContext(ctx, `DELETE FROM articles_fts WHERE article_id = ?`)
	if err != nil {
		return 0, err
	}
	defer stmtDelFTS.Close()

	stmtInsFTS, err := tx.PrepareContext(ctx, `
		INSERT INTO articles_fts (article_id, clean_title, summary, content, publisher, pack)
		SELECT a.id, a.clean_title, a.summary, a.content, a.publisher,
		       COALESCE(
		           NULLIF((SELECT group_concat(DISTINCT af.pack) FROM article_feeds af WHERE af.article_id = a.id AND af.pack != ''), ''),
		           a.pack
		       )
		FROM articles a WHERE a.id = ?
	`)
	if err != nil {
		return 0, err
	}
	defer stmtInsFTS.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	count := 0
	for _, a := range items {
		if a.ID == "" {
			continue
		}
		if a.FetchedAt == "" {
			a.FetchedAt = now
		}
		if a.ClusterCount < 1 {
			a.ClusterCount = 1
		}
		if a.ClusterOutlets == "" {
			a.ClusterOutlets = "[]"
		}
		isRead := 0
		if a.IsRead {
			isRead = 1
		}
		if _, err := stmtUpsert.ExecContext(ctx,
			a.ID, a.Title, a.CleanTitle, a.URL, a.CanonicalURL, a.Publisher, a.PublisherDomain,
			a.Source, a.FeedID, a.Pack, a.Topic, a.PublishedAt, a.PublishedDate, a.Summary,
			a.Content, a.ClusterCount, a.ClusterOutlets, isRead, a.FetchedAt,
		); err != nil {
			return 0, err
		}
		if a.FeedID != "" {
			if _, err := stmtMembership.ExecContext(ctx, a.ID, a.FeedID, a.Pack, a.FetchedAt); err != nil {
				return 0, err
			}
		}
		if _, err := stmtDelFTS.ExecContext(ctx, a.ID); err != nil {
			return 0, err
		}
		if _, err := stmtInsFTS.ExecContext(ctx, a.ID); err != nil {
			return 0, err
		}
		count++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

// SearchNewsArticles queries articles_fts joined with articles, applying optional pack, domain, and recency filters.
func (s *Store) SearchNewsArticles(ctx context.Context, query, pack, domain string, days, limit int) ([]NewsArticle, error) {
	if limit <= 0 {
		limit = 20
	}
	ftsQuery := sanitizeFTSQuery(query)
	if ftsQuery == "" {
		return make([]NewsArticle, 0), nil
	}
	conds := []string{"articles_fts MATCH ?"}
	args := []any{ftsQuery}
	if pack != "" {
		conds = append(conds, "(a.pack = ? OR EXISTS (SELECT 1 FROM article_feeds af WHERE af.article_id = a.id AND af.pack = ?))")
		args = append(args, pack, pack)
	}
	if domain != "" {
		conds = append(conds, `(a.publisher_domain = ? OR a.publisher_domain LIKE ? ESCAPE '\')`)
		d := strings.ToLower(strings.TrimPrefix(domain, "www."))
		args = append(args, d, "%."+escapeLike(d))
	}
	if days > 0 {
		cutoff := time.Now().UTC().AddDate(0, 0, -days).Format("2006-01-02")
		conds = append(conds, "a.published_date >= ?")
		args = append(args, cutoff)
	}
	args = append(args, limit)
	q := fmt.Sprintf(`
		SELECT a.id, a.title, a.clean_title, a.url, a.canonical_url, a.publisher, a.publisher_domain,
		       a.source, a.feed_id, a.pack, a.topic, a.published_at, a.published_date, a.summary,
		       a.content, a.cluster_count, a.cluster_outlets, a.is_read, a.fetched_at
		FROM articles_fts
		JOIN articles a ON a.id = articles_fts.article_id
		WHERE %s
		ORDER BY bm25(articles_fts), a.published_at DESC
		LIMIT ?
	`, strings.Join(conds, " AND "))

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNewsArticles(rows)
}

// ListNewsArticles returns stored articles filtered by pack, unread-only, and recency hours.
func (s *Store) ListNewsArticles(ctx context.Context, pack string, unreadOnly bool, sinceHours int, limit int) ([]NewsArticle, error) {
	if limit <= 0 {
		limit = 50
	}
	var conds []string
	var args []any
	if pack != "" {
		conds = append(conds, "(pack = ? OR EXISTS (SELECT 1 FROM article_feeds af WHERE af.article_id = articles.id AND af.pack = ?))")
		args = append(args, pack, pack)
	}
	if unreadOnly {
		conds = append(conds, "is_read = 0")
	}
	if sinceHours > 0 {
		cutoff := time.Now().UTC().Add(-time.Duration(sinceHours) * time.Hour).Format(time.RFC3339)
		conds = append(conds, "(published_at >= ? OR (published_at = '' AND fetched_at >= ?))")
		args = append(args, cutoff, cutoff)
	}
	q := `SELECT id, title, clean_title, url, canonical_url, publisher, publisher_domain,
	             source, feed_id, pack, topic, published_at, published_date, summary,
	             content, cluster_count, cluster_outlets, is_read, fetched_at
	      FROM articles`
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	q += " ORDER BY published_at DESC, fetched_at DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNewsArticles(rows)
}

// ListUnseenNewsArticlesForWatch returns stored articles not yet recorded in watch_seen for watchName,
// applying optional pack membership and recency filters BEFORE the row limit so older unseen items are never skipped.
func (s *Store) ListUnseenNewsArticlesForWatch(ctx context.Context, watchName, pack string, sinceHours, limit int) ([]NewsArticle, error) {
	if limit <= 0 {
		limit = 50
	}
	conds := []string{
		"NOT EXISTS (SELECT 1 FROM watch_seen ws WHERE ws.watch_name = ? AND ws.article_key = articles.id)",
	}
	args := []any{watchName}
	if pack != "" {
		conds = append(conds, "(pack = ? OR EXISTS (SELECT 1 FROM article_feeds af WHERE af.article_id = articles.id AND af.pack = ?))")
		args = append(args, pack, pack)
	}
	if sinceHours > 0 {
		cutoff := time.Now().UTC().Add(-time.Duration(sinceHours) * time.Hour).Format(time.RFC3339)
		conds = append(conds, "(published_at >= ? OR (published_at = '' AND fetched_at >= ?))")
		args = append(args, cutoff, cutoff)
	}
	q := `SELECT id, title, clean_title, url, canonical_url, publisher, publisher_domain,
	             source, feed_id, pack, topic, published_at, published_date, summary,
	             content, cluster_count, cluster_outlets, is_read, fetched_at
	      FROM articles WHERE ` + strings.Join(conds, " AND ") + ` ORDER BY published_at DESC, fetched_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNewsArticles(rows)
}

// ListArticleMemberships returns all recorded (feed_id, pack) memberships for the given article IDs.
func (s *Store) ListArticleMemberships(ctx context.Context, articleIDs []string) (map[string][]ArticleFeedMembership, error) {
	out := make(map[string][]ArticleFeedMembership, len(articleIDs))
	if len(articleIDs) == 0 {
		return out, nil
	}
	const chunkSize = 400
	for start := 0; start < len(articleIDs); start += chunkSize {
		end := start + chunkSize
		if end > len(articleIDs) {
			end = len(articleIDs)
		}
		chunk := articleIDs[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}
		q := `SELECT article_id, feed_id, pack FROM article_feeds WHERE article_id IN (` + strings.Join(placeholders, ",") + `) ORDER BY article_id, feed_id`
		rows, err := s.db.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var m ArticleFeedMembership
			if err := rows.Scan(&m.ArticleID, &m.FeedID, &m.Pack); err != nil {
				rows.Close()
				return nil, err
			}
			out[m.ArticleID] = append(out[m.ArticleID], m)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

// GetNewsArticle fetches one article by ID (or the newest article when id is "latest").
func (s *Store) GetNewsArticle(ctx context.Context, id string) (*NewsArticle, error) {
	var q string
	var args []any
	if strings.EqualFold(strings.TrimSpace(id), "latest") {
		q = `SELECT id, title, clean_title, url, canonical_url, publisher, publisher_domain,
		            source, feed_id, pack, topic, published_at, published_date, summary,
		            content, cluster_count, cluster_outlets, is_read, fetched_at
		     FROM articles
		     ORDER BY CASE WHEN length(content) > 0 THEN 0 ELSE 1 END, published_at DESC, fetched_at DESC
		     LIMIT 1`
	} else {
		q = `SELECT id, title, clean_title, url, canonical_url, publisher, publisher_domain,
		            source, feed_id, pack, topic, published_at, published_date, summary,
		            content, cluster_count, cluster_outlets, is_read, fetched_at
		     FROM articles WHERE id = ? OR id LIKE ? ESCAPE '\' LIMIT 1`
		args = []any{id, escapeLike(id) + "%"}
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, err := scanNewsArticles(rows)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil
	}
	return &items[0], nil
}

// SetArticleRead marks one article (or all matching pack articles when id == "") read or unread.
func (s *Store) SetArticleRead(ctx context.Context, id, pack string, read bool) (int64, error) {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	v := 0
	if read {
		v = 1
	}
	if id != "" {
		res, err := s.db.ExecContext(ctx, `UPDATE articles SET is_read = ? WHERE id = ? OR id LIKE ? ESCAPE '\'`, v, id, escapeLike(id)+"%")
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	}
	if pack != "" {
		res, err := s.db.ExecContext(ctx, `UPDATE articles SET is_read = ? WHERE (pack = ? OR EXISTS (SELECT 1 FROM article_feeds af WHERE af.article_id = articles.id AND af.pack = ?))`, v, pack, pack)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	}
	res, err := s.db.ExecContext(ctx, `UPDATE articles SET is_read = ?`, v)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CountNewsArticles returns total and unread counts, optionally filtered by pack.
func (s *Store) CountNewsArticles(ctx context.Context, pack string) (total int, unread int, err error) {
	q := `SELECT COUNT(*), COALESCE(SUM(CASE WHEN is_read = 0 THEN 1 ELSE 0 END), 0) FROM articles`
	var args []any
	if pack != "" {
		q += " WHERE (pack = ? OR EXISTS (SELECT 1 FROM article_feeds af WHERE af.article_id = articles.id AND af.pack = ?))"
		args = append(args, pack, pack)
	}
	err = s.db.QueryRowContext(ctx, q, args...).Scan(&total, &unread)
	return total, unread, err
}

// UpsertNewsClusters stores multi-outlet story clusters.
func (s *Store) UpsertNewsClusters(ctx context.Context, items []NewsCluster) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	s.lockForWrite()
	defer s.unlockAfterWrite()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO clusters (id, headline, clean_headline, topic, outlet_count, outlets_json, lead_url, published_at, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			outlet_count = CASE WHEN excluded.outlet_count > clusters.outlet_count THEN excluded.outlet_count ELSE clusters.outlet_count END,
			outlets_json = CASE WHEN length(excluded.outlets_json) > length(clusters.outlets_json) THEN excluded.outlets_json ELSE clusters.outlets_json END,
			fetched_at = excluded.fetched_at
	`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	now := time.Now().UTC().Format(time.RFC3339)
	count := 0
	for _, c := range items {
		if c.ID == "" {
			continue
		}
		if c.FetchedAt == "" {
			c.FetchedAt = now
		}
		if c.OutletsJSON == "" {
			c.OutletsJSON = "[]"
		}
		if _, err := stmt.ExecContext(ctx, c.ID, c.Headline, c.CleanHeadline, c.Topic, c.OutletCount, c.OutletsJSON, c.LeadURL, c.PublishedAt, c.FetchedAt); err != nil {
			return 0, err
		}
		count++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

// ListNewsClusters returns stored clusters fetched within sinceHours.
func (s *Store) ListNewsClusters(ctx context.Context, sinceHours, limit int) ([]NewsCluster, error) {
	if limit <= 0 {
		limit = 100
	}
	var conds []string
	var args []any
	if sinceHours > 0 {
		cutoff := time.Now().UTC().Add(-time.Duration(sinceHours) * time.Hour).Format(time.RFC3339)
		conds = append(conds, "(published_at >= ? OR (published_at = '' AND fetched_at >= ?))")
		args = append(args, cutoff, cutoff)
	}
	q := `SELECT id, headline, clean_headline, topic, outlet_count, outlets_json, lead_url, published_at, fetched_at FROM clusters`
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	q += " ORDER BY outlet_count DESC, fetched_at DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]NewsCluster, 0)
	for rows.Next() {
		var c NewsCluster
		if err := rows.Scan(&c.ID, &c.Headline, &c.CleanHeadline, &c.Topic, &c.OutletCount, &c.OutletsJSON, &c.LeadURL, &c.PublishedAt, &c.FetchedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// FeedAuditStats computes per-feed article counts, unread counts, 7-day cadence, and latest published timestamp using drain-first queries.
func (s *Store) FeedAuditStats(ctx context.Context, pack string) ([]FeedAuditStat, error) {
	feeds, err := s.ListFeeds(ctx, pack, false)
	if err != nil {
		return nil, err
	}
	cutoff7d := time.Now().UTC().AddDate(0, 0, -7).Format(time.RFC3339)
	rows, err := s.db.QueryContext(ctx, `
		SELECT af.feed_id,
		       COUNT(*),
		       COALESCE(SUM(CASE WHEN a.is_read = 0 THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN a.published_at >= ? THEN 1 ELSE 0 END), 0),
		       COALESCE(MAX(a.published_at), '')
		FROM article_feeds af
		JOIN articles a ON a.id = af.article_id
		GROUP BY af.feed_id
	`, cutoff7d)
	if err != nil {
		return nil, err
	}
	type agg struct {
		total, unread, recent7d int
		latest                  string
	}
	byFeed := make(map[string]agg)
	for rows.Next() {
		var feedID string
		var a agg
		if err := rows.Scan(&feedID, &a.total, &a.unread, &a.recent7d, &a.latest); err != nil {
			rows.Close()
			return nil, err
		}
		byFeed[feedID] = a
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	out := make([]FeedAuditStat, 0, len(feeds))
	for _, f := range feeds {
		a := byFeed[f.ID]
		out = append(out, FeedAuditStat{
			Feed:            f,
			ArticleCount:    a.total,
			UnreadCount:     a.unread,
			Recent7dCount:   a.recent7d,
			LatestPublished: a.latest,
		})
	}
	return out, nil
}

// UpsertWatch saves or updates a beat watchlist and returns the normalized persisted record.
func (s *Store) UpsertWatch(ctx context.Context, w NewsWatch) (NewsWatch, error) {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	if w.CreatedAt == "" {
		w.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if w.Days <= 0 {
		w.Days = 7
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO watches (name, query, site, pack, days, created_at, last_run_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET
			query = excluded.query,
			site = excluded.site,
			pack = excluded.pack,
			days = excluded.days
	`, w.Name, w.Query, w.Site, w.Pack, w.Days, w.CreatedAt, w.LastRunAt)
	if err != nil {
		return NewsWatch{}, err
	}
	var persisted NewsWatch
	err = s.db.QueryRowContext(ctx, `SELECT name, query, site, pack, days, created_at, last_run_at FROM watches WHERE name = ?`, w.Name).
		Scan(&persisted.Name, &persisted.Query, &persisted.Site, &persisted.Pack, &persisted.Days, &persisted.CreatedAt, &persisted.LastRunAt)
	if err != nil {
		return w, nil
	}
	return persisted, nil
}

// ListWatches returns all saved beat watchlists.
func (s *Store) ListWatches(ctx context.Context) ([]NewsWatch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, query, site, pack, days, created_at, last_run_at FROM watches ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]NewsWatch, 0)
	for rows.Next() {
		var w NewsWatch
		if err := rows.Scan(&w.Name, &w.Query, &w.Site, &w.Pack, &w.Days, &w.CreatedAt, &w.LastRunAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// RemoveWatch deletes a beat watchlist and its seen history.
func (s *Store) RemoveWatch(ctx context.Context, name string) (int64, error) {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM watch_seen WHERE watch_name = ?`, name); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM watches WHERE name = ?`, name)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// FilterAndMarkWatchSeen returns the subset of keys not yet seen for watchName.
// When markSeen is true, keys are atomically claimed inside a single write transaction using
// INSERT OR IGNORE and only keys actually inserted by this transaction are returned, preventing
// concurrent watch runs from delivering duplicate stories.
func (s *Store) FilterAndMarkWatchSeen(ctx context.Context, watchName string, keys []string, markSeen bool) (map[string]bool, error) {
	if !markSeen {
		seen := make(map[string]bool)
		rows, err := s.db.QueryContext(ctx, `SELECT article_key FROM watch_seen WHERE watch_name = ?`, watchName)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				rows.Close()
				return nil, err
			}
			seen[k] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()

		newKeys := make(map[string]bool)
		for _, k := range keys {
			if k != "" && !seen[k] {
				newKeys[k] = true
			}
		}
		return newKeys, nil
	}

	claimedByWatch, err := s.ClaimWatchSeenBatch(ctx, map[string][]string{watchName: keys})
	if err != nil {
		return nil, err
	}
	if err := s.TouchWatchesLastRun(ctx, []string{watchName}); err != nil {
		return nil, err
	}
	if claimed := claimedByWatch[watchName]; claimed != nil {
		return claimed, nil
	}
	return make(map[string]bool), nil
}

// ClaimWatchSeenBatch atomically claims unseen (watch_name, article_key) pairs inside one write transaction.
// Only keys newly inserted by this transaction (RowsAffected > 0) are returned so overlapping processes never
// deliver the same story twice. Call TouchWatchesLastRun after output/delivery succeeds, or ReleaseWatchSeenBatch on failure.
func (s *Store) ClaimWatchSeenBatch(ctx context.Context, watchKeys map[string][]string) (map[string]map[string]bool, error) {
	claimed := make(map[string]map[string]bool, len(watchKeys))
	if len(watchKeys) == 0 {
		return claimed, nil
	}
	names := make([]string, 0, len(watchKeys))
	for name := range watchKeys {
		names = append(names, name)
		claimed[name] = make(map[string]bool)
	}
	sort.Strings(names)

	s.lockForWrite()
	defer s.unlockAfterWrite()
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO watch_seen (watch_name, article_key, seen_at) VALUES (?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()

	for _, name := range names {
		seenInBatch := make(map[string]bool)
		for _, k := range watchKeys[name] {
			if k == "" || seenInBatch[k] {
				continue
			}
			seenInBatch[k] = true
			res, err := stmt.ExecContext(ctx, name, k, now)
			if err != nil {
				return nil, err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return nil, err
			}
			if n > 0 {
				claimed[name][k] = true
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return claimed, nil
}

// ReleaseWatchSeenBatch removes the exact (watch_name, article_key) rows previously claimed by this run,
// used to roll back seen state if writing or delivering results fails.
func (s *Store) ReleaseWatchSeenBatch(ctx context.Context, claimed map[string]map[string]bool) error {
	if len(claimed) == 0 {
		return nil
	}
	s.lockForWrite()
	defer s.unlockAfterWrite()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `DELETE FROM watch_seen WHERE watch_name = ? AND article_key = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for name, keys := range claimed {
		for k := range keys {
			if _, err := stmt.ExecContext(ctx, name, k); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// TouchWatchesLastRun updates watches.last_run_at for each named watch after output and delivery succeed.
func (s *Store) TouchWatchesLastRun(ctx context.Context, watchNames []string) error {
	if len(watchNames) == 0 {
		return nil
	}
	s.lockForWrite()
	defer s.unlockAfterWrite()
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `UPDATE watches SET last_run_at = ? WHERE name = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, name := range watchNames {
		if _, err := stmt.ExecContext(ctx, now, name); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LastFeedSyncTime returns the most recent feed sync timestamp or zero time if never synced.
func (s *Store) LastFeedSyncTime(ctx context.Context) (time.Time, error) {
	var raw sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT MAX(last_synced_at) FROM feeds WHERE last_synced_at != ''`).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, err
	}
	if !raw.Valid || raw.String == "" {
		return time.Time{}, nil
	}
	t, parseErr := time.Parse(time.RFC3339, raw.String)
	if parseErr != nil {
		return time.Time{}, nil
	}
	return t, nil
}

func scanNewsArticles(rows *sql.Rows) ([]NewsArticle, error) {
	out := make([]NewsArticle, 0)
	for rows.Next() {
		var a NewsArticle
		var isRead int
		if err := rows.Scan(
			&a.ID, &a.Title, &a.CleanTitle, &a.URL, &a.CanonicalURL, &a.Publisher, &a.PublisherDomain,
			&a.Source, &a.FeedID, &a.Pack, &a.Topic, &a.PublishedAt, &a.PublishedDate, &a.Summary,
			&a.Content, &a.ClusterCount, &a.ClusterOutlets, &isRead, &a.FetchedAt,
		); err != nil {
			return nil, err
		}
		a.IsRead = isRead != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func sanitizeFTSQuery(q string) string {
	fields := strings.Fields(q)
	if len(fields) == 0 {
		return ""
	}
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		cleaned := strings.ReplaceAll(f, `"`, "")
		cleaned = strings.TrimSpace(cleaned)
		if cleaned == "" {
			continue
		}
		parts = append(parts, `"`+cleaned+`"`)
	}
	return strings.Join(parts, " ")
}
