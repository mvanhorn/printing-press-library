// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package rss

import "time"

// Article is the canonical normalized story across Google News, Bing News, and RSS/Atom feeds.
type Article struct {
	ID              string          `json:"id"`
	Title           string          `json:"title"`
	CleanTitle      string          `json:"clean_title"`
	URL             string          `json:"url"`
	CanonicalURL    string          `json:"canonical_url,omitempty"`
	Publisher       string          `json:"publisher"`
	PublisherDomain string          `json:"publisher_domain"`
	Source          string          `json:"source"`
	FeedID          string          `json:"feed_id,omitempty"`
	Pack            string          `json:"pack,omitempty"`
	Topic           string          `json:"topic,omitempty"`
	PublishedAt     string          `json:"published_at"`
	PublishedDate   string          `json:"published_date"`
	DatePrecision   string          `json:"date_precision,omitempty"`
	Summary         string          `json:"summary,omitempty"`
	Content         string          `json:"content,omitempty"`
	ClusterCount    int             `json:"cluster_count"`
	ClusterOutlets  []ClusterOutlet `json:"cluster_outlets,omitempty"`
	IsSyndicator    bool            `json:"is_syndicator,omitempty"`
	MatchedQueries  []string        `json:"matched_queries,omitempty"`
}

// ClusterOutlet represents one independent outlet inside a Google News story cluster.
type ClusterOutlet struct {
	Title     string `json:"title"`
	Publisher string `json:"publisher"`
	Domain    string `json:"domain,omitempty"`
	URL       string `json:"url"`
}

// Cluster represents a multi-outlet front-page story cluster.
type Cluster struct {
	ID            string          `json:"id"`
	Headline      string          `json:"headline"`
	CleanHeadline string          `json:"clean_headline"`
	Topic         string          `json:"topic"`
	OutletCount   int             `json:"outlet_count"`
	Outlets       []ClusterOutlet `json:"outlets"`
	LeadURL       string          `json:"lead_url"`
	PublishedAt   string          `json:"published_at"`
	PublishedDate string          `json:"published_date"`
	Source        string          `json:"source"`
}

// CuratedFeed describes one bundled RSS/Atom feed inside a curated pack.
type CuratedFeed struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Pack      string `json:"pack"`
	Category  string `json:"category"`
	UserAgent string `json:"user_agent,omitempty"`
	Enabled   bool   `json:"enabled"`
}

// PackSummary summarizes a bundled curated pack.
type PackSummary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	FeedCount   int    `json:"feed_count"`
	DefaultOn   bool   `json:"default_on"`
}

// FetchFailure records a non-fatal upstream fetch failure during multi-source fan-out.
type FetchFailure struct {
	Source string `json:"source"`
	Target string `json:"target,omitempty"`
	Error  string `json:"error"`
}

// SearchOptions configures multi-source news search and guardrails.
type SearchOptions struct {
	Query              string
	Days               int
	Site               string
	Lang               string
	Country            string
	Edition            string
	Limit              int
	MaxPerDomain       int
	Sources            []string
	IncludeSyndicators bool
	Now                time.Time
}

// SearchResult is returned by SearchMultiSource.
type SearchResult struct {
	Query         string         `json:"query"`
	Days          int            `json:"days"`
	Items         []Article      `json:"items"`
	TotalRaw      int            `json:"total_raw"`
	FilteredOut   int            `json:"filtered_out"`
	SourcesUsed   []string       `json:"sources_used"`
	FetchFailures []FetchFailure `json:"fetch_failures,omitempty"`
}

// FeedFetchResult is returned by FetchFeed with conditional-GET metadata.
type FeedFetchResult struct {
	FeedTitle    string
	StatusCode   int
	NotModified  bool
	ETag         string
	LastModified string
	Articles     []Article
	Clusters     []Cluster
}

// ExtractedLink represents an outbound link extracted from HTML content.
type ExtractedLink struct {
	URL  string `json:"url"`
	Text string `json:"text"`
}

// OPMLOutline represents one feed entry parsed from an OPML document.
type OPMLOutline struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Category string `json:"category,omitempty"`
}
