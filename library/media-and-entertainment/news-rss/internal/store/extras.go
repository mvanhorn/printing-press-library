// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"fmt"
)

// migrateExtras runs after the generated store migrations and before the
// schema-version stamp. It is the canonical place for news-rss auxiliary
// tables (feeds, articles, FTS5 index, clusters, watches, watch_seen).
func (s *Store) migrateExtras(ctx context.Context, conn *sql.Conn) error {
	migrations := []string{
		`CREATE TABLE IF NOT EXISTS feeds (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			url TEXT NOT NULL UNIQUE,
			pack TEXT NOT NULL DEFAULT 'custom',
			category TEXT NOT NULL DEFAULT '',
			etag TEXT NOT NULL DEFAULT '',
			last_modified TEXT NOT NULL DEFAULT '',
			last_synced_at TEXT NOT NULL DEFAULT '',
			last_status INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			error_streak INTEGER NOT NULL DEFAULT 0,
			item_count INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			user_agent TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_feeds_pack ON feeds(pack)`,
		`CREATE TABLE IF NOT EXISTS articles (
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL,
			clean_title TEXT NOT NULL,
			url TEXT NOT NULL,
			canonical_url TEXT NOT NULL DEFAULT '',
			publisher TEXT NOT NULL DEFAULT '',
			publisher_domain TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL DEFAULT '',
			feed_id TEXT NOT NULL DEFAULT '',
			pack TEXT NOT NULL DEFAULT '',
			topic TEXT NOT NULL DEFAULT '',
			published_at TEXT NOT NULL DEFAULT '',
			published_date TEXT NOT NULL DEFAULT '',
			summary TEXT NOT NULL DEFAULT '',
			content TEXT NOT NULL DEFAULT '',
			cluster_count INTEGER NOT NULL DEFAULT 1,
			cluster_outlets TEXT NOT NULL DEFAULT '[]',
			is_read INTEGER NOT NULL DEFAULT 0,
			fetched_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_articles_published_at ON articles(published_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_articles_pack ON articles(pack)`,
		`CREATE INDEX IF NOT EXISTS idx_articles_feed_id ON articles(feed_id)`,
		`CREATE INDEX IF NOT EXISTS idx_articles_domain ON articles(publisher_domain)`,
		`CREATE INDEX IF NOT EXISTS idx_articles_is_read ON articles(is_read)`,
		`CREATE TABLE IF NOT EXISTS article_feeds (
			article_id TEXT NOT NULL,
			feed_id TEXT NOT NULL,
			pack TEXT NOT NULL DEFAULT '',
			fetched_at TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (article_id, feed_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_article_feeds_feed_id ON article_feeds(feed_id)`,
		`CREATE INDEX IF NOT EXISTS idx_article_feeds_pack ON article_feeds(pack)`,
		`INSERT OR IGNORE INTO article_feeds (article_id, feed_id, pack, fetched_at)
		 SELECT id, feed_id, pack, fetched_at FROM articles WHERE feed_id != ''`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS articles_fts USING fts5(
			article_id UNINDEXED,
			clean_title,
			summary,
			content,
			publisher,
			pack
		)`,
		`CREATE TABLE IF NOT EXISTS clusters (
			id TEXT PRIMARY KEY,
			headline TEXT NOT NULL,
			clean_headline TEXT NOT NULL DEFAULT '',
			topic TEXT NOT NULL DEFAULT 'TOP',
			outlet_count INTEGER NOT NULL DEFAULT 1,
			outlets_json TEXT NOT NULL DEFAULT '[]',
			lead_url TEXT NOT NULL DEFAULT '',
			published_at TEXT NOT NULL DEFAULT '',
			fetched_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_clusters_topic ON clusters(topic)`,
		`CREATE INDEX IF NOT EXISTS idx_clusters_fetched ON clusters(fetched_at DESC)`,
		`CREATE TABLE IF NOT EXISTS watches (
			name TEXT PRIMARY KEY,
			query TEXT NOT NULL DEFAULT '',
			site TEXT NOT NULL DEFAULT '',
			pack TEXT NOT NULL DEFAULT '',
			days INTEGER NOT NULL DEFAULT 7,
			created_at TEXT NOT NULL DEFAULT '',
			last_run_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS watch_seen (
			watch_name TEXT NOT NULL,
			article_key TEXT NOT NULL,
			seen_at TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (watch_name, article_key)
		)`,
	}
	for _, m := range migrations {
		if _, err := conn.ExecContext(ctx, m); err != nil {
			return fmt.Errorf("extra migration failed: %w", err)
		}
	}
	return nil
}
