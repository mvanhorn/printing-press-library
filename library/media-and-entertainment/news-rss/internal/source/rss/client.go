// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package rss

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/cliutil"
)

const defaultFeedUserAgent = "Mozilla/5.0 (compatible; news-rss-pp-cli/0.1)"

// Client fetches Google News RSS, Bing News RSS, and arbitrary RSS/Atom feeds
// with adaptive rate limiting, conditional GET support, and SSRF/XXE defenses.
type Client struct {
	HTTP           *http.Client
	GoogleBaseURL  string
	BingBaseURL    string
	UserAgent      string
	AllowLocalhost bool
	MaxRetries     int
	limiter        *cliutil.AdaptiveLimiter
}

// NewClient constructs a hardened RSS/news HTTP client with adaptive rate limiting.
func NewClient(ratePerSec float64) *Client {
	if ratePerSec <= 0 {
		ratePerSec = 4.0
	}
	c := &Client{
		GoogleBaseURL: "https://news.google.com",
		BingBaseURL:   "https://www.bing.com",
		UserAgent:     defaultFeedUserAgent,
		MaxRetries:    2,
		limiter:       cliutil.NewAdaptiveLimiter(ratePerSec),
	}
	c.HTTP = c.buildHTTPClient()
	return c
}

func (c *Client) buildHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if c.AllowLocalhost {
				return dialer.DialContext(ctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			var lastErr error
			triedPublic := false
			for _, ipAddr := range ips {
				if isPrivateOrSpecialIP(ipAddr.IP) {
					continue
				}
				triedPublic = true
				conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
				if derr == nil {
					return conn, nil
				}
				lastErr = derr
			}
			if !triedPublic {
				return nil, fmt.Errorf("%w: resolved host %q only to private/special IPs", ErrUnsafeURL, host)
			}
			return nil, lastErr
		},
	}
	return &http.Client{
		Transport: tr,
		Timeout:   25 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("stopped after 5 redirects")
			}
			return ValidatePublicHTTPSURL(req.URL.String(), c.AllowLocalhost)
		},
	}
}

// FetchFeed performs an SSRF-validated conditional GET with bounded 429 retry and parses RSS 2.0 or Atom 1.0 XML.
func (c *Client) FetchFeed(ctx context.Context, rawURL, source, feedID, pack, topic, etag, lastMod, customUA string) (*FeedFetchResult, error) {
	if err := ValidatePublicHTTPSURL(rawURL, c.AllowLocalhost); err != nil {
		return nil, err
	}
	ua := strings.TrimSpace(customUA)
	if ua == "" {
		if strings.Contains(strings.ToLower(rawURL), "sec.gov") {
			ua = DefaultSECUserAgent
		} else {
			ua = c.UserAgent
		}
	}
	if ua == "" {
		ua = defaultFeedUserAgent
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = c.buildHTTPClient()
	}
	safeURL := RedactURL(rawURL)

	maxAttempts := 1 + c.MaxRetries
	if maxAttempts < 1 {
		maxAttempts = 1
	}

	var resp *http.Response
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := c.limiter.Wait(ctx); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, redactURLError(err)
		}
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml;q=0.9, */*;q=0.5")
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		if lastMod != "" {
			req.Header.Set("If-Modified-Since", lastMod)
		}

		resp, err = httpClient.Do(req)
		if err != nil {
			return nil, redactURLError(err)
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			c.limiter.OnRateLimit()
			retryAfter := cliutil.RetryAfter(resp)
			_ = resp.Body.Close()
			if attempt+1 < maxAttempts {
				wait := retryAfter
				if wait <= 0 || wait > 3*time.Second {
					wait = cliutil.Backoff(attempt)
					if wait > 3*time.Second {
						wait = 3 * time.Second
					}
				}
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(wait):
					continue
				}
			}
			return nil, &cliutil.RateLimitError{
				URL:        safeURL,
				RetryAfter: retryAfter,
			}
		}
		break
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		c.limiter.OnSuccess()
		return &FeedFetchResult{
			StatusCode:   http.StatusNotModified,
			NotModified:  true,
			ETag:         resp.Header.Get("ETag"),
			LastModified: resp.Header.Get("Last-Modified"),
			Articles:     make([]Article, 0),
			Clusters:     make([]Cluster, 0),
		}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, safeURL)
	}

	c.limiter.OnSuccess()
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxFeedBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading feed body: %w", err)
	}
	if len(body) > MaxFeedBodyBytes {
		return nil, fmt.Errorf("feed body from %s exceeded %d bytes", safeURL, MaxFeedBodyBytes)
	}
	title, articles, clusters, err := ParseFeedXML(body, source, feedID, pack, topic, rawURL)
	if err != nil {
		return nil, err
	}
	return &FeedFetchResult{
		FeedTitle:    title,
		StatusCode:   resp.StatusCode,
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
		Articles:     articles,
		Clusters:     clusters,
	}, nil
}

func googleLocaleParams(lang, country, edition string) url.Values {
	if lang == "" {
		lang = "en-US"
	}
	if country == "" {
		country = "US"
	}
	if edition == "" {
		shortLang := strings.Split(lang, "-")[0]
		edition = strings.ToUpper(country) + ":" + strings.ToLower(shortLang)
	}
	v := url.Values{}
	v.Set("hl", lang)
	v.Set("gl", strings.ToUpper(country))
	v.Set("ceid", edition)
	return v
}

// FetchGoogleSearch queries Google News RSS Search with optional when:Nd and site:domain operators.
func (c *Client) FetchGoogleSearch(ctx context.Context, opts SearchOptions) ([]Article, error) {
	q := strings.TrimSpace(opts.Query)
	if q == "" {
		return nil, errors.New("search query is required")
	}
	if opts.Site != "" && !strings.Contains(strings.ToLower(q), "site:") {
		q = q + " site:" + NormalizeDomain(opts.Site)
	}
	if opts.Days > 0 && !strings.Contains(strings.ToLower(q), "when:") {
		q = fmt.Sprintf("%s when:%dd", q, opts.Days)
	}
	params := googleLocaleParams(opts.Lang, opts.Country, opts.Edition)
	params.Set("q", q)
	base := strings.TrimRight(c.GoogleBaseURL, "/")
	endpoint := base + "/rss/search?" + params.Encode()
	res, err := c.FetchFeed(ctx, endpoint, "google-news", "", "", "", "", "", "")
	if err != nil {
		return nil, err
	}
	return res.Articles, nil
}

// FetchGoogleTop fetches Google News Top Stories or a section topic feed with multi-outlet clusters.
func (c *Client) FetchGoogleTop(ctx context.Context, topic, lang, country, edition string) ([]Article, []Cluster, error) {
	params := googleLocaleParams(lang, country, edition)
	base := strings.TrimRight(c.GoogleBaseURL, "/")
	var endpoint string
	canonicalTopic := "TOP"
	if strings.TrimSpace(topic) != "" {
		t, ok := NormalizeTopic(topic)
		if !ok {
			return nil, nil, fmt.Errorf("invalid topic %q; valid topics: %s", topic, strings.Join(GoogleTopics, ", "))
		}
		canonicalTopic = t
		endpoint = base + "/rss/headlines/section/topic/" + url.PathEscape(t) + "?" + params.Encode()
	} else {
		endpoint = base + "/rss?" + params.Encode()
	}
	res, err := c.FetchFeed(ctx, endpoint, "google-news", "", "", canonicalTopic, "", "", "")
	if err != nil {
		return nil, nil, err
	}
	return res.Articles, res.Clusters, nil
}

// FetchGoogleGeo fetches Google News RSS headlines for a city, state, or country location.
func (c *Client) FetchGoogleGeo(ctx context.Context, location, lang, country, edition string) ([]Article, []Cluster, error) {
	loc := strings.TrimSpace(location)
	if loc == "" {
		return nil, nil, errors.New("location is required")
	}
	params := googleLocaleParams(lang, country, edition)
	base := strings.TrimRight(c.GoogleBaseURL, "/")
	endpoint := base + "/rss/headlines/section/geo/" + url.PathEscape(loc) + "?" + params.Encode()
	res, err := c.FetchFeed(ctx, endpoint, "google-news", "", "", "GEO:"+loc, "", "", "")
	if err != nil {
		return nil, nil, err
	}
	return res.Articles, res.Clusters, nil
}

// FetchBingSearch queries Bing News RSS Search (returning summaries and unwrapped publisher URLs).
func (c *Client) FetchBingSearch(ctx context.Context, opts SearchOptions) ([]Article, error) {
	q := strings.TrimSpace(opts.Query)
	if q == "" {
		return nil, errors.New("search query is required")
	}
	if opts.Site != "" && !strings.Contains(strings.ToLower(q), "site:") {
		q = q + " site:" + NormalizeDomain(opts.Site)
	}
	params := url.Values{}
	params.Set("q", q)
	params.Set("format", "rss")
	base := strings.TrimRight(c.BingBaseURL, "/")
	endpoint := base + "/news/search?" + params.Encode()
	res, err := c.FetchFeed(ctx, endpoint, "bing-news", "", "", "", "", "", "")
	if err != nil {
		return nil, err
	}
	return res.Articles, nil
}

// SearchMultiSource runs Google News RSS and Bing News RSS concurrently, merges optional local
// articles, preserves partial failures without dropping healthy sources, propagates rate limits,
// and applies all anti-spam guardrails.
func (c *Client) SearchMultiSource(ctx context.Context, opts SearchOptions, localArticles []Article) (*SearchResult, error) {
	sources := opts.Sources
	if len(sources) == 0 {
		sources = []string{"google", "bing"}
	}
	want := make(map[string]bool)
	for _, s := range sources {
		want[strings.ToLower(strings.TrimSpace(s))] = true
	}

	type fetchOut struct {
		source   string
		articles []Article
		err      error
	}

	var tasks []string
	if want["google"] || want["google-news"] {
		tasks = append(tasks, "google")
	}
	if want["bing"] || want["bing-news"] {
		tasks = append(tasks, "bing")
	}

	ch := make(chan fetchOut, len(tasks))
	var wg sync.WaitGroup
	for _, src := range tasks {
		wg.Add(1)
		go func(srcName string) {
			defer wg.Done()
			var arts []Article
			var err error
			if srcName == "google" {
				arts, err = c.FetchGoogleSearch(ctx, opts)
			} else {
				arts, err = c.FetchBingSearch(ctx, opts)
			}
			ch <- fetchOut{source: srcName, articles: arts, err: err}
		}(src)
	}
	wg.Wait()
	close(ch)

	raw := make([]Article, 0)
	sourcesUsed := make([]string, 0)
	failures := make([]FetchFailure, 0)
	var rateErr *cliutil.RateLimitError

	for res := range ch {
		if res.err != nil {
			if errors.As(res.err, &rateErr) {
				return nil, res.err
			}
			failures = append(failures, FetchFailure{
				Source: res.source,
				Target: opts.Query,
				Error:  res.err.Error(),
			})
			continue
		}
		sourcesUsed = append(sourcesUsed, res.source)
		raw = append(raw, res.articles...)
	}

	if len(localArticles) > 0 {
		sourcesUsed = append(sourcesUsed, "local")
		raw = append(raw, localArticles...)
	}

	// If every remote source failed and no local results exist, return an error.
	if len(tasks) > 0 && len(sourcesUsed) == 0 && len(failures) > 0 {
		return nil, fmt.Errorf("all requested news sources failed: %s", failures[0].Error)
	}

	sort.Strings(sourcesUsed)
	filtered, dropped := ApplyGuardrails(raw, opts)
	for i := range filtered {
		filtered[i].MatchedQueries = []string{opts.Query}
	}

	return &SearchResult{
		Query:         opts.Query,
		Days:          opts.Days,
		Items:         filtered,
		TotalRaw:      len(raw),
		FilteredOut:   dropped,
		SourcesUsed:   sourcesUsed,
		FetchFailures: failures,
	}, nil
}

// CorroborationVerdict holds the deterministic multi-outlet corroboration analysis.
type CorroborationVerdict struct {
	Query               string         `json:"query"`
	Days                int            `json:"days"`
	Verdict             string         `json:"verdict"`
	IndependentOutlets  int            `json:"independent_outlets"`
	TotalArticles       int            `json:"total_articles"`
	SyndicatorsStripped int            `json:"syndicators_stripped"`
	FrontPageMatches    int            `json:"front_page_matches"`
	Outlets             []string       `json:"outlets"`
	LeadStories         []Article      `json:"lead_stories"`
	FetchFailures       []FetchFailure `json:"fetch_failures,omitempty"`
}

// ComputeCorroboration evaluates independent non-syndicated publishers across articles and clusters.
func ComputeCorroboration(query string, days, minOutlets int, articles []Article, clusters []Cluster, failures []FetchFailure) CorroborationVerdict {
	if minOutlets <= 0 {
		minOutlets = 2
	}
	outletSet := make(map[string]string) // canonical key -> display name
	seenNames := make(map[string]bool)   // normalized display names + domain stems to prevent double-counting
	syndStripped := 0
	leads := make([]Article, 0)

	addOutlet := func(dom, pub string) {
		dom = NormalizeDomain(dom)
		pub = strings.TrimSpace(pub)
		normName := normalizePublisherKey(pub)
		domStem := domainRootLabel(dom)
		if (dom != "" && outletSet[dom] != "") || (normName != "" && seenNames[normName]) || (domStem != "" && seenNames[domStem]) {
			return
		}
		key := dom
		if key == "" {
			key = normName
		}
		if key == "" {
			return
		}
		display := pub
		if display == "" {
			display = dom
		}
		outletSet[key] = display
		if normName != "" {
			seenNames[normName] = true
		}
		if domStem != "" {
			seenNames[domStem] = true
		}
	}

	for _, a := range articles {
		dom := NormalizeDomain(a.PublisherDomain)
		primaryIndependent := false
		if !IsEvergreenDomain(dom) {
			if IsSyndicationDomain(dom) || IsSyndicationDomain(a.Publisher) {
				syndStripped++
			} else {
				addOutlet(dom, a.Publisher)
				primaryIndependent = true
			}
		}
		anyIndependent := primaryIndependent
		for _, co := range a.ClusterOutlets {
			coDom := NormalizeDomain(co.Domain)
			if coDom == "" {
				coDom = NormalizeDomain(co.URL)
				if strings.Contains(coDom, "news.google.com") {
					coDom = ""
				}
			}
			if IsEvergreenDomain(coDom) || IsSyndicationDomain(coDom) || IsSyndicationDomain(co.Publisher) {
				continue
			}
			addOutlet(coDom, co.Publisher)
			anyIndependent = true
		}
		if anyIndependent && len(leads) < 10 {
			leads = append(leads, a)
		}
	}

	qTokens := TitleTokens(query)
	frontPageMatches := 0
	for _, cl := range clusters {
		if clusterMatchesQuery(cl, qTokens) {
			frontPageMatches++
			for _, o := range cl.Outlets {
				dom := NormalizeDomain(o.URL)
				if strings.Contains(dom, "news.google.com") {
					dom = ""
				}
				if IsEvergreenDomain(dom) || IsSyndicationDomain(dom) || IsSyndicationDomain(o.Publisher) {
					continue
				}
				addOutlet(dom, o.Publisher)
			}
		}
	}

	outlets := make([]string, 0, len(outletSet))
	for _, display := range outletSet {
		outlets = append(outlets, display)
	}
	sort.Strings(outlets)

	verdict := "uncorroborated"
	count := len(outlets)
	switch {
	case frontPageMatches > 0 && count >= minOutlets:
		verdict = "front-page"
	case count >= minOutlets:
		verdict = "multi-outlet"
	case count == 1:
		verdict = "single-source"
	}

	return CorroborationVerdict{
		Query:               query,
		Days:                days,
		Verdict:             verdict,
		IndependentOutlets:  count,
		TotalArticles:       len(articles),
		SyndicatorsStripped: syndStripped,
		FrontPageMatches:    frontPageMatches,
		Outlets:             outlets,
		LeadStories:         leads,
		FetchFailures:       failures,
	}
}

func normalizePublisherKey(pub string) string {
	s := strings.ToLower(strings.TrimSpace(pub))
	s = strings.TrimPrefix(s, "the ")
	s = strings.TrimSuffix(s, ".com")
	s = strings.TrimSuffix(s, ".org")
	s = strings.TrimSuffix(s, ".net")
	return strings.TrimSpace(s)
}

var commonSecondLevelSuffixes = map[string]bool{
	"co": true, "com": true, "org": true, "net": true, "gov": true,
	"edu": true, "ac": true, "ne": true, "or": true,
}

func domainRootLabel(dom string) string {
	if dom == "" {
		return ""
	}
	parts := strings.Split(dom, ".")
	if len(parts) >= 3 && len(parts[len(parts)-1]) == 2 && commonSecondLevelSuffixes[parts[len(parts)-2]] {
		return parts[len(parts)-3]
	}
	if len(parts) >= 2 {
		return parts[len(parts)-2]
	}
	return dom
}

func redactURLError(err error) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return &url.Error{
			Op:  ue.Op,
			URL: RedactURL(ue.URL),
			Err: ue.Err,
		}
	}
	return err
}

func clusterMatchesQuery(cl Cluster, qTokens []string) bool {
	if len(qTokens) == 0 {
		return false
	}
	hay := strings.ToLower(cl.CleanHeadline + " " + cl.Headline)
	matched := 0
	for _, tok := range qTokens {
		if strings.Contains(hay, tok) {
			matched++
		}
	}
	return matched == len(qTokens) || (len(qTokens) >= 2 && matched*2 >= len(qTokens))
}

// TimelineBucket represents one day or week bucket in a chronological story timeline.
type TimelineBucket struct {
	Period           string   `json:"period"`
	ArticleCount     int      `json:"article_count"`
	UniquePublishers int      `json:"unique_publishers"`
	Spike            bool     `json:"spike"`
	LeadHeadline     string   `json:"lead_headline,omitempty"`
	LeadPublisher    string   `json:"lead_publisher,omitempty"`
	LeadURL          string   `json:"lead_url,omitempty"`
	Publishers       []string `json:"publishers,omitempty"`
}

// TimelineReport is the full chronological velocity report for a query.
type TimelineReport struct {
	Query           string           `json:"query"`
	Days            int              `json:"days"`
	Bucket          string           `json:"bucket"`
	TotalArticles   int              `json:"total_articles"`
	MedianPerBucket float64          `json:"median_per_bucket"`
	SpikeThreshold  float64          `json:"spike_threshold"`
	SpikePeriods    []string         `json:"spike_periods"`
	Buckets         []TimelineBucket `json:"buckets"`
	FetchFailures   []FetchFailure   `json:"fetch_failures,omitempty"`
}

// BuildTimeline organizes articles chronologically into daily or weekly buckets and flags spikes >2x median.
func BuildTimeline(query string, days int, bucket string, now time.Time, articles []Article, failures []FetchFailure) TimelineReport {
	if days <= 0 {
		days = 14
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	bucket = strings.ToLower(strings.TrimSpace(bucket))
	if bucket != "week" {
		bucket = "day"
	}

	type bucketAcc struct {
		count int
		pubs  map[string]bool
		lead  *Article
	}
	accMap := make(map[string]*bucketAcc)

	// Pre-populate zero-count buckets across the full window for day mode.
	var periodKeys []string
	if bucket == "day" {
		start := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -(days - 1))
		for i := 0; i < days; i++ {
			k := start.AddDate(0, 0, i).Format("2006-01-02")
			periodKeys = append(periodKeys, k)
			accMap[k] = &bucketAcc{pubs: make(map[string]bool)}
		}
	}

	for i := range articles {
		a := articles[i]
		ts, _ := ParseFeedDate(a.PublishedAt)
		if ts.IsZero() && a.PublishedDate != "" {
			ts, _ = ParseFeedDate(a.PublishedDate)
		}
		if ts.IsZero() {
			continue
		}
		var key string
		if bucket == "week" {
			y, w := ts.UTC().ISOWeek()
			key = fmt.Sprintf("%04d-W%02d", y, w)
		} else {
			key = ts.UTC().Format("2006-01-02")
		}
		acc, exists := accMap[key]
		if !exists {
			acc = &bucketAcc{pubs: make(map[string]bool)}
			accMap[key] = acc
			periodKeys = append(periodKeys, key)
		}
		acc.count++
		pub := a.Publisher
		if pub == "" {
			pub = a.PublisherDomain
		}
		if pub != "" {
			acc.pubs[pub] = true
		}
		if acc.lead == nil || a.ClusterCount > acc.lead.ClusterCount || (acc.lead.IsSyndicator && !a.IsSyndicator) {
			cp := a
			acc.lead = &cp
		}
	}

	sort.Strings(periodKeys)
	allCounts := make([]int, 0, len(periodKeys))
	nonZeroCounts := make([]int, 0, len(periodKeys))
	for _, k := range periodKeys {
		c := accMap[k].count
		allCounts = append(allCounts, c)
		if c > 0 {
			nonZeroCounts = append(nonZeroCounts, c)
		}
	}
	median := computeMedian(nonZeroCounts)
	if len(nonZeroCounts) <= 2 && len(allCounts) > len(nonZeroCounts) {
		median = computeMedian(allCounts)
	}
	threshold := math.Max(3.0, median*2.0)

	buckets := make([]TimelineBucket, 0, len(periodKeys))
	spikes := make([]string, 0)
	total := 0
	for _, k := range periodKeys {
		acc := accMap[k]
		total += acc.count
		pubs := make([]string, 0, len(acc.pubs))
		for p := range acc.pubs {
			pubs = append(pubs, p)
		}
		sort.Strings(pubs)
		isSpike := float64(acc.count) >= threshold
		if isSpike {
			spikes = append(spikes, k)
		}
		tb := TimelineBucket{
			Period:           k,
			ArticleCount:     acc.count,
			UniquePublishers: len(pubs),
			Spike:            isSpike,
			Publishers:       pubs,
		}
		if acc.lead != nil {
			tb.LeadHeadline = acc.lead.CleanTitle
			tb.LeadPublisher = acc.lead.Publisher
			if acc.lead.CanonicalURL != "" {
				tb.LeadURL = acc.lead.CanonicalURL
			} else {
				tb.LeadURL = acc.lead.URL
			}
		}
		buckets = append(buckets, tb)
	}

	return TimelineReport{
		Query:           query,
		Days:            days,
		Bucket:          bucket,
		TotalArticles:   total,
		MedianPerBucket: median,
		SpikeThreshold:  threshold,
		SpikePeriods:    spikes,
		Buckets:         buckets,
		FetchFailures:   failures,
	}
}

func computeMedian(vals []int) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := make([]int, len(vals))
	copy(cp, vals)
	sort.Ints(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return float64(cp[mid])
	}
	return float64(cp[mid-1]+cp[mid]) / 2.0
}
