// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package rss

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/news-rss/internal/cliutil"
)

func TestGuardrailsAndNormalization(t *testing.T) {
	t.Run("NormalizeTopic", func(t *testing.T) {
		cases := []struct {
			in   string
			want string
			ok   bool
		}{
			{"tech", "TECHNOLOGY", true},
			{"WORLD", "WORLD", true},
			{"markets", "BUSINESS", true},
			{"bogus", "", false},
		}
		for _, tc := range cases {
			got, ok := NormalizeTopic(tc.in)
			if got != tc.want || ok != tc.ok {
				t.Errorf("NormalizeTopic(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
			}
		}
	})

	t.Run("UnwrapBingURL", func(t *testing.T) {
		raw := "https://www.bing.com/news/apiclick.aspx?ref=FexRss&url=https%3A%2F%2Fwww.reuters.com%2Ftech%2Fai-deal"
		got := UnwrapBingURL(raw)
		want := "https://www.reuters.com/tech/ai-deal"
		if got != want {
			t.Fatalf("UnwrapBingURL = %q, want %q", got, want)
		}
	})

	t.Run("CleanHeadline", func(t *testing.T) {
		got := CleanHeadline("Anthropic launches Claude 4 - Reuters", "Reuters")
		if got != "Anthropic launches Claude 4" {
			t.Fatalf("CleanHeadline = %q", got)
		}
	})

	t.Run("ApplyGuardrailsDropsSpamStaleEvergreenAndCapsDomain", func(t *testing.T) {
		now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
		raw := []Article{
			{Title: "Hostinger 1", CleanTitle: "Hostinger guide 1", Publisher: "Hostinger", PublisherDomain: "hostinger.com", Source: "google-news", PublishedAt: now.Add(-24 * time.Hour).Format(time.RFC3339), PublishedDate: "2026-11-30"},
			{Title: "Hostinger 2", CleanTitle: "Hostinger guide 2", Publisher: "Hostinger", PublisherDomain: "hostinger.com", Source: "google-news", PublishedAt: now.Add(-24 * time.Hour).Format(time.RFC3339), PublishedDate: "2026-11-30"},
			{Title: "Hostinger 3", CleanTitle: "Hostinger guide 3", Publisher: "Hostinger", PublisherDomain: "hostinger.com", Source: "google-news", PublishedAt: now.Add(-24 * time.Hour).Format(time.RFC3339), PublishedDate: "2026-11-30"},
			{Title: "Hostinger 4", CleanTitle: "Hostinger guide 4", Publisher: "Hostinger", PublisherDomain: "hostinger.com", Source: "google-news", PublishedAt: now.Add(-24 * time.Hour).Format(time.RFC3339), PublishedDate: "2026-11-30"},
			{Title: "Britannica AI", CleanTitle: "Britannica AI", Publisher: "Britannica", PublisherDomain: "www.britannica.com", Source: "google-news", PublishedAt: now.Format(time.RFC3339), PublishedDate: "2026-12-01"},
			{Title: "Stale Bing 2017", CleanTitle: "Stale Bing 2017", Publisher: "Reuters", PublisherDomain: "reuters.com", Source: "bing-news", PublishedAt: "2017-09-10T10:00:00Z", PublishedDate: "2017-09-10"},
			{Title: "MSN echo", CleanTitle: "MSN echo", Publisher: "MSN", PublisherDomain: "msn.com", Source: "bing-news", PublishedAt: now.Format(time.RFC3339), PublishedDate: "2026-12-01"},
			{Title: "Reuters primary", CleanTitle: "Reuters primary", Publisher: "Reuters", PublisherDomain: "reuters.com", Source: "google-news", PublishedAt: now.Format(time.RFC3339), PublishedDate: "2026-12-01", ClusterCount: 5},
		}
		got, dropped := ApplyGuardrails(raw, SearchOptions{Days: 7, MaxPerDomain: 2, Now: now})
		if dropped == 0 {
			t.Fatalf("expected dropped > 0")
		}
		if len(got) < 3 {
			t.Fatalf("expected at least 3 articles, got %d", len(got))
		}
		if got[0].PublisherDomain != "reuters.com" {
			t.Fatalf("expected primary publisher reuters.com first, got %s", got[0].PublisherDomain)
		}
		hostingerCount := 0
		for _, a := range got {
			if a.PublisherDomain == "hostinger.com" {
				hostingerCount++
			}
			if a.PublisherDomain == "britannica.com" {
				t.Fatalf("evergreen domain britannica.com was not filtered")
			}
			if a.PublishedDate == "2017-09-10" {
				t.Fatalf("stale 2017 Bing item was not filtered")
			}
		}
		if hostingerCount > 2 {
			t.Fatalf("per-domain cap failed: hostingerCount=%d", hostingerCount)
		}
	})

	t.Run("HTMLToTextAndExtractHTMLLinks", func(t *testing.T) {
		rawHTML := `<p>Read the <a href="https://example.com/paper">full paper</a> and <script>evil()</script> check <a href="https://openai.com/news">OpenAI</a>.</p>`
		txt := HTMLToText(rawHTML)
		if !strings.Contains(txt, "full paper") || strings.Contains(txt, "evil()") {
			t.Fatalf("unexpected HTMLToText: %q", txt)
		}
		links := ExtractHTMLLinks(rawHTML)
		if len(links) != 2 || links[0].URL != "https://example.com/paper" {
			t.Fatalf("unexpected links: %+v", links)
		}
	})
}

func TestFeedAndOPMLParsers(t *testing.T) {
	t.Run("RejectsXXE", func(t *testing.T) {
		xxe := []byte(`<?xml version="1.0"?><!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><rss><channel></channel></rss>`)
		if _, _, _, err := ParseFeedXML(xxe, "rss", "", "", "", "https://example.com/rss"); !errors.Is(err, ErrUnsafeXML) {
			t.Fatalf("expected ErrUnsafeXML, got %v", err)
		}
	})

	t.Run("ParsesGoogleClusters", func(t *testing.T) {
		rssData := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Top stories - Google News</title>
<item>
  <title>Anthropic raises new round - Reuters</title>
  <link>https://news.google.com/rss/articles/CBMiTest</link>
  <pubDate>Tue, 01 Dec 2026 08:00:00 GMT</pubDate>
  <source url="https://www.reuters.com">Reuters</source>
  <description><![CDATA[<ol><li><a href="https://news.google.com/a1">Anthropic raises new round</a>&nbsp;&nbsp;<font color="#6f6f6f">Reuters</font></li><li><a href="https://news.google.com/a2">Anthropic funding details</a>&nbsp;&nbsp;<font color="#6f6f6f">Bloomberg</font></li><li><a href="https://news.google.com/full">View Full Coverage on Google News</a></li></ol>]]></description>
</item></channel></rss>`)
		_, arts, clusters, err := ParseFeedXML(rssData, "google-news", "", "", "TECHNOLOGY", "https://news.google.com/rss")
		if err != nil {
			t.Fatalf("ParseFeedXML: %v", err)
		}
		if len(arts) != 1 || arts[0].ClusterCount != 2 || arts[0].DatePrecision != "date" {
			t.Fatalf("unexpected parsed article: %+v", arts)
		}
		if len(clusters) != 1 || clusters[0].OutletCount != 2 {
			t.Fatalf("unexpected parsed clusters: %+v", clusters)
		}
	})

	t.Run("ParsesAtom", func(t *testing.T) {
		atomData := []byte(`<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Simon Willison</title>
  <entry>
    <title>SQLite FTS5 Notes</title>
    <link rel="alternate" href="https://simonwillison.net/2026/fts5"/>
    <published>2026-12-01T10:00:00Z</published>
    <content type="html">&lt;p&gt;Full body text here.&lt;/p&gt;</content>
  </entry>
</feed>`)
		title, arts, _, err := ParseFeedXML(atomData, "rss-pack", "f1", "newsletters-substacks", "", "https://simonwillison.net/atom/everything/")
		if err != nil || title != "Simon Willison" || len(arts) != 1 {
			t.Fatalf("ParseFeedXML Atom failed: title=%q len=%d err=%v", title, len(arts), err)
		}
		if !strings.Contains(arts[0].Content, "Full body text") {
			t.Fatalf("expected full content preserved, got %q", arts[0].Content)
		}
	})

	t.Run("OPMLRoundTripAndSymlinkReject", func(t *testing.T) {
		raw, err := RenderOPML("Test", []OPMLOutline{{Name: "Axios", URL: "https://api.axios.com/feed/", Category: "news"}})
		if err != nil {
			t.Fatalf("RenderOPML: %v", err)
		}
		dir := t.TempDir()
		p := filepath.Join(dir, "subs.opml")
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		outlines, err := ParseOPMLFile(p)
		if err != nil || len(outlines) != 1 || outlines[0].URL != "https://api.axios.com/feed/" {
			t.Fatalf("ParseOPMLFile got %+v err=%v", outlines, err)
		}
		link := filepath.Join(dir, "sym.opml")
		if err := os.Symlink(p, link); err == nil {
			if _, err := ParseOPMLFile(link); err == nil {
				t.Fatalf("expected O_NOFOLLOW to reject symlink")
			}
		}
	})
}

func TestClientMultiSourceRateLimitAndAnalytics(t *testing.T) {
	t.Run("SSRFRejectsLocalhostByDefault", func(t *testing.T) {
		if err := ValidatePublicHTTPSURL("http://127.0.0.1:8080/feed", false); !errors.Is(err, ErrUnsafeURL) {
			t.Fatalf("expected ErrUnsafeURL for http loopback, got %v", err)
		}
		if err := ValidatePublicHTTPSURL("https://169.254.169.254/latest", false); !errors.Is(err, ErrUnsafeURL) {
			t.Fatalf("expected ErrUnsafeURL for link-local IP, got %v", err)
		}
		if err := ValidatePublicHTTPSURL("https://news.google.com/rss", false); err != nil {
			t.Fatalf("expected public HTTPS URL to pass, got %v", err)
		}
	})

	t.Run("MultiSourcePartialFailureAnd429Propagation", func(t *testing.T) {
		now := time.Now().UTC().Format(time.RFC1123Z)
		googleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Google</title><item><title>AI News - Reuters</title><link>https://news.google.com/rss/articles/1</link><pubDate>` + now + `</pubDate><source url="https://reuters.com">Reuters</source></item></channel></rss>`))
		}))
		defer googleSrv.Close()

		bingFailSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "upstream down", http.StatusBadGateway)
		}))
		defer bingFailSrv.Close()

		c := NewClient(100)
		c.AllowLocalhost = true
		c.GoogleBaseURL = googleSrv.URL
		c.BingBaseURL = bingFailSrv.URL
		c.HTTP = googleSrv.Client()

		res, err := c.SearchMultiSource(context.Background(), SearchOptions{Query: "AI", Days: 7}, nil)
		if err != nil {
			t.Fatalf("expected partial success when Bing fails, got err=%v", err)
		}
		if len(res.Items) != 1 || len(res.FetchFailures) != 1 {
			t.Fatalf("expected 1 item + 1 failure, got items=%d failures=%d", len(res.Items), len(res.FetchFailures))
		}

		rateSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "5")
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer rateSrv.Close()
		c.BingBaseURL = rateSrv.URL
		c.MaxRetries = 0
		_, err = c.SearchMultiSource(context.Background(), SearchOptions{Query: "AI", Days: 7}, nil)
		var rlErr *cliutil.RateLimitError
		if !errors.As(err, &rlErr) {
			t.Fatalf("expected *cliutil.RateLimitError propagation, got %v", err)
		}
	})

	t.Run("CorroborationAndTimeline", func(t *testing.T) {
		now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
		arts := []Article{
			{CleanTitle: "Big Launch", Publisher: "Reuters", PublisherDomain: "reuters.com", PublishedAt: "2026-12-01T10:00:00Z", PublishedDate: "2026-12-01"},
			{CleanTitle: "Big Launch Details", Publisher: "Bloomberg", PublisherDomain: "bloomberg.com", PublishedAt: "2026-12-01T11:00:00Z", PublishedDate: "2026-12-01"},
			{CleanTitle: "Big Launch Echo", Publisher: "The Verge", PublisherDomain: "theverge.com", PublishedAt: "2026-12-01T11:30:00Z", PublishedDate: "2026-12-01"},
			{CleanTitle: "Syndicated", Publisher: "MSN", PublisherDomain: "msn.com", PublishedAt: "2026-12-01T11:45:00Z", PublishedDate: "2026-12-01"},
			{CleanTitle: "Earlier Rumor", Publisher: "TechCrunch", PublisherDomain: "techcrunch.com", PublishedAt: "2026-11-29T10:00:00Z", PublishedDate: "2026-11-29"},
		}
		v := ComputeCorroboration("Big Launch", 7, 2, arts, nil, nil)
		if v.Verdict != "multi-outlet" || v.IndependentOutlets != 4 || v.SyndicatorsStripped != 1 {
			t.Fatalf("unexpected corroboration: %+v", v)
		}
		tl := BuildTimeline("Big Launch", 5, "day", now, arts, nil)
		if len(tl.Buckets) != 5 || len(tl.SpikePeriods) != 1 || tl.SpikePeriods[0] != "2026-12-01" {
			t.Fatalf("unexpected timeline: buckets=%d spikes=%v", len(tl.Buckets), tl.SpikePeriods)
		}
	})

	t.Run("MergedOutletsPreservedForCorroboration", func(t *testing.T) {
		now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
		// Two independent outlets with nearly identical headlines (Jaccard >= 0.72) merge in ApplyGuardrails.
		raw := []Article{
			{
				ID:              "a1",
				CleanTitle:      "Anthropic launches major Claude safety research update",
				URL:             "https://www.reuters.com/tech/anthropic-safety-update",
				CanonicalURL:    "https://www.reuters.com/tech/anthropic-safety-update",
				Publisher:       "Reuters",
				PublisherDomain: "reuters.com",
				Source:          "google",
				PublishedAt:     "2026-12-01T10:00:00Z",
				PublishedDate:   "2026-12-01",
				ClusterCount:    1,
			},
			{
				ID:              "a2",
				CleanTitle:      "Anthropic launches major Claude safety research update today",
				URL:             "https://www.bloomberg.com/news/anthropic-safety-update",
				CanonicalURL:    "https://www.bloomberg.com/news/anthropic-safety-update",
				Publisher:       "Bloomberg",
				PublisherDomain: "bloomberg.com",
				Source:          "bing",
				PublishedAt:     "2026-12-01T10:05:00Z",
				PublishedDate:   "2026-12-01",
				ClusterCount:    1,
			},
		}
		deduped, _ := ApplyGuardrails(raw, SearchOptions{Days: 7, Limit: 20, Now: now, IncludeSyndicators: true})
		if len(deduped) != 1 {
			t.Fatalf("expected 1 merged story, got %d", len(deduped))
		}
		if len(deduped[0].ClusterOutlets) != 2 || deduped[0].ClusterCount != 2 {
			t.Fatalf("expected merged story to preserve 2 outlets, got count=%d outlets=%+v", deduped[0].ClusterCount, deduped[0].ClusterOutlets)
		}
		v := ComputeCorroboration("Anthropic Claude safety", 7, 2, deduped, nil, nil)
		if v.Verdict != "multi-outlet" || v.IndependentOutlets != 2 {
			t.Fatalf("expected multi-outlet (2 independent outlets), got verdict=%q count=%d outlets=%v", v.Verdict, v.IndependentOutlets, v.Outlets)
		}

		// Same publisher returned by both Google and Bing must NOT inflate outlet count.
		samePub := []Article{
			raw[0],
			{
				ID:              "a3",
				CleanTitle:      "Anthropic launches major Claude safety research update",
				URL:             "https://news.google.com/rss/articles/CBMi12345",
				Publisher:       "Reuters",
				PublisherDomain: "reuters.com",
				Source:          "google",
				PublishedAt:     "2026-12-01T10:01:00Z",
				PublishedDate:   "2026-12-01",
				ClusterCount:    1,
			},
		}
		dedupedSame, _ := ApplyGuardrails(samePub, SearchOptions{Days: 7, Limit: 20, Now: now, IncludeSyndicators: true})
		vSame := ComputeCorroboration("Anthropic Claude safety", 7, 2, dedupedSame, nil, nil)
		if vSame.Verdict != "single-source" || vSame.IndependentOutlets != 1 {
			t.Fatalf("expected single-source (1 outlet) for same-publisher merge, got verdict=%q count=%d outlets=%v", vSame.Verdict, vSame.IndependentOutlets, vSame.Outlets)
		}
	})
}
