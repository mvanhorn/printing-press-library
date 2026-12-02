// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/source/rss"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newNewsCmd(flags))
		addNovelCommandIfAbsent(root, newTopCmd(flags))
		addNovelCommandIfAbsent(root, newGeoCmd(flags))
		addNovelCommandIfAbsent(root, newTopicsCmd(flags))
		addNovelCommandIfAbsent(root, newFeedsCmd(flags))
		addNovelCommandIfAbsent(root, newSyncCmd(flags))
		addNovelCommandIfAbsent(root, newSearchCmd(flags))
		addNovelCommandIfAbsent(root, newInboxCmd(flags))
	})
}

// newsClientFactory can be overridden in unit tests to inject an httptest-backed *rss.Client.
var newsClientFactory func(flags *rootFlags) *rss.Client

func newRSSClient(flags *rootFlags) *rss.Client {
	if newsClientFactory != nil {
		return newsClientFactory(flags)
	}
	rate := 4.0
	if flags != nil && flags.rateLimit > 0 {
		rate = flags.rateLimit
	}
	return rss.NewClient(rate)
}

func resolveNewsDBPath(dbFlag string) string {
	if strings.TrimSpace(dbFlag) != "" {
		return strings.TrimSpace(dbFlag)
	}
	return defaultDBPath("news-rss")
}

func isVerifyOffline() bool {
	return cliutil.IsVerifyEnv() && !cliutil.IsVerifyLiveHTTPEnv()
}

func seedCuratedFeedsIfEmpty(ctx context.Context, st *store.Store) (int, error) {
	existing, err := st.ListFeeds(ctx, "", false)
	if err != nil {
		return 0, err
	}
	if len(existing) > 0 {
		return 0, nil
	}
	curated := rss.CuratedFeeds()
	for _, f := range curated {
		if err := st.UpsertFeed(ctx, store.NewsFeed{
			ID:        f.ID,
			Name:      f.Name,
			URL:       f.URL,
			Pack:      f.Pack,
			Category:  f.Category,
			Enabled:   f.Enabled,
			UserAgent: f.UserAgent,
		}); err != nil {
			return 0, err
		}
	}
	return len(curated), nil
}

func hintNewsSyncState(ctx context.Context, cmd *cobra.Command, st *store.Store, maxAge time.Duration) {
	if st == nil || cmd == nil {
		return
	}
	lastSync, err := st.LastFeedSyncTime(ctx)
	if err != nil {
		return
	}
	if lastSync.IsZero() {
		fmt.Fprintf(cmd.ErrOrStderr(), "hint: local feed cache has not been synced yet; run: news-rss-pp-cli sync\n")
		return
	}
	if maxAge > 0 && time.Since(lastSync) > maxAge {
		fmt.Fprintf(cmd.ErrOrStderr(), "hint: local feed cache is %s old (last synced %s); refresh with: news-rss-pp-cli sync\n", time.Since(lastSync).Truncate(time.Minute), lastSync.Format(time.RFC3339))
	}
}

func classifyNewsError(cmd *cobra.Command, flags *rootFlags, err error) error {
	if err == nil {
		return nil
	}
	var rlErr *cliutil.RateLimitError
	if errors.As(err, &rlErr) {
		classified := rateLimitErr(err)
		writeAPIErrorEnvelope(cmd.OutOrStdout(), flags, classified, ExitCode(classified))
		return classified
	}
	return classifyAPIError(cmd.OutOrStdout(), err, flags)
}

// readRegularFileLimited safely opens a regular file without following symlinks or blocking on FIFOs.
func readRegularFileLimited(path string, maxBytes int64) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%q is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("file %q exceeds %d bytes limit", path, maxBytes)
	}
	return data, nil
}

// writeFileNoFollow0600 writes bytes to a regular file without following symlinks or blocking on FIFOs and enforces 0600 permissions.
func writeFileNoFollow0600(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	if !fi.Mode().IsRegular() {
		_ = f.Close()
		return fmt.Errorf("%q is not a regular file", path)
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Truncate(0); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func warnFetchFailures(cmd *cobra.Command, failures []rss.FetchFailure, total int) {
	if len(failures) == 0 || cmd == nil {
		return
	}
	ok := total - len(failures)
	if ok < 0 {
		ok = 0
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d fetches failed; results computed over the remaining %d source(s)\n", len(failures), total, ok)
}

func rssArticleToStore(a rss.Article) store.NewsArticle {
	outletsJSON := "[]"
	if len(a.ClusterOutlets) > 0 {
		if b, err := json.Marshal(a.ClusterOutlets); err == nil {
			outletsJSON = string(b)
		}
	}
	return store.NewsArticle{
		ID:              a.ID,
		Title:           a.Title,
		CleanTitle:      a.CleanTitle,
		URL:             a.URL,
		CanonicalURL:    a.CanonicalURL,
		Publisher:       a.Publisher,
		PublisherDomain: a.PublisherDomain,
		Source:          a.Source,
		FeedID:          a.FeedID,
		Pack:            a.Pack,
		Topic:           a.Topic,
		PublishedAt:     a.PublishedAt,
		PublishedDate:   a.PublishedDate,
		Summary:         a.Summary,
		Content:         a.Content,
		ClusterCount:    a.ClusterCount,
		ClusterOutlets:  outletsJSON,
	}
}

func storeArticleToRSS(a store.NewsArticle) rss.Article {
	var outlets []rss.ClusterOutlet
	if a.ClusterOutlets != "" && a.ClusterOutlets != "[]" {
		_ = json.Unmarshal([]byte(a.ClusterOutlets), &outlets)
	}
	return rss.Article{
		ID:              a.ID,
		Title:           a.Title,
		CleanTitle:      a.CleanTitle,
		URL:             a.URL,
		CanonicalURL:    a.CanonicalURL,
		Publisher:       a.Publisher,
		PublisherDomain: a.PublisherDomain,
		Source:          a.Source,
		FeedID:          a.FeedID,
		Pack:            a.Pack,
		Topic:           a.Topic,
		PublishedAt:     a.PublishedAt,
		PublishedDate:   a.PublishedDate,
		Summary:         a.Summary,
		Content:         a.Content,
		ClusterCount:    a.ClusterCount,
		ClusterOutlets:  outlets,
		IsSyndicator:    rss.IsSyndicationDomain(a.PublisherDomain),
	}
}

func rssClusterToStore(c rss.Cluster) store.NewsCluster {
	outletsJSON := "[]"
	if len(c.Outlets) > 0 {
		if b, err := json.Marshal(c.Outlets); err == nil {
			outletsJSON = string(b)
		}
	}
	return store.NewsCluster{
		ID:            c.ID,
		Headline:      c.Headline,
		CleanHeadline: c.CleanHeadline,
		Topic:         c.Topic,
		OutletCount:   c.OutletCount,
		OutletsJSON:   outletsJSON,
		LeadURL:       c.LeadURL,
		PublishedAt:   c.PublishedAt,
	}
}

func storeClusterToRSS(c store.NewsCluster) rss.Cluster {
	var outlets []rss.ClusterOutlet
	if c.OutletsJSON != "" && c.OutletsJSON != "[]" {
		_ = json.Unmarshal([]byte(c.OutletsJSON), &outlets)
	}
	pubDate := ""
	if len(c.PublishedAt) >= 10 {
		pubDate = c.PublishedAt[:10]
	}
	return rss.Cluster{
		ID:            c.ID,
		Headline:      c.Headline,
		CleanHeadline: c.CleanHeadline,
		Topic:         c.Topic,
		OutletCount:   c.OutletCount,
		Outlets:       outlets,
		LeadURL:       c.LeadURL,
		PublishedAt:   c.PublishedAt,
		PublishedDate: pubDate,
		Source:        "local-clusters",
	}
}

func articleRowsForTable(items []rss.Article) []map[string]any {
	rows := make([]map[string]any, 0, len(items))
	for _, a := range items {
		link := a.CanonicalURL
		if link == "" {
			link = a.URL
		}
		rows = append(rows, map[string]any{
			"date":      a.PublishedDate,
			"publisher": a.Publisher,
			"source":    a.Source,
			"title":     a.CleanTitle,
			"url":       link,
		})
	}
	return rows
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func localSearchIfPresent(ctx context.Context, dbPath, query, pack, site string, days, limit int) []rss.Article {
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil
	}
	st, err := store.OpenReadOnlyContext(ctx, dbPath)
	if err != nil {
		return nil
	}
	defer st.Close()
	hits, err := st.SearchNewsArticles(ctx, query, pack, site, days, limit)
	if err != nil {
		return nil
	}
	out := make([]rss.Article, 0, len(hits))
	for _, h := range hits {
		out = append(out, storeArticleToRSS(h))
	}
	return out
}
